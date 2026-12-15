package zari

import (
	"errors"
	"fmt"
)

// Basis is how a job is priced. An embroidery unit quotes the same garment
// three different ways depending on who is asking and what the work is, and
// the three are not interchangeable: a design quoted at so much per motif
// costs something quite different per thousand stitches, and silently
// re-costing it on the other basis is how a job gets under-priced.
//
// So the basis is chosen once, when the job is opened, and frozen there with
// its rate. Work posted against the job must name the same basis and carry the
// quantity that basis counts; anything else is refused rather than converted.
type Basis string

const (
	// BasisStitch1000 prices machine embroidery by stitch count, at a rate per
	// thousand stitches — the figure a Schiffli or multi-head machine's own
	// counter gives at the end of a design.
	BasisStitch1000 Basis = "stitch-1000"
	// BasisMotif prices hand work by the piece of the design: so many rupees a
	// buti, a flower, a border repeat. Aari and zardozi work is usually quoted
	// this way.
	BasisMotif Basis = "motif"
	// BasisHeadHour prices machine time rather than output: the rate is per
	// head per hour, and the quantity is head-minutes, so a six-head machine
	// run for ninety minutes is 540 head-minutes.
	BasisHeadHour Basis = "head-hour"
)

var (
	// ErrBasis is returned for a basis this tool does not price on.
	ErrBasis = errors.New("that is not a pricing basis this tool knows")
	// ErrQuantityMismatch is returned when the quantity given is not the one
	// the job's basis counts. It is deliberately a refusal and not a
	// conversion: there is no honest way to turn motifs into stitches.
	ErrQuantityMismatch = errors.New("the quantity does not match the basis the job was priced on")
)

// AllBases lists the bases in the order the interface offers them.
func AllBases() []Basis { return []Basis{BasisStitch1000, BasisMotif, BasisHeadHour} }

// ParseBasis validates a basis that arrived from a form or a data file. The
// interface sends one of these three strings and nothing else, but a select
// element will cheerfully submit its own label text, so the server checks.
func ParseBasis(text string) (Basis, error) {
	for _, basis := range AllBases() {
		if string(basis) == text {
			return basis, nil
		}
	}
	return "", fmt.Errorf("%w: %q", ErrBasis, text)
}

// Label is how the basis reads on a quote and on a karigar's slip.
func (b Basis) Label() string {
	switch b {
	case BasisStitch1000:
		return "per 1000 stitches"
	case BasisMotif:
		return "per motif"
	case BasisHeadHour:
		return "per head-hour"
	}
	return string(b)
}

// RateUnit is what the rate is a rate of.
func (b Basis) RateUnit() string {
	switch b {
	case BasisStitch1000:
		return "per 1000 stitches"
	case BasisMotif:
		return "per motif"
	case BasisHeadHour:
		return "per head-hour"
	}
	return ""
}

// CountUnit is what the quantity is counted in.
func (b Basis) CountUnit() string {
	switch b {
	case BasisStitch1000:
		return "stitches"
	case BasisMotif:
		return "motifs"
	case BasisHeadHour:
		return "head-minutes"
	}
	return ""
}

// Quantity is the measured work. Exactly one field belongs to any one basis,
// and Price refuses a Quantity that has filled in more than the one its basis
// counts — see ErrQuantityMismatch.
type Quantity struct {
	Stitches    int64 `json:"stitches"`
	Motifs      int64 `json:"motifs"`
	HeadMinutes int64 `json:"headMinutes"`
}

// Count returns the quantity the basis counts, and whether any quantity
// belonging to another basis was also supplied.
func (q Quantity) Count(basis Basis) (count int64, crossed bool) {
	switch basis {
	case BasisStitch1000:
		return q.Stitches, q.Motifs != 0 || q.HeadMinutes != 0
	case BasisMotif:
		return q.Motifs, q.Stitches != 0 || q.HeadMinutes != 0
	case BasisHeadHour:
		return q.HeadMinutes, q.Stitches != 0 || q.Motifs != 0
	}
	return 0, false
}

// Quote is a priced piece of work with its reasoning attached. Every quote and
// every slip states the basis it was priced on and shows the arithmetic, so
// the figure can be checked by the person being paid it.
type Quote struct {
	Basis        Basis    `json:"basis"`
	BasisLabel   string   `json:"basisLabel"`
	RatePaise    Paise    `json:"ratePaise"`
	RateUnit     string   `json:"rateUnit"`
	Count        int64    `json:"count"`
	CountUnit    string   `json:"countUnit"`
	Quantity     Quantity `json:"quantity"`
	AmountPaise  Paise    `json:"amountPaise"`
	Working      string   `json:"working"`
	RoundingRule string   `json:"roundingRule"`
}

// Price computes what a piece of work earns under one basis at one rate.
//
//	stitch-1000  amount = rate x stitches / 1000
//	motif        amount = rate x motifs
//	head-hour    amount = rate x head-minutes / 60
//
// Each divisor is different, which is the whole point: the three bases give
// three different answers from the same job, and nothing here converts between
// them.
func Price(basis Basis, rate Paise, quantity Quantity) (Quote, error) {
	if _, err := ParseBasis(string(basis)); err != nil {
		return Quote{}, err
	}
	if rate < 0 {
		return Quote{}, fmt.Errorf("%w: a rate cannot be negative", ErrAmount)
	}
	if rate > MaxPaise {
		return Quote{}, fmt.Errorf("%w: that rate is larger than this tool will hold", ErrAmount)
	}

	count, crossed := quantity.Count(basis)
	if crossed {
		return Quote{}, fmt.Errorf("%w: this job is priced %s, so give it a figure in %s and nothing else",
			ErrQuantityMismatch, basis.Label(), basis.CountUnit())
	}
	if count < 0 {
		return Quote{}, fmt.Errorf("%w: a count of %s cannot be negative", ErrQuantityMismatch, basis.CountUnit())
	}
	if count > MaxCount {
		return Quote{}, fmt.Errorf("%w: %d %s is more than this tool will hold", ErrQuantityMismatch, count, basis.CountUnit())
	}

	divisor := int64(1)
	switch basis {
	case BasisStitch1000:
		divisor = 1000
	case BasisHeadHour:
		divisor = 60
	}

	amount, err := mulDivHalfUp(int64(rate), count, divisor)
	if err != nil {
		return Quote{}, err
	}

	quote := Quote{
		Basis:        basis,
		BasisLabel:   basis.Label(),
		RatePaise:    rate,
		RateUnit:     basis.RateUnit(),
		Count:        count,
		CountUnit:    basis.CountUnit(),
		Quantity:     quantity,
		AmountPaise:  Paise(amount),
		RoundingRule: "rounded half away from zero, to the paisa",
	}
	switch basis {
	case BasisStitch1000:
		quote.Working = fmt.Sprintf("%d stitches / 1000 x %s = %s",
			count, FormatPaise(rate), FormatPaise(quote.AmountPaise))
	case BasisMotif:
		quote.Working = fmt.Sprintf("%d motifs x %s = %s",
			count, FormatPaise(rate), FormatPaise(quote.AmountPaise))
	case BasisHeadHour:
		quote.Working = fmt.Sprintf("%d head-minutes / 60 x %s = %s",
			count, FormatPaise(rate), FormatPaise(quote.AmountPaise))
	}
	return quote, nil
}
