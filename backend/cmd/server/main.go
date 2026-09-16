// Command stormcheck reads a call-chain file and reports what the numbers in it
// add up to: the worst-case span of every hop, every place a caller's deadline
// is shorter than what its callee can take, and the ceiling on how many calls
// one request can become.
//
// It runs two ways from the same binary and the same rule book:
//
//	stormcheck file.chain [more.chain ...]   read the files and print the findings
//	stormcheck                               serve the interface on localhost
//
// Both read the rule book out of the database, so a rule somebody has retired or
// re-graded in the interface governs the command line from the next run on.
//
// On every start it applies any unapplied migrations, then applies the reference
// seed, and only then does anything else. A start that cannot migrate or seed
// exits non-zero rather than working against a schema it is not sure of.
//
// The database is one SQLite file. There is nothing to install and nothing to
// start: point --db at a path, and if it does not exist yet it is created,
// migrated and seeded on the first run.
//
// Nothing here opens a network connection to anything. The whole rule book and
// the whole defaults corpus are compiled into the binary.
package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/api"
	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/domain"
	"github.com/Sreenivas-Sadhu-Prabhakara/stormcheck/backend/store"
)

// webAssets holds the compiled browser interface. The build script writes the
// web build into this directory before the binary is compiled; the file checked
// in is a placeholder that says so, so the server still builds and runs before
// the interface has ever been built.
//
//go:embed all:webdist
var webAssets embed.FS

const webAssetsDir = "webdist"

// minSQLiteVersion is the oldest library this app's SQL is valid against.
//
// It is not a guess. db/seed/reference.sql is written as
// ON CONFLICT ... DO UPDATE ... WHERE, which arrived in SQLite 3.24.0, and
// backend/store uses RETURNING, which arrived in 3.35.0. On anything older the
// seed would not parse, so the server says which library it actually has.
var minSQLiteVersion = [3]int{3, 35, 0}

// Exit codes. The command-line mode follows the convention every other checker a
// developer already runs follows: nothing found is 0, something found is 1, and
// something went wrong is 2.
const (
	exitClean    = 0
	exitFindings = 1
	exitError    = 2
)

func main() {
	os.Exit(run())
}

func run() int {
	var (
		addr     = flag.String("addr", "127.0.0.1:8080", "address to listen on; localhost by default")
		dbPath   = flag.String("db", defaultDBPath(), "path to the SQLite database file; it is created if it does not exist")
		seedMode = flag.String("seed", string(store.SeedNone), "which seeds to apply: none or demo")
		quiet    = flag.Bool("quiet", false, "print one line per finding and no working")
	)
	flag.Usage = usage
	flag.Parse()

	if strings.TrimSpace(*dbPath) == "" {
		slog.Error("no database: pass --db with a path to a SQLite file")
		return exitError
	}
	mode, err := store.ParseSeedMode(*seedMode)
	if err != nil {
		slog.Error("bad flag", "err", err)
		return exitError
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	startCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	db, err := open(startCtx, *dbPath, mode)
	if err != nil {
		slog.Error("start", "err", err)
		return exitError
	}
	defer db.Close()

	// Files named on the command line put this in reading mode. No files, and it
	// serves.
	if files := flag.Args(); len(files) > 0 {
		code, err := checkFiles(ctx, db, os.Stdout, files, *quiet)
		if err != nil {
			slog.Error("read", "err", err)
			return exitError
		}
		return code
	}

	if err := serve(ctx, db, *addr); err != nil {
		slog.Error("server stopped", "err", err)
		return exitError
	}
	return exitClean
}

func usage() {
	out := flag.CommandLine.Output()
	fmt.Fprintf(out, `stormcheck: read a call-chain file and see what its timeouts and retries add up to.

  stormcheck FILE [FILE ...]   read the files and print what is in them
  stormcheck                   serve the interface on localhost

A chain file is one hop per line, with indentation for who calls whom:

  gateway      timeout=30s attempts=3 base=500ms factor=2 cap=5s jitter=full
    checkout   timeout=8s  attempts=3 base=100ms factor=2 cap=2s budget=envoy:20%%
      payments timeout=5s  attempts=3 base=200ms factor=2 cap=1s jitter=none

Every figure it prints is a sum or a product of the numbers on those lines, and
the working is printed with it. It reads nothing else: no configuration file, no
network, no service.

Exit status: %d when nothing was found, %d when something was, %d on a failure.

Flags:
`, exitClean, exitFindings, exitError)
	flag.PrintDefaults()
}

// open connects, migrates and seeds, in that order, and says which SQLite
// library did it.
func open(ctx context.Context, dbPath string, mode store.SeedMode) (*store.SQLite, error) {
	db, err := store.Open(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	version, err := db.Version(ctx)
	if err != nil {
		db.Close()
		return nil, err
	}
	slog.Info("database", "path", dbPath, "engine", "sqlite", "version", version)
	if err := checkSQLiteVersion(version); err != nil {
		db.Close()
		return nil, err
	}

	applied, err := store.Migrate(ctx, db.DB())
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	if len(applied) > 0 {
		slog.Info("migrations applied", "versions", applied)
	}

	if err := store.Seed(ctx, db.DB(), mode); err != nil {
		db.Close()
		return nil, fmt.Errorf("seed: %w", err)
	}
	if mode == store.SeedDemo {
		slog.Warn("sample data was applied; every saved run marked " + domain.SampleReferencePrefix + " is made up")
	}
	return db, nil
}

// checkFiles is the command-line mode.
//
// It reads each file, reads it against the rule book in the database, and writes
// the report. Nothing is saved: a reading from the command line is a question,
// not a record. The exit status is the answer to "did anything come back", which
// is what a script downstream of this wants to branch on.
func checkFiles(ctx context.Context, db *store.SQLite, out io.Writer, files []string, quiet bool) (int, error) {
	rules, err := db.ListRules(ctx, domain.DefaultProfileID, false)
	if err != nil {
		return exitError, err
	}
	settings, err := db.ListSettings(ctx, domain.DefaultProfileID)
	if err != nil {
		return exitError, err
	}
	corpus := domain.NewRuleSet(rules)
	checkSettings := domain.CheckSettingsFrom(settings)

	found := 0
	for _, name := range files {
		src, readErr := os.ReadFile(name)
		if readErr != nil {
			return exitError, fmt.Errorf("read %s: %w", name, readErr)
		}
		report := domain.Analyse(string(src), name, corpus, checkSettings)
		if _, err := io.WriteString(out, report.Text(domain.TextOptions{Verbose: !quiet})); err != nil {
			return exitError, err
		}
		found += report.Count()
		if report.TooLarge {
			// A file nothing read is not a clean file. Reporting it as one is
			// the worst answer available, so it is an error status even though
			// there are no findings to show.
			return exitError, fmt.Errorf("%s was not read: it is %d bytes and the limit is %d",
				name, report.SizeBytes, report.LimitBytes)
		}
	}
	if found > 0 {
		return exitFindings, nil
	}
	return exitClean, nil
}

// serve runs the HTTP API and the browser interface until the context is
// cancelled.
func serve(ctx context.Context, db *store.SQLite, addr string) error {
	web, err := webHandler()
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.NewServer(db, api.WithLogger(slog.Default()), api.WithWebUI(web)),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
			return
		}
		serveErr <- nil
	}()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		return nil
	}
}

