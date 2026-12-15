package zari

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ErrNotWeighed is the refusal this tool is built around.
//
// If a return weighing was never recorded, the shortfall on that issue is
// UNKNOWN. It is not zero, and — the dangerous reading — it is not the whole
// issued weight either. A tool that defaults a missing weighing to a total
// loss takes the entire value of the issued zari out of a karigar's dues
// because of a blank line in a register, and on gold or silver zari that is
// more than a month's wages for work that may well have been returned in full.
//
// So the shortfall is reported as unknown, the reason is named in words, and
// every path that would turn it into money refuses.
var ErrNotWeighed = errors.New("the shortfall cannot be computed: a return weighing is missing")

// MaterialBalance is the zari account for one issue line.
//
// The accounting identity it exists to prove is:
//
//	issued = returned as work + returned as waste + permissible wastage + shortfall
//
// and it closes exactly, in whole milligrams, whenever the shortfall is known.
// When it is not known, the derived figures — the wastage applied and the
// shortfall — are left at zero AND flagged, so that no reader can mistake an
// un-weighed issue for a settled one.
type MaterialBalance struct {
	IssueSeq    int        `json:"issueSeq"`
	JobID       string     `json:"jobId"`
	KarigarCode string     `json:"karigarCode"`
	Material    string     `json:"material"`
	Technique   string     `json:"technique,omitempty"`
	IssuedOn    string     `json:"issuedOn"`
	IssuedMg    Milligrams `json:"issuedMg"`

	WorkWeighed    bool       `json:"workWeighed"`
	WorkMg         Milligrams `json:"workMg"`
	WorkWeighings  int        `json:"workWeighings"`
	WasteWeighed   bool       `json:"wasteWeighed"`
	WasteMg        Milligrams `json:"wasteMg"`
	WasteWeighings int        `json:"wasteWeighings"`
	Weighings      []Entry    `json:"weighings"`

	Closed   bool   `json:"closed"`
	ClosedOn string `json:"closedOn,omitempty"`

	AllowanceKind      AllowanceKind `json:"allowanceKind"`
	AllowanceMg        Milligrams    `json:"allowanceMg"`
	AllowanceText      string        `json:"allowanceText"`
	AllowanceBasis     string        `json:"allowanceBasis"`
	AllowanceAppliedMg Milligrams    `json:"allowanceAppliedMg"`

	ShortfallKnown bool       `json:"shortfallKnown"`
	ShortfallMg    Milligrams `json:"shortfallMg"`
	Pending        []string   `json:"pending"`

	DeductionSeq         int        `json:"deductionSeq,omitempty"`
	DeductedPaise        Paise      `json:"deductedPaise,omitempty"`
	DeductedShortfallMg  Milligrams `json:"deductedShortfallMg,omitempty"`
	ShortfallRatePerGram Paise      `json:"shortfallRatePaisePerGram,omitempty"`
}

