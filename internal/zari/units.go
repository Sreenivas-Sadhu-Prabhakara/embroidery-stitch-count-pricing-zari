// Package zari holds the arithmetic this tool exists for: pricing embroidery
// work under three different bases, and accounting for the gold- and
// silver-wrapped zari thread that is issued to a karigar by weight.
//
// Two rules run through every file in this package.
//
// Weights are whole MILLIGRAMS and money is whole PAISE. There is no float64
// anywhere in the arithmetic, in Go or in the browser. A tenth of a gram of
// gold zari is money, and a binary float cannot hold a tenth of a gram
// exactly. Amounts and weights arrive over the API as text and are parsed
// once into integers; a float in a hand-edited data file is refused by the
// decoder rather than quietly rounded.
//
// A missing weighing is not a zero weighing. If nobody put the returned work
// on the scales, the shortfall is UNKNOWN, and this package refuses to turn an
// unknown into a deduction. A tool that reads "nobody weighed it" as "none of
// it came back" takes a month's wages off a karigar because of a blank line in
// a register, and on gold zari it can take more than a month's wages. See
// balance.go.
package zari

import (
	"errors"
	"fmt"
	"strings"
)

// Paise is an amount of money in whole paise. One rupee is 100 paise.
type Paise int64

// Milligrams is a weight in whole milligrams. One gram is 1000 milligrams.
// Every weight in this tool — issued, returned, wasted, short — is in this
// unit, and the field names in the stored file say so.
type Milligrams int64

// The limits keep every product in this package inside int64 by a wide margin,
// and they also catch the typing mistake that matters: a rate entered in
// rupees where paise were meant, or grams where kilograms were meant.
const (
	// MaxPaise is one crore rupees, far above any single embroidery job.
	MaxPaise Paise = 100_000_000_00
	// MaxMilligrams is one tonne. Zari is issued in grams and tens of grams.
	MaxMilligrams Milligrams = 1_000_000_000
	// MaxCount caps a stitch count, a motif count or a head-minute figure.
	MaxCount int64 = 1_000_000_000
)

var (
	// ErrAmount is returned for anything that is not a well-formed amount.
	ErrAmount = errors.New("that is not an amount this tool will accept")
	// ErrWeight is returned for anything that is not a well-formed weight.
	ErrWeight = errors.New("that is not a weight this tool will accept")
)

// ParsePaise reads an amount of rupees written as text — "1250", "1250.5",
// "1,250.50" — into whole paise. Two decimal places is the limit, because
// paise is the smallest unit this tool keeps; a third place is refused rather
// than rounded away, since a rate typed with one digit too many is a mistake
// worth surfacing at the form.
func ParsePaise(text string) (Paise, error) {
	units, err := parseFixed(text, 2)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrAmount, err)
	}
	amount := Paise(units)
	if amount > MaxPaise || amount < -MaxPaise {
		return 0, fmt.Errorf("%w: %s is larger than this tool will hold", ErrAmount, strings.TrimSpace(text))
	}
	return amount, nil
}

// FormatPaise writes an amount as rupees with two decimal places and no
// thousands separators, so the figure on a slip is read the same way by
// everyone looking at it.
func FormatPaise(amount Paise) string { return formatFixed(int64(amount), 2) }

// ParseGrams reads a weight written in grams as text — "12", "12.4",
// "12.345" — into whole milligrams. Three decimal places is the limit, which
// is a milligram; a jeweller's scale in an embroidery unit reads to a
// centigram at best.
func ParseGrams(text string) (Milligrams, error) {
	units, err := parseFixed(text, 3)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrWeight, err)
	}
	weight := Milligrams(units)
	if weight < 0 {
		return 0, fmt.Errorf("%w: a weight cannot be negative", ErrWeight)
	}
	if weight > MaxMilligrams {
		return 0, fmt.Errorf("%w: %s g is heavier than this tool will hold", ErrWeight, strings.TrimSpace(text))
	}
	return weight, nil
}