// checkSQLiteVersion refuses to run against a library whose SQL this app's files
// are not valid against. It is checked at start rather than assumed, because the
// failure it prevents would otherwise arrive as an unreadable parse error in the
// middle of a seed file.
func checkSQLiteVersion(version string) error {
	got, err := parseSQLiteVersion(version)
	if err != nil {
		return err
	}
	for i := range got {
		if got[i] > minSQLiteVersion[i] {
			return nil
		}
		if got[i] < minSQLiteVersion[i] {
			return fmt.Errorf("this build carries SQLite %s, and the SQL in db/ needs %d.%d.%d or newer",
				version, minSQLiteVersion[0], minSQLiteVersion[1], minSQLiteVersion[2])
		}
	}
	return nil
}

func parseSQLiteVersion(version string) ([3]int, error) {
	var out [3]int
	parts := strings.SplitN(strings.TrimSpace(version), ".", 3)
	if len(parts) != 3 {
		return out, fmt.Errorf("cannot read the SQLite version %q", version)
	}
	for i, p := range parts {
		var n int
		if _, err := fmt.Sscanf(p, "%d", &n); err != nil {
			return out, fmt.Errorf("cannot read the SQLite version %q: %w", version, err)
		}
		out[i] = n
	}
	return out, nil
}

// defaultDBPath is where the database lives when nobody says otherwise: a
// directory named after this program under the user's own config directory,
// which is ~/Library/Application Support on macOS and $XDG_CONFIG_HOME (or
// ~/.config) on Linux.
//
// The name comes from the main module's path rather than from a string typed in
// here, so a checkout that was renamed on disk still carries its own name.
func defaultDBPath() string {
	name := moduleName()
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		// No config directory to speak of: fall back to the working directory
		// rather than inventing an absolute path somewhere the user cannot see.
		return name + ".db"
	}
	return filepath.Join(dir, name, name+".db")
}

// moduleName is the last element of the main module's path, or "stormcheck" if
// the binary carries no build information.
func moduleName() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Path == "" {
		return "stormcheck"
	}
	parts := strings.Split(info.Main.Path, "/")
	last := parts[len(parts)-1]
	if last == "" {
		return "stormcheck"
	}
	return last
}

// webHandler serves the embedded browser interface. A path that names no file
// falls back to index.html, so a deep link into the interface loads it rather
// than returning a 404.
func webHandler() (http.Handler, error) {
	assets, err := fs.Sub(webAssets, webAssetsDir)
	if err != nil {
		return nil, fmt.Errorf("read the embedded web build: %w", err)
	}
	files := http.FileServerFS(assets)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" || name == "." {
			name = "index.html"
		}
		if _, err := fs.Stat(assets, name); err != nil {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	}), nil
}