// MaterialBalance computes the zari account for one issue, from the standing
// lines of the register and from nothing stored.
func (r *Register) MaterialBalance(issueSeq int) (MaterialBalance, error) {
	issue, ok := r.Issue(issueSeq)
	if !ok {
		return MaterialBalance{}, fmt.Errorf("%w: line %d is not a standing issue of material", ErrEntry, issueSeq)
	}

	allowance, err := issue.AllowanceFor()
	if err != nil {
		return MaterialBalance{}, err
	}

	balance := MaterialBalance{
		IssueSeq:       issue.Seq,
		JobID:          issue.JobID,
		KarigarCode:    issue.KarigarCode,
		Material:       issue.Material,
		Technique:      issue.Technique,
		IssuedOn:       issue.OnDate,
		IssuedMg:       issue.IssuedMg,
		Weighings:      []Entry{},
		AllowanceKind:  issue.AllowanceKind,
		AllowanceMg:    allowance,
		AllowanceText:  issue.AllowanceText(),
		AllowanceBasis: issue.AllowanceBasis,
		Pending:        []string{},
	}

	for _, e := range r.LiveEntries() {
		switch {
		case e.Kind == KindWeighing && e.IssueSeq == issue.Seq:
			balance.Weighings = append(balance.Weighings, e)
			if e.Weighing == WeighWork {
				// Presence is what marks a weighing as done. A reading of
				// nought grams is a reading; no line at all is not.
				balance.WorkWeighed = true
				balance.WorkMg += e.WeightMg
				balance.WorkWeighings++
			} else {
				balance.WasteWeighed = true
				balance.WasteMg += e.WeightMg
				balance.WasteWeighings++
			}
		case e.Kind == KindClose && e.IssueSeq == issue.Seq:
			balance.Closed, balance.ClosedOn = true, e.OnDate
		case e.Kind == KindDeduction && e.IssueSeq == issue.Seq:
			balance.DeductionSeq = e.Seq
			balance.DeductedPaise = e.AmountPaise
			balance.DeductedShortfallMg = e.ShortfallMg
			balance.ShortfallRatePerGram = e.ShortfallRatePerGram
		}
	}

	who := balance.KarigarCode
	if karigar, found := r.Karigar(balance.KarigarCode); found {
		who = karigar.Name
	}
	if !balance.Closed {
		balance.Pending = append(balance.Pending, fmt.Sprintf(
			"issue %d (job %s) is still out with %s — the material has not been handed back, so nothing is short yet",
			issue.Seq, issue.JobID, who))
	}
	if !balance.WorkWeighed {
		balance.Pending = append(balance.Pending, fmt.Sprintf(
			"issue %d (job %s): the %s that went into the piece has NOT been weighed. "+
				"The shortfall is unknown, not total — nothing has been deducted",
			issue.Seq, issue.JobID, issue.Material))
	}
	if !balance.WasteWeighed {
		balance.Pending = append(balance.Pending, fmt.Sprintf(
			"issue %d (job %s): the waste coming back has NOT been weighed. "+
				"The shortfall is unknown, not total — nothing has been deducted",
			issue.Seq, issue.JobID))
	}

	balance.ShortfallKnown = balance.Closed && balance.WorkWeighed && balance.WasteWeighed
	if !balance.ShortfallKnown {
		// Deliberately left at zero. The figures are not final, and a
		// not-final figure that looks final is how money goes missing from
		// somebody's wages.
		return balance, nil
	}

	unreturned := issue.IssuedMg - balance.WorkMg - balance.WasteMg
	if unreturned < 0 {
		// Appending a weighing that would do this is refused, so this can only
		// come from a hand-edited file. It is reported, never absorbed.
		return MaterialBalance{}, fmt.Errorf("%w: issue %d shows %s g weighed back against %s g issued",
			ErrOverReturn, issue.Seq, FormatGrams(balance.WorkMg+balance.WasteMg), FormatGrams(issue.IssuedMg))
	}
	balance.AllowanceAppliedMg = allowance
	if allowance > unreturned {
		// Unused allowance is not a credit to anybody.
		balance.AllowanceAppliedMg = unreturned
	}
	balance.ShortfallMg = unreturned - balance.AllowanceAppliedMg
	return balance, nil
}

// Identity checks the accounting identity and returns the arithmetic in the
// words that go on the karigar's slip, so the person being docked can add it
// up themselves.
func (b MaterialBalance) Identity() (bool, string) {
	if !b.ShortfallKnown {
		return false, fmt.Sprintf(
			"issued %s g; weighed back so far %s g. The balance does not close yet: %s",
			FormatGrams(b.IssuedMg), FormatGrams(b.WorkMg+b.WasteMg), strings.Join(b.Pending, "; "))
	}
	working := fmt.Sprintf("%s = %s + %s + %s + %s g",
		FormatGrams(b.IssuedMg), FormatGrams(b.WorkMg), FormatGrams(b.WasteMg),
		FormatGrams(b.AllowanceAppliedMg), FormatGrams(b.ShortfallMg))
	holds := b.IssuedMg == b.WorkMg+b.WasteMg+b.AllowanceAppliedMg+b.ShortfallMg
	return holds, working
}