// FormatGrams writes a weight as grams with three decimal places. The unit is
// never implied: every caller prints "g" beside it.
func FormatGrams(weight Milligrams) string { return formatFixed(int64(weight), 3) }

// parseFixed converts decimal text into an integer number of the smallest unit,
// where places is how many decimal digits that unit represents. It accepts
// spaces and commas as grouping, a single leading sign, and nothing else.
func parseFixed(text string, places int) (int64, error) {
	clean := strings.Map(func(r rune) rune {
		if r == ',' || r == ' ' || r == '\t' || r == '_' {
			return -1
		}
		return r
	}, text)
	if clean == "" {
		return 0, errors.New("it is blank")
	}

	negative := false
	switch clean[0] {
	case '-':
		negative, clean = true, clean[1:]
	case '+':
		clean = clean[1:]
	}
	if clean == "" {
		return 0, errors.New("it is only a sign")
	}

	whole, fraction, hasPoint := strings.Cut(clean, ".")
	if strings.Contains(fraction, ".") {
		return 0, errors.New("it has more than one decimal point")
	}
	if hasPoint && fraction == "" && whole == "" {
		return 0, errors.New("it is only a decimal point")
	}
	if len(fraction) > places {
		return 0, fmt.Errorf("it is written to %d decimal places and this tool keeps %d", len(fraction), places)
	}

	digits := whole + fraction + strings.Repeat("0", places-len(fraction))
	if digits == "" {
		return 0, errors.New("it has no digits")
	}
	var units int64
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("%q is not a digit", string(r))
		}
		if units > (1<<62)/10 {
			return 0, errors.New("it has far too many digits")
		}
		units = units*10 + int64(r-'0')
	}
	if negative {
		units = -units
	}
	return units, nil
}

// formatFixed is the inverse of parseFixed.
func formatFixed(units int64, places int) string {
	sign := ""
	if units < 0 {
		sign, units = "-", -units
	}
	divisor := int64(1)
	for i := 0; i < places; i++ {
		divisor *= 10
	}
	return fmt.Sprintf("%s%d.%0*d", sign, units/divisor, places, units%divisor)
}

// mulDivHalfUp computes value * multiplier / divisor in integers, rounding a
// half away from zero — the rounding every money figure in this tool uses, and
// the one stated on the slip. Half away from zero is the rule a karigar can
// check by hand: half a paisa rounds up to a whole one, never to the even
// neighbour.
//
// It reports an error rather than overflowing or dividing by zero, because a
// silently wrong wage is worse than a refused one.
func mulDivHalfUp(value, multiplier, divisor int64) (int64, error) {
	if divisor == 0 {
		return 0, errors.New("cannot divide by zero")
	}
	if divisor < 0 {
		value, divisor = -value, -divisor
	}
	negative := (value < 0) != (multiplier < 0)
	magnitude, err := absolute(value)
	if err != nil {
		return 0, err
	}
	factor, err := absolute(multiplier)
	if err != nil {
		return 0, err
	}
	if factor != 0 && magnitude > (1<<62)/factor {
		return 0, errors.New("the figures are too large to multiply exactly")
	}
	product := magnitude * factor
	result := (product + divisor/2) / divisor
	if negative {
		result = -result
	}
	return result, nil
}

func absolute(value int64) (int64, error) {
	if value == -1<<63 {
		return 0, errors.New("the figure is too large")
	}
	if value < 0 {
		return -value, nil
	}
	return value, nil
}

// ParsePercentBp reads a percentage written as text — "2", "2.5", "0.75" —
// into basis points, so a permissible wastage of two and a half per cent is
// kept as the integer 250 and never as 0.025.
func ParsePercentBp(text string) (int, error) {
	units, err := parseFixed(text, 2)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrAmount, err)
	}
	if units < 0 || units > 10_000 {
		return 0, fmt.Errorf("%w: %s is not a percentage between 0 and 100", ErrAmount, strings.TrimSpace(text))
	}
	return int(units), nil
}
