package zari

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// This file is the register itself: an append-only list of lines, and the rules
// about what may be appended to it.
//
// The register records money owed to named people and custody of precious
// metal issued to them, so it is append-only in the strict sense. There is no
// edit path and no delete path anywhere in this tool. A line is written once.
// A mistake is corrected by a REVERSAL — a new line, pointing at the line it
// cancels by number, carrying the operator's reason — and the right line is
// then written afterwards. The slip prints all three.
//
// Nothing here keeps a running total. Dues, advances and every zari balance
// are derived by replaying the lines (see balance.go), because a stored total
// and the lines behind it can disagree, and when they do, the stored total is
// the one people act on.

// Kind is what a line in the register records.
type Kind string

const (
	// KindJob opens a job and FREEZES how it is priced: the basis and the rate.
	KindJob Kind = "job"
	// KindIssue issues material to a karigar and FREEZES the permissible
	// wastage allowance that will be applied to it.
	KindIssue Kind = "issue"
	// KindWeighing records one weighing of material coming back. A weighing of
	// zero is a weighing; the absence of a weighing is not.
	KindWeighing Kind = "weighing"
	// KindClose records that the karigar has handed the job back, so the
	// weighings for it should now be complete.
	KindClose Kind = "close"
	// KindWork records work accepted, priced on the job's frozen basis.
	KindWork Kind = "work"
	// KindDeduction takes a computed material shortfall off the karigar's dues.
	// It can only be written when the shortfall is known.
	KindDeduction Kind = "deduction"
	// KindAdvance records cash handed to the karigar before the work is done.
	KindAdvance Kind = "advance"
	// KindPayment records money paid to the karigar.
	KindPayment Kind = "payment"
	// KindReversal cancels an earlier line.
	KindReversal Kind = "reversal"
)

// WeighKind is which of the two return weighings a line records.
//
// Material issued for an embroidery job comes back in two forms, and both have
// to go on the scales for the accounting identity to close: the zari that is
// now ON the piece, and the cuttings and leftover that come back loose.
type WeighKind string

const (
	// WeighWork is the zari that went into the piece.
	WeighWork WeighKind = "work"
	// WeighWaste is the katran, cuttings and unused thread handed back.
	WeighWaste WeighKind = "waste"
)

// AllowanceKind is how a job's permissible wastage was expressed.
type AllowanceKind string

const (
	// AllowancePercent is a share of the issued weight, in basis points.
	AllowancePercent AllowanceKind = "percent"
	// AllowanceFlat is a fixed weight, whatever was issued.
	AllowanceFlat AllowanceKind = "flat"
)

var (
	// ErrEntry is returned when a line may not be appended.
	ErrEntry = errors.New("this line cannot be written to the register")
	// ErrUnknownKarigar is returned for a karigar code not on the roll.
	ErrUnknownKarigar = errors.New("that karigar is not on the roll")
	// ErrOverReturn is returned when returns would exceed what was issued.
	ErrOverReturn = errors.New("more material has been weighed back than was issued")
)

const dateLayout = "2006-01-02"