// Deduction prices a known shortfall. It refuses an unknown one.
//
// This is the only place a material shortfall becomes money, and it is the
// gate: no weighing, no deduction. The rate is per gram and the result is
// rounded half away from zero, to the paisa.
func (b MaterialBalance) Deduction(ratePerGram Paise) (Paise, string, error) {
	if !b.ShortfallKnown {
		return 0, "", fmt.Errorf("%w: %s", ErrNotWeighed, strings.Join(b.Pending, "; "))
	}
	if ratePerGram < 0 {
		return 0, "", fmt.Errorf("%w: a rate per gram cannot be negative", ErrAmount)
	}
	amount, err := mulDivHalfUp(int64(b.ShortfallMg), int64(ratePerGram), 1000)
	if err != nil {
		return 0, "", err
	}
	working := fmt.Sprintf("%s g short x %s per gram = %s",
		FormatGrams(b.ShortfallMg), FormatPaise(ratePerGram), FormatPaise(Paise(amount)))
	return Paise(amount), working, nil
}

// Line is one line of a karigar's statement, with the effect it had on what is
// still payable to them.
type Line struct {
	Seq          int       `json:"seq"`
	Kind         Kind      `json:"kind"`
	OnDate       string    `json:"onDate"`
	RecordedAt   time.Time `json:"recordedAt"`
	JobID        string    `json:"jobId,omitempty"`
	What         string    `json:"what"`
	AmountPaise  Paise     `json:"amountPaise"`
	RunningPaise Paise     `json:"runningPaise"`
	Reversed     bool      `json:"reversed"`
	ReversedBy   int       `json:"reversedBy,omitempty"`
	Reason       string    `json:"reason,omitempty"`
}

// Account is what a karigar is owed today, derived by replaying the register.
type Account struct {
	KarigarCode     string            `json:"karigarCode"`
	KarigarName     string            `json:"karigarName"`
	EarnedPaise     Paise             `json:"earnedPaise"`
	DeductedPaise   Paise             `json:"deductedPaise"`
	AdvancedPaise   Paise             `json:"advancedPaise"`
	PaidPaise       Paise             `json:"paidPaise"`
	NetPayablePaise Paise             `json:"netPayablePaise"`
	Lines           []Line            `json:"lines"`
	Material        []MaterialBalance `json:"material"`
	Pending         []string          `json:"pending"`
	OpenJobs        []string          `json:"openJobs"`
}

