package zari

import (
	"errors"
	"testing"
)

func TestParsePaise(t *testing.T) {
	good := []struct {
		text string
		want Paise
	}{
		{"1250", 125_000},
		{"1250.5", 125_050},
		{"1250.50", 125_050},
		{"1,250.50", 125_050},
		{" 1 250.50 ", 125_050},
		{"0", 0},
		{"0.05", 5},
		{".5", 50},
		{"-5.25", -525},
		{"+12", 1_200},
	}
	for _, tc := range good {
		got, err := ParsePaise(tc.text)
		if err != nil {
			t.Errorf("ParsePaise(%q): %v", tc.text, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParsePaise(%q) = %d paise, want %d", tc.text, got, tc.want)
		}
	}

	// A third decimal place is refused rather than rounded away: a rate typed
	// with one digit too many is a mistake worth catching at the form.
	bad := []string{"", "   ", "abc", "1.234", "1.2.3", "+", "-", "12,5a", "1e3", "100000000000000"}
	for _, text := range bad {
		if got, err := ParsePaise(text); err == nil {
			t.Errorf("ParsePaise(%q) accepted and gave %d", text, got)
		} else if !errors.Is(err, ErrAmount) {
			t.Errorf("ParsePaise(%q) gave %v, want an ErrAmount", text, err)
		}
	}
}

func TestFormatPaise(t *testing.T) {
	cases := map[Paise]string{0: "0.00", 5: "0.05", 50: "0.50", 125_050: "1250.50", -525: "-5.25", 576_000: "5760.00"}
	for amount, want := range cases {
		if got := FormatPaise(amount); got != want {
			t.Errorf("FormatPaise(%d) = %q, want %q", amount, got, want)
		}
	}
}

func TestParseGrams(t *testing.T) {
	good := []struct {
		text string
		want Milligrams
	}{
		{"12", 12_000},
		{"12.4", 12_400},
		{"12.345", 12_345},
		{"0.001", 1},
		{"0", 0},
		{"1,250", 1_250_000},
	}
	for _, tc := range good {
		got, err := ParseGrams(tc.text)
		if err != nil {
			t.Errorf("ParseGrams(%q): %v", tc.text, err)
			continue
		}
		if got != tc.want {
			t.Errorf("ParseGrams(%q) = %d mg, want %d", tc.text, got, tc.want)
		}
	}

	for _, text := range []string{"", "-1", "12.3456", "ten", "1.2.3"} {
		if got, err := ParseGrams(text); err == nil {
			t.Errorf("ParseGrams(%q) accepted and gave %d mg", text, got)
		} else if !errors.Is(err, ErrWeight) {
			t.Errorf("ParseGrams(%q) gave %v, want an ErrWeight", text, err)
		}
	}
}

func TestFormatGrams(t *testing.T) {
	cases := map[Milligrams]string{0: "0.000", 1: "0.001", 240: "0.240", 12_000: "12.000", 9_200: "9.200"}
	for weight, want := range cases {
		if got := FormatGrams(weight); got != want {
			t.Errorf("FormatGrams(%d) = %q, want %q", weight, got, want)
		}
	}
}

// TestRoundingIsHalfAwayFromZero pins the rounding rule the slip states, in
// both directions, including the exact halves where the rule shows.
func TestRoundingIsHalfAwayFromZero(t *testing.T) {
	cases := []struct {
		value, multiplier, divisor, want int64
	}{
		{1, 1, 2, 1},      // 0.5 -> 1
		{3, 1, 2, 2},      // 1.5 -> 2, not 2 by banker's luck
		{5, 1, 2, 3},      // 2.5 -> 3, not 2
		{-1, 1, 2, -1},    // -0.5 -> -1
		{-5, 1, 2, -3},    // -2.5 -> -3
		{1, -1, 2, -1},    // the sign may sit on either side
		{1000, 1, 3, 333}, // 333.33 -> 333
		{2000, 1, 3, 667}, // 666.67 -> 667
		{1_060, 420, 1000, 445},
		{0, 420, 1000, 0},
	}
	for _, tc := range cases {
		got, err := mulDivHalfUp(tc.value, tc.multiplier, tc.divisor)
		if err != nil {
			t.Errorf("mulDivHalfUp(%d, %d, %d): %v", tc.value, tc.multiplier, tc.divisor, err)
			continue
		}
		if got != tc.want {
			t.Errorf("mulDivHalfUp(%d, %d, %d) = %d, want %d", tc.value, tc.multiplier, tc.divisor, got, tc.want)
		}
	}

	if _, err := mulDivHalfUp(1, 1, 0); err == nil {
		t.Error("dividing by zero was not reported")
	}
	if _, err := mulDivHalfUp(1<<62, 1<<10, 1); err == nil {
		t.Error("an overflowing product was not reported")
	}
}
