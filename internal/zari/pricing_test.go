package zari

import (
	"errors"
	"testing"
)

// TestTheThreeBasesStayDistinct is the pricing guarantee: the same job, with
// all three of its measurements known, costs three different amounts, and the
// basis it was quoted on decides which one applies.
func TestTheThreeBasesStayDistinct(t *testing.T) {
	const rate Paise = 12_000 // 120.00 a unit, whatever the unit is

	stitched, err := Price(BasisStitch1000, rate, Quantity{Stitches: 48_000})
	if err != nil {
		t.Fatalf("stitch basis: %v", err)
	}
	motifs, err := Price(BasisMotif, rate, Quantity{Motifs: 36})
	if err != nil {
		t.Fatalf("motif basis: %v", err)
	}
	hours, err := Price(BasisHeadHour, rate, Quantity{HeadMinutes: 540})
	if err != nil {
		t.Fatalf("head-hour basis: %v", err)
	}

	if stitched.AmountPaise != 576_000 {
		t.Errorf("48000 stitches at 120.00 per 1000 = %s, want 5760.00", FormatPaise(stitched.AmountPaise))
	}
	if motifs.AmountPaise != 432_000 {
		t.Errorf("36 motifs at 120.00 each = %s, want 4320.00", FormatPaise(motifs.AmountPaise))
	}
	if hours.AmountPaise != 108_000 {
		t.Errorf("540 head-minutes at 120.00 per head-hour = %s, want 1080.00", FormatPaise(hours.AmountPaise))
	}
	if stitched.AmountPaise == motifs.AmountPaise || motifs.AmountPaise == hours.AmountPaise {
		t.Fatal("two bases gave the same amount for the same job")
	}

	// Every quote states which basis produced it and shows the arithmetic.
	for _, quote := range []Quote{stitched, motifs, hours} {
		if quote.BasisLabel == "" || quote.Working == "" || quote.RoundingRule == "" {
			t.Errorf("a quote on %s does not state its basis, working or rounding: %+v", quote.Basis, quote)
		}
	}
}

// TestAJobIsNeverRecostedOnAnotherBasis — a per-motif job handed a stitch
// count is refused, not converted. There is no honest conversion between a
// motif and a thousand stitches, and silently applying one under-prices the
// job or over-pays the karigar.
func TestAJobIsNeverRecostedOnAnotherBasis(t *testing.T) {
	_, err := Price(BasisMotif, 12_000, Quantity{Motifs: 36, Stitches: 48_000})
	if !errors.Is(err, ErrQuantityMismatch) {
		t.Fatalf("a per-motif job with a stitch count should be refused, got %v", err)
	}
	if _, err := Price(BasisStitch1000, 12_000, Quantity{Stitches: 48_000, HeadMinutes: 540}); !errors.Is(err, ErrQuantityMismatch) {
		t.Fatalf("a per-1000-stitch job with head-minutes should be refused, got %v", err)
	}
	if _, err := Price(BasisHeadHour, 12_000, Quantity{HeadMinutes: 540, Motifs: 36}); !errors.Is(err, ErrQuantityMismatch) {
		t.Fatalf("a head-hour job with a motif count should be refused, got %v", err)
	}
	// The right quantity alone always prices.
	if _, err := Price(BasisMotif, 12_000, Quantity{Motifs: 36}); err != nil {
		t.Fatalf("a per-motif job with motifs should price: %v", err)
	}
}

func TestPricingRoundsHalfUpToThePaisa(t *testing.T) {
	// 1 stitch at 5.00 per 1000 is half a paisa, and half a paisa goes up.
	quote, err := Price(BasisStitch1000, 500, Quantity{Stitches: 1})
	if err != nil {
		t.Fatalf("price: %v", err)
	}
	if quote.AmountPaise != 1 {
		t.Errorf("1 stitch at 5.00/1000 = %s, want 0.01", FormatPaise(quote.AmountPaise))
	}
	// 7 head-minutes at 100.00 per head-hour is 11.666... rupees.
	quote, err = Price(BasisHeadHour, 10_000, Quantity{HeadMinutes: 7})
	if err != nil {
		t.Fatalf("price: %v", err)
	}
	if quote.AmountPaise != 1_167 {
		t.Errorf("7 head-minutes at 100.00/head-hour = %s, want 11.67", FormatPaise(quote.AmountPaise))
	}
}

func TestPriceRefusesNonsense(t *testing.T) {
	if _, err := Price("per motif", 12_000, Quantity{Motifs: 1}); !errors.Is(err, ErrBasis) {
		t.Errorf("a label submitted as a basis should be refused, got %v", err)
	}
	if _, err := Price(BasisMotif, -1, Quantity{Motifs: 1}); err == nil {
		t.Error("a negative rate was accepted")
	}
	if _, err := Price(BasisMotif, 12_000, Quantity{Motifs: -1}); !errors.Is(err, ErrQuantityMismatch) {
		t.Error("a negative count was accepted")
	}
	if _, err := Price(BasisMotif, 12_000, Quantity{Motifs: MaxCount + 1}); err == nil {
		t.Error("an absurd count was accepted")
	}
}

// TestParseBasisRefusesLabelText — a select element with no explicit value
// submits its own label, so the server never trusts the string it is given.
func TestParseBasisRefusesLabelText(t *testing.T) {
	for _, text := range []string{"", "per 1000 stitches", "per motif", "per head-hour", "stitch", "— choose —"} {
		if _, err := ParseBasis(text); err == nil {
			t.Errorf("ParseBasis(%q) was accepted", text)
		}
	}
	for _, basis := range AllBases() {
		if _, err := ParseBasis(string(basis)); err != nil {
			t.Errorf("ParseBasis(%q): %v", basis, err)
		}
	}
}
