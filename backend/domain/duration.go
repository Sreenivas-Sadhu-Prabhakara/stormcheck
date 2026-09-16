package domain

import (
	"fmt"
	"strconv"
	"strings"
)

// Millis is a span of time in whole milliseconds.
//
// Everything this app computes is a sum or a product of times somebody typed,
// so the unit has to be one that adds without loss. Milliseconds are that unit:
// every timeout, every backoff delay and every span below is an int64 count of
// them, and no float64 appears anywhere in this package. A figure that came out
// of floating-point arithmetic cannot be reproduced by hand, and a figure
// nobody can reproduce by hand is a figure that has to be taken on trust.
type Millis int64

// MaxMillis is the largest single duration a hop may carry: one day. It is not
// a claim about anything; it is the point past which a typed timeout is far
// likelier to be a typo than a deadline, and a bound keeps the products below
// well clear of an int64 overflow.
const MaxMillis Millis = 24 * 60 * 60 * 1000

// Duration suffixes this app accepts. There is no "1.5s": a duration is a whole
// number of the unit it names, so that the sum printed back is the sum a reader
// can do on paper.
var durationUnits = []struct {
	suffix string
	millis Millis
}{
	{"ms", 1},
	{"s", 1000},
	{"m", 60 * 1000},
	{"h", 60 * 60 * 1000},
}

// ParseMillis reads a duration written as a whole number and a unit: 250ms,
// 30s, 2m, 1h.
//
// It is deliberately stricter than Go's time.ParseDuration, which accepts
// "1.5h" and "2h45m30s". A chain file is read by people as well as by this
// program, and a hop that says 90s is easier to check against a config file
// than one that says 1m30s.
func ParseMillis(s string) (Millis, error) {
	text := strings.TrimSpace(s)
	if text == "" {
		return 0, fmt.Errorf("a duration is a whole number and a unit, like 250ms or 30s; got an empty value")
	}
	// Longest suffix first, so "250ms" is never read as "250m" with a stray s
	// on the end — which is exactly what a shorter-first order does, and it
	// turns every millisecond in the file into a minute.
	for _, u := range []int{0, 3, 2, 1} {
		unit := durationUnits[u]
		if !strings.HasSuffix(text, unit.suffix) {
			continue
		}
		digits := strings.TrimSuffix(text, unit.suffix)
		if digits == "" || !allDigits(digits) {
			return 0, fmt.Errorf("a duration is a whole number and a unit, like 250ms or 30s; got %q", s)
		}
		n, err := strconv.ParseInt(digits, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("a duration is a whole number and a unit, like 250ms or 30s; got %q", s)
		}
		total := Millis(n) * unit.millis
		// The multiplication above is checked by dividing back rather than by
		// guessing at a bound: 9223372036854775807h is a value somebody can
		// type, and an overflow that wrapped would produce a negative span and
		// a report that reads as if everything were fine.
		if n != 0 && total/unit.millis != Millis(n) {
			return 0, fmt.Errorf("%q is far longer than this app carries; the longest is %s", s, FormatMillis(MaxMillis))
		}
		if total < 0 || total > MaxMillis {
			return 0, fmt.Errorf("%q is longer than the longest duration this app carries, %s", s, FormatMillis(MaxMillis))
		}
		return total, nil
	}
	return 0, fmt.Errorf("a duration needs a unit — ms, s, m or h — as in 250ms or 30s; got %q", s)
}

func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(s) > 0
}

// FormatMillis renders a duration as seconds to three decimal places.
//
// Three decimals is exactly a millisecond, so this form is lossless and the
// figure printed is the figure stored: 19700 milliseconds is written 19.700s
// and nothing is rounded away. One form is used everywhere — the command line,
// the API, the interface and the explainer — so that two screens can never
// disagree about a number by disagreeing about how to print it.
func FormatMillis(m Millis) string {
	sign := ""
	v := int64(m)
	if v < 0 {
		sign = "-"
		v = -v
	}
	return fmt.Sprintf("%s%d.%03ds", sign, v/1000, v%1000)
}

