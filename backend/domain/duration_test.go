package domain

import "testing"

func TestParseMillis(t *testing.T) {
	tests := []struct {
		in   string
		want Millis
		bad  bool
	}{
		{in: "0ms", want: 0},
		{in: "1ms", want: 1},
		{in: "250ms", want: 250},
		{in: "30s", want: 30000},
		{in: "2m", want: 120000},
		{in: "1h", want: 3600000},
		{in: " 5s ", want: 5000},
		// A unit is required: a bare number is ambiguous between seconds and
		// milliseconds, and guessing which would put every figure in the report
		// out by a factor of a thousand.
		{in: "30", bad: true},
		{in: "", bad: true},
		{in: "s", bad: true},
		{in: "1.5s", bad: true},
		{in: "-5s", bad: true},
		{in: "30sec", bad: true},
		{in: "1d", bad: true},
		// Longer than the longest duration this app carries.
		{in: "25h", bad: true},
		// An overflow that wrapped would produce a negative span, and a
		// negative span reads as if everything were fine.
		{in: "9223372036854775807h", bad: true},
	}
	for _, tc := range tests {
		got, err := ParseMillis(tc.in)
		if tc.bad {
			if err == nil {
				t.Errorf("ParseMillis(%q) = %d, want an error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseMillis(%q): %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseMillis(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestFormatMillisIsExact(t *testing.T) {
	tests := []struct {
		in   Millis
		want string
	}{
		{0, "0.000s"},
		{1, "0.001s"},
		{250, "0.250s"},
		{19700, "19.700s"},
		{-11700, "-11.700s"},
		{86400000, "86400.000s"},
	}
	for _, tc := range tests {
		if got := FormatMillis(tc.in); got != tc.want {
			t.Errorf("FormatMillis(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseHundredths(t *testing.T) {
	tests := []struct {
		in   string
		want int64
		bad  bool
	}{
		{in: "2", want: 200},
		{in: "1", want: 100},
		{in: "1.5", want: 150},
		{in: "1.25", want: 125},
		{in: "0.5", want: 50},
		{in: "1.005", bad: true},
		{in: "", bad: true},
		{in: "x", bad: true},
		{in: "-2", bad: true},
		{in: "1001", bad: true},
	}
	for _, tc := range tests {
		got, err := ParseHundredths(tc.in)
		if tc.bad {
			if err == nil {
				t.Errorf("ParseHundredths(%q) = %d, want an error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseHundredths(%q): %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseHundredths(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

func TestFormatHundredthsRoundTrips(t *testing.T) {
	for _, in := range []string{"2", "1", "1.5", "1.25", "0.5", "10"} {
		h, err := ParseHundredths(in)
		if err != nil {
			t.Fatalf("ParseHundredths(%q): %v", in, err)
		}
		if got := FormatHundredths(h); got != in {
			t.Errorf("FormatHundredths(ParseHundredths(%q)) = %q", in, got)
		}
	}
}

// A ceiling rounded down is not a ceiling. Every multiplication rounds up to
// the next basis point, so the figure printed is never smaller than the exact
// product.
func TestMultiplyTimesRoundsUp(t *testing.T) {
	tests := []struct {
		a, b    int64
		want    int64
		clamped bool
	}{
		{3 * OneTimes, 3 * OneTimes, 9 * OneTimes, false},
		{9 * OneTimes, 3 * OneTimes, 27 * OneTimes, false},
		{OneTimes, 12000, 12000, false},
		// 1.20 × 1.20 = 1.44 exactly.
		{12000, 12000, 14400, false},
		// 1.005 × 1.005 = 1.010025, which is 10100.25 basis points and is
		// rounded up to 10101 rather than down to 10100.
		{10050, 10050, 10101, false},
		{0, OneTimes, 0, false},
		{MaxTimesBP, MaxTimesBP, MaxTimesBP, true},
	}
	for _, tc := range tests {
		got, clamped := MultiplyTimes(tc.a, tc.b)
		if got != tc.want || clamped != tc.clamped {
			t.Errorf("MultiplyTimes(%d, %d) = %d, %v; want %d, %v",
				tc.a, tc.b, got, clamped, tc.want, tc.clamped)
		}
	}
}

func TestFormatTimes(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{OneTimes, "1.00×"},
		{27 * OneTimes, "27.00×"},
		{12000, "1.20×"},
		{14400, "1.44×"},
	}
	for _, tc := range tests {
		if got := FormatTimes(tc.in); got != tc.want {
			t.Errorf("FormatTimes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