// Account replays the register for one karigar.
//
// Nothing here is read from a stored total. Every figure is recomputed from
// the lines, every time, which is why replaying twice gives the same answer
// and why a hand-edited amount is caught rather than trusted: a work line's
// amount is re-priced from its job's frozen basis and rate, a deduction's
// amount is re-priced from its own frozen shortfall and rate, and a
// disagreement is reported loudly instead of being absorbed.
func (r *Register) Account(code string) (Account, error) {
	karigar, ok := r.Karigar(code)
	if !ok {
		return Account{}, fmt.Errorf("%w: %q", ErrUnknownKarigar, code)
	}

	account := Account{
		KarigarCode: karigar.Code,
		KarigarName: karigar.Name,
		Lines:       []Line{},
		Material:    []MaterialBalance{},
		Pending:     []string{},
		OpenJobs:    []string{},
	}
	reversed := r.Reversed()

	for _, e := range r.Entries {
		if e.KarigarCode != karigar.Code {
			continue
		}
		if e.Kind == KindReversal {
			continue
		}
		line := Line{
			Seq: e.Seq, Kind: e.Kind, OnDate: e.OnDate, RecordedAt: e.RecordedAt, JobID: e.JobID,
		}
		if by, cancelled := reversed[e.Seq]; cancelled {
			line.Reversed, line.ReversedBy = true, by
			if reversal, found := r.Entry(by); found {
				line.Reason = reversal.Reason
			}
		}

		switch e.Kind {
		case KindJob:
			line.What = fmt.Sprintf("job %s opened, priced %s at %s %s",
				e.JobID, e.Basis.Label(), FormatPaise(e.RatePaise), e.Basis.RateUnit())
			if !line.Reversed {
				account.OpenJobs = append(account.OpenJobs, e.JobID)
			}
		case KindWork:
			quote, err := Price(e.Basis, e.RatePaise, e.Quantity)
			if err != nil {
				return Account{}, fmt.Errorf("line %d cannot be priced: %w", e.Seq, err)
			}
			if quote.AmountPaise != e.AmountPaise {
				return Account{}, fmt.Errorf(
					"line %d says %s but its own basis and rate price it at %s — this register has been edited outside this tool and will not be totalled",
					e.Seq, FormatPaise(e.AmountPaise), FormatPaise(quote.AmountPaise))
			}
			line.What = fmt.Sprintf("work accepted on job %s — %s", e.JobID, quote.Working)
			line.AmountPaise = e.AmountPaise
			if !line.Reversed {
				account.EarnedPaise += e.AmountPaise
			}
		case KindDeduction:
			priced, err := mulDivHalfUp(int64(e.ShortfallMg), int64(e.ShortfallRatePerGram), 1000)
			if err != nil {
				return Account{}, fmt.Errorf("line %d cannot be priced: %w", e.Seq, err)
			}
			if Paise(priced) != e.AmountPaise {
				return Account{}, fmt.Errorf(
					"line %d says %s but %s g short at %s per gram comes to %s — this register has been edited outside this tool and will not be totalled",
					e.Seq, FormatPaise(e.AmountPaise), FormatGrams(e.ShortfallMg),
					FormatPaise(e.ShortfallRatePerGram), FormatPaise(Paise(priced)))
			}
			line.What = fmt.Sprintf("%s shortfall on issue %d — %s g short at %s per gram",
				e.Material, e.IssueSeq, FormatGrams(e.ShortfallMg), FormatPaise(e.ShortfallRatePerGram))
			line.AmountPaise = -e.AmountPaise
			if !line.Reversed {
				account.DeductedPaise += e.AmountPaise
			}
		case KindAdvance:
			line.What = "cash advance"
			line.AmountPaise = -e.AmountPaise
			if !line.Reversed {
				account.AdvancedPaise += e.AmountPaise
			}
		case KindPayment:
			line.What = "paid"
			line.AmountPaise = -e.AmountPaise
			if !line.Reversed {
				account.PaidPaise += e.AmountPaise
			}
		case KindIssue:
			line.What = fmt.Sprintf("%s g of %s issued for job %s (%s)",
				FormatGrams(e.IssuedMg), e.Material, e.JobID, e.AllowanceText())
		case KindWeighing:
			line.What = fmt.Sprintf("weighed back against issue %d: %s g of %s as %s",
				e.IssueSeq, FormatGrams(e.WeightMg), e.Material, e.Weighing)
		case KindClose:
			line.What = fmt.Sprintf("job %s handed back (issue %d)", e.JobID, e.IssueSeq)
		}

		if line.Reversed {
			line.AmountPaise = 0
		}
		account.NetPayablePaise = account.EarnedPaise - account.DeductedPaise -
			account.AdvancedPaise - account.PaidPaise
		line.RunningPaise = account.NetPayablePaise
		account.Lines = append(account.Lines, line)
	}

	for _, e := range r.LiveEntries() {
		if e.Kind != KindIssue || e.KarigarCode != karigar.Code {
			continue
		}
		balance, err := r.MaterialBalance(e.Seq)
		if err != nil {
			return Account{}, err
		}
		account.Material = append(account.Material, balance)
		account.Pending = append(account.Pending, balance.Pending...)
		if balance.ShortfallKnown && balance.ShortfallMg > 0 && balance.DeductionSeq == 0 {
			account.Pending = append(account.Pending, fmt.Sprintf(
				"issue %d (job %s): %s g of %s is short and no deduction has been posted for it",
				e.Seq, e.JobID, FormatGrams(balance.ShortfallMg), e.Material))
		}
	}
	return account, nil
}