// Entry is one line of the register. It is one struct with one field set per
// kind rather than nine types, because the register is one ordered list and
// its order is part of the record.
type Entry struct {
	Seq  int  `json:"seq"`
	Kind Kind `json:"kind"`

	// RecordedAt is when this line was written by the tool. OnDate is the day
	// the operator says the thing happened. They are different facts and the
	// register keeps both, labelled, side by side.
	RecordedAt time.Time `json:"recordedAt"`
	OnDate     string    `json:"onDate"`

	KarigarCode string `json:"karigarCode"`
	JobID       string `json:"jobId,omitempty"`
	Note        string `json:"note,omitempty"`

	// job
	Design    string `json:"design,omitempty"`
	Technique string `json:"technique,omitempty"`
	Basis     Basis  `json:"basis,omitempty"`
	RatePaise Paise  `json:"ratePaise,omitempty"`

	// work
	Quantity Quantity `json:"quantity"`

	// money: work, deduction, advance, payment
	AmountPaise Paise `json:"amountPaise,omitempty"`

	// issue — the allowance fields are a SNAPSHOT taken when the material went
	// out, never a reference to the current default. Changing a default later
	// must not be able to increase a karigar's shortfall on work already done.
	Material        string        `json:"material,omitempty"`
	IssuedMg        Milligrams    `json:"issuedMg,omitempty"`
	AllowanceKind   AllowanceKind `json:"allowanceKind,omitempty"`
	AllowanceBp     int           `json:"allowanceBp,omitempty"`
	AllowanceFlatMg Milligrams    `json:"allowanceFlatMg,omitempty"`
	AllowanceBasis  string        `json:"allowanceBasis,omitempty"`

	// weighing, close, deduction
	IssueSeq int        `json:"issueSeq,omitempty"`
	Weighing WeighKind  `json:"weighing,omitempty"`
	WeightMg Milligrams `json:"weightMg,omitempty"`

	// deduction — also a snapshot: the shortfall as computed at the moment it
	// was posted, and the rate that was applied to it.
	ShortfallMg          Milligrams `json:"shortfallMg,omitempty"`
	ShortfallRatePerGram Paise      `json:"shortfallRatePaisePerGram,omitempty"`

	// reversal
	Supersedes int    `json:"supersedes,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// Karigar is one person on the roll. This is contact detail, not register
// content: it may be corrected in place, and correcting a spelling does not
// touch a single line of the register, which refers to people by code.
type Karigar struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	Phone     string `json:"phone,omitempty"`
	Technique string `json:"technique,omitempty"`
	Note      string `json:"note,omitempty"`
}

// Unit is the embroidery unit's own name, printed at the head of a slip.
type Unit struct {
	Name  string `json:"name"`
	Place string `json:"place,omitempty"`
}

// AllowanceDefault is a permissible-wastage figure the operator has set for a
// technique and a material, to save retyping it on every issue.
//
// NOTHING IS SEEDED HERE. Permissible wastage on zari is a trade norm, not a
// rule of law: it varies by technique, by material, by unit and by what the
// karigar panel has agreed, and no published figure exists that this tool
// could honestly ship. An authoritative-looking wrong figure here would come
// straight out of a karigar's wages, so the list starts empty and the operator
// fills it in with figures they can stand behind.
type AllowanceDefault struct {
	Technique string        `json:"technique"`
	Material  string        `json:"material"`
	Kind      AllowanceKind `json:"kind"`
	Bp        int           `json:"bp"`
	FlatMg    Milligrams    `json:"flatMg"`
	Basis     string        `json:"basis"`
	SetOn     string        `json:"setOn"`
}

// MaterialRate is what the operator values a gram of a material at when a
// shortfall is recovered from dues. Also operator-set, also nothing seeded,
// and also snapshotted onto the deduction line that uses it.
type MaterialRate struct {
	Material     string `json:"material"`
	PaisePerGram Paise  `json:"paisePerGram"`
	Basis        string `json:"basis"`
	SetOn        string `json:"setOn"`
}

// Register is everything this tool keeps.
type Register struct {
	Unit      Unit               `json:"unit"`
	Karigars  []Karigar          `json:"karigars"`
	Defaults  []AllowanceDefault `json:"allowanceDefaults"`
	Rates     []MaterialRate     `json:"materialRates"`
	Entries   []Entry            `json:"entries"`
	Materials []string           `json:"materials"`
}

// New returns an empty register. Every list in it is empty on purpose.
func New() *Register {
	return &Register{
		Karigars:  []Karigar{},
		Defaults:  []AllowanceDefault{},
		Rates:     []MaterialRate{},
		Entries:   []Entry{},
		Materials: []string{},
	}
}

// Normalise repairs the shape of a register loaded from disk: nil slices
// become empty ones and the lines are put back in sequence order. It does not
// alter the content of any line.
func (r *Register) Normalise() {
	if r.Karigars == nil {
		r.Karigars = []Karigar{}
	}
	if r.Defaults == nil {
		r.Defaults = []AllowanceDefault{}
	}
	if r.Rates == nil {
		r.Rates = []MaterialRate{}
	}
	if r.Entries == nil {
		r.Entries = []Entry{}
	}
	if r.Materials == nil {
		r.Materials = []string{}
	}
	sort.SliceStable(r.Entries, func(i, j int) bool { return r.Entries[i].Seq < r.Entries[j].Seq })
}

// Karigar finds somebody on the roll.
func (r *Register) Karigar(code string) (Karigar, bool) {
	for _, k := range r.Karigars {
		if k.Code == code {
			return k, true
		}
	}
	return Karigar{}, false
}

// PutKarigar adds or corrects somebody on the roll. A code is never reused for
// a different person once the register refers to it, so the code itself cannot
// be changed here — a wrong code is retired by leaving it alone.
func (r *Register) PutKarigar(k Karigar) error {
	k.Code = strings.TrimSpace(k.Code)
	k.Name = strings.TrimSpace(k.Name)
	if k.Code == "" {
		return fmt.Errorf("%w: a karigar needs a short code", ErrEntry)
	}
	if k.Name == "" {
		return fmt.Errorf("%w: a karigar needs a name", ErrEntry)
	}
	for i := range r.Karigars {
		if r.Karigars[i].Code == k.Code {
			r.Karigars[i] = k
			return nil
		}
	}
	r.Karigars = append(r.Karigars, k)
	return nil
}

// Entry finds a line by its number.
func (r *Register) Entry(seq int) (Entry, bool) {
	for _, e := range r.Entries {
		if e.Seq == seq {
			return e, true
		}
	}
	return Entry{}, false
}

// Reversed reports every line number that a standing reversal has cancelled.
func (r *Register) Reversed() map[int]int {
	out := map[int]int{}
	for _, e := range r.Entries {
		if e.Kind == KindReversal && e.Supersedes != 0 {
			out[e.Supersedes] = e.Seq
		}
	}
	return out
}

// Live reports whether a line still stands.
func (r *Register) Live(seq int) bool {
	_, cancelled := r.Reversed()[seq]
	return !cancelled
}

// LiveEntries returns the lines that still stand, in register order, with
// reversals themselves left out.
func (r *Register) LiveEntries() []Entry {
	reversed := r.Reversed()
	out := make([]Entry, 0, len(r.Entries))
	for _, e := range r.Entries {
		if e.Kind == KindReversal {
			continue
		}
		if _, cancelled := reversed[e.Seq]; cancelled {
			continue
		}
		out = append(out, e)
	}
	return out
}

// Job returns the standing line that opened a job.
func (r *Register) Job(jobID string) (Entry, bool) {
	for _, e := range r.LiveEntries() {
		if e.Kind == KindJob && e.JobID == jobID {
			return e, true
		}
	}
	return Entry{}, false
}

// Issue returns the standing issue line with that number.
func (r *Register) Issue(seq int) (Entry, bool) {
	e, ok := r.Entry(seq)
	if !ok || e.Kind != KindIssue || !r.Live(seq) {
		return Entry{}, false
	}
	return e, true
}

// AllowanceFor computes the permissible wastage an issue line froze, from the
// snapshot on the line itself and from nothing else.
func (e Entry) AllowanceFor() (Milligrams, error) {
	switch e.AllowanceKind {
	case AllowanceFlat:
		return e.AllowanceFlatMg, nil
	case AllowancePercent:
		allowed, err := mulDivHalfUp(int64(e.IssuedMg), int64(e.AllowanceBp), 10_000)
		if err != nil {
			return 0, err
		}
		return Milligrams(allowed), nil
	}
	return 0, fmt.Errorf("%w: line %d does not say how its permissible wastage was set", ErrEntry, e.Seq)
}

// AllowanceText explains the allowance in the words that go on the slip.
func (e Entry) AllowanceText() string {
	switch e.AllowanceKind {
	case AllowanceFlat:
		return fmt.Sprintf("a flat %s g allowed on this issue", FormatGrams(e.AllowanceFlatMg))
	case AllowancePercent:
		return fmt.Sprintf("%s%% of the %s g issued", formatFixed(int64(e.AllowanceBp), 2), FormatGrams(e.IssuedMg))
	}
	return "not stated"
}