// OneTimes is a multiplier of 1.00, expressed in basis points.
//
// Every multiplier in this app is an integer count of basis points — 10000 is
// 1.00× and 270000 is 27.00× — for the same reason every duration is an integer
// count of milliseconds. A retry budget is a percentage, and a percentage
// multiplied out in floating point stops being reproducible on paper at about
// the third hop.
const OneTimes int64 = 10000

// MaxTimesBP caps a multiplier at one million times. A chain that reaches it
// has already made its point, and the cap is what keeps the running product
// below in int64 range no matter how many hops are stacked.
const MaxTimesBP int64 = 1_000_000 * OneTimes

// MultiplyTimes multiplies two basis-point multipliers, rounding UP to the next
// basis point and clamping at MaxTimesBP.
//
// Rounding up is not a stylistic choice. These products are the ceiling on how
// many calls one request can turn into, and a ceiling rounded down is a ceiling
// that is not one: the figure printed would be smaller than the figure the
// arithmetic gives, which is the direction that reassures rather than warns.
// The second return value reports that the clamp was reached, so a clamped
// figure is never printed as if it were the product.
func MultiplyTimes(a, b int64) (int64, bool) {
	if a <= 0 || b <= 0 {
		return 0, false
	}
	// Both operands are bounded by MaxTimesBP, so their product is bounded by
	// 1e10 × 1e10 = 1e20, which does not fit in an int64. The bound is therefore
	// checked by dividing BEFORE the multiplication, never by looking at a
	// product that has already wrapped: a wrapped product is a negative
	// multiplier, and a negative ceiling prints as reassurance.
	if a > MaxTimesBP*OneTimes/b {
		return MaxTimesBP, true
	}
	product := a * b
	out := product / OneTimes
	if product%OneTimes != 0 {
		out++
	}
	if out > MaxTimesBP {
		return MaxTimesBP, true
	}
	return out, false
}

// FormatTimes renders a basis-point multiplier as a factor to two decimal
// places: 270000 is written 27.00×.
func FormatTimes(bp int64) string {
	sign := ""
	if bp < 0 {
		sign = "-"
		bp = -bp
	}
	whole := bp / OneTimes
	hundredths := (bp % OneTimes) / 100
	return fmt.Sprintf("%s%d.%02d×", sign, whole, hundredths)
}

// ParseHundredths reads a decimal with at most two places as an integer count
// of hundredths: "2" is 200, "1.5" is 150, "1.25" is 125.
//
// The backoff factor is the one number in a chain file that is naturally
// fractional, and this is how it is kept out of floating point.
func ParseHundredths(s string) (int64, error) {
	text := strings.TrimSpace(s)
	if text == "" {
		return 0, fmt.Errorf("a factor is a number like 2 or 1.5; got an empty value")
	}
	whole, frac, hasDot := strings.Cut(text, ".")
	if whole == "" || !allDigits(whole) {
		return 0, fmt.Errorf("a factor is a number like 2 or 1.5; got %q", s)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w > 1000 {
		return 0, fmt.Errorf("a factor above 1000 is not something this app carries; got %q", s)
	}
	hundredths := w * 100
	if !hasDot {
		return hundredths, nil
	}
	if frac == "" || len(frac) > 2 || !allDigits(frac) {
		return 0, fmt.Errorf("a factor carries at most two decimal places, as in 1.25; got %q", s)
	}
	if len(frac) == 1 {
		frac += "0"
	}
	f, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("a factor is a number like 2 or 1.5; got %q", s)
	}
	return hundredths + f, nil
}

// FormatHundredths renders a count of hundredths back as a decimal: 200 is "2",
// 150 is "1.5", 125 is "1.25". The shortest exact form is used, so a factor
// somebody typed as 2 is printed back as 2.
func FormatHundredths(h int64) string {
	whole := h / 100
	rem := h % 100
	switch {
	case rem == 0:
		return strconv.FormatInt(whole, 10)
	case rem%10 == 0:
		return fmt.Sprintf("%d.%d", whole, rem/10)
	default:
		return fmt.Sprintf("%d.%02d", whole, rem)
	}
}