// Balances returns the zari account for every standing issue, worst first: the
// issues whose shortfall nobody can compute yet come at the top, then the ones
// with material short and no deduction posted, then everything settled.
//
// The order is the point. An un-weighed issue is the thing most likely to be
// forgotten and the thing most likely to cost somebody their wages, so it is
// never at the bottom of a list.
func (r *Register) Balances() ([]MaterialBalance, error) {
	out := []MaterialBalance{}
	for _, e := range r.LiveEntries() {
		if e.Kind != KindIssue {
			continue
		}
		balance, err := r.MaterialBalance(e.Seq)
		if err != nil {
			return nil, err
		}
		out = append(out, balance)
	}
	rank := func(b MaterialBalance) int {
		switch {
		case !b.ShortfallKnown:
			return 0
		case b.ShortfallMg > 0 && b.DeductionSeq == 0:
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if rank(out[i]) != rank(out[j]) {
			return rank(out[i]) < rank(out[j])
		}
		return out[i].IssueSeq < out[j].IssueSeq
	})
	return out, nil
}

// JobSummary is one job as the board shows it: how it is priced, what has been
// earned on it, what material went out against it, and whether anything about
// it is still unsettled.
type JobSummary struct {
	Seq            int        `json:"seq"`
	JobID          string     `json:"jobId"`
	KarigarCode    string     `json:"karigarCode"`
	KarigarName    string     `json:"karigarName"`
	Design         string     `json:"design,omitempty"`
	Technique      string     `json:"technique,omitempty"`
	Basis          Basis      `json:"basis"`
	BasisLabel     string     `json:"basisLabel"`
	RatePaise      Paise      `json:"ratePaise"`
	RateUnit       string     `json:"rateUnit"`
	OpenedOn       string     `json:"openedOn"`
	Count          int64      `json:"count"`
	CountUnit      string     `json:"countUnit"`
	WorkLines      int        `json:"workLines"`
	EarnedPaise    Paise      `json:"earnedPaise"`
	IssuedMg       Milligrams `json:"issuedMg"`
	Issues         []int      `json:"issues"`
	ShortfallKnown bool       `json:"shortfallKnown"`
	Pending        []string   `json:"pending"`
}

// Jobs lists every open job, newest first.
func (r *Register) Jobs() ([]JobSummary, error) {
	live := r.LiveEntries()
	index := map[string]int{}
	out := []JobSummary{}

	for _, e := range live {
		if e.Kind != KindJob {
			continue
		}
		name := e.KarigarCode
		if karigar, found := r.Karigar(e.KarigarCode); found {
			name = karigar.Name
		}
		index[e.JobID] = len(out)
		out = append(out, JobSummary{
			Seq: e.Seq, JobID: e.JobID, KarigarCode: e.KarigarCode, KarigarName: name,
			Design: e.Design, Technique: e.Technique,
			Basis: e.Basis, BasisLabel: e.Basis.Label(), RatePaise: e.RatePaise, RateUnit: e.Basis.RateUnit(),
			OpenedOn: e.OnDate, CountUnit: e.Basis.CountUnit(),
			Issues: []int{}, ShortfallKnown: true, Pending: []string{},
		})
	}

	for _, e := range live {
		at, known := index[e.JobID]
		if !known {
			continue
		}
		switch e.Kind {
		case KindWork:
			count, _ := e.Quantity.Count(e.Basis)
			out[at].Count += count
			out[at].WorkLines++
			out[at].EarnedPaise += e.AmountPaise
		case KindIssue:
			balance, err := r.MaterialBalance(e.Seq)
			if err != nil {
				return nil, err
			}
			out[at].IssuedMg += e.IssuedMg
			out[at].Issues = append(out[at].Issues, e.Seq)
			out[at].Pending = append(out[at].Pending, balance.Pending...)
			if !balance.ShortfallKnown {
				out[at].ShortfallKnown = false
			}
		}
	}

	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq > out[j].Seq })
	return out, nil
}
