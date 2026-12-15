package zari

import (
	"fmt"
	"strings"
	"time"
)

// Append validates one line and writes it to the end of the register.
//
// Every rule about what may be written lives here, and a line that breaks one
// is refused — the register is never left half-changed, because nothing is
// changed until the last check has passed.
//
// now is passed in rather than read from the clock so the tests can be exact
// about dates. It fixes two things: the recording time stamped on the line,
// and what counts as the future.
func (r *Register) Append(in Entry, now time.Time) (Entry, error) {
	kind, err := parseKind(string(in.Kind))
	if err != nil {
		return Entry{}, err
	}

	code := strings.TrimSpace(in.KarigarCode)
	if _, ok := r.Karigar(code); !ok {
		return Entry{}, fmt.Errorf("%w: %q — add them to the roll first", ErrUnknownKarigar, code)
	}

	onDate, err := checkDate(in.OnDate, now)
	if err != nil {
		return Entry{}, err
	}

	// Start from a clean line and copy across only the fields this kind uses,
	// so a stray weight on a payment or a stray rate on an advance can never
	// reach the stored file and confuse a later reader.
	out := Entry{
		Kind:        kind,
		RecordedAt:  now.UTC().Truncate(time.Second),
		OnDate:      onDate,
		KarigarCode: code,
		Note:        strings.TrimSpace(in.Note),
	}

	switch kind {
	case KindJob:
		err = r.prepareJob(&out, in)
	case KindWork:
		err = r.prepareWork(&out, in)
	case KindIssue:
		err = r.prepareIssue(&out, in)
	case KindWeighing:
		err = r.prepareWeighing(&out, in)
	case KindClose:
		err = r.prepareClose(&out, in)
	case KindDeduction:
		err = r.prepareDeduction(&out, in)
	case KindAdvance, KindPayment:
		err = preparePayment(&out, in)
	case KindReversal:
		err = r.prepareReversal(&out, in)
	}
	if err != nil {
		return Entry{}, err
	}

	out.Seq = r.nextSeq()
	r.Entries = append(r.Entries, out)
	if out.Material != "" {
		r.noteMaterial(out.Material)
	}
	return out, nil
}

func (r *Register) nextSeq() int {
	highest := 0
	for _, e := range r.Entries {
		if e.Seq > highest {
			highest = e.Seq
		}
	}
	return highest + 1
}

func (r *Register) noteMaterial(material string) {
	for _, known := range r.Materials {
		if known == material {
			return
		}
	}
	r.Materials = append(r.Materials, material)
}

func parseKind(text string) (Kind, error) {
	for _, kind := range []Kind{KindJob, KindIssue, KindWeighing, KindClose,
		KindWork, KindDeduction, KindAdvance, KindPayment, KindReversal} {
		if string(kind) == text {
			return kind, nil
		}
	}
	return "", fmt.Errorf("%w: %q is not a kind of line this register keeps", ErrEntry, text)
}

// checkDate holds the two back-dating rules that apply to every line: nothing
// is dated in the future, and nothing is dated before this tool could sensibly
// have been used. The event date and the recording time stay separate.
func checkDate(text string, now time.Time) (string, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return "", fmt.Errorf("%w: every line needs the date the thing happened", ErrEntry)
	}
	parsed, err := time.Parse(dateLayout, trimmed)
	if err != nil {
		return "", fmt.Errorf("%w: %q is not a date written as YYYY-MM-DD", ErrEntry, trimmed)
	}
	normalised := parsed.Format(dateLayout)
	if normalised != trimmed {
		return "", fmt.Errorf("%w: %q is not a real date", ErrEntry, trimmed)
	}
	if normalised > now.Format(dateLayout) {
		return "", fmt.Errorf("%w: %s is in the future; a register is written up after the event, not before it", ErrEntry, normalised)
	}
	if normalised < "2000-01-01" {
		return "", fmt.Errorf("%w: %s is too far back to be a real entry", ErrEntry, normalised)
	}
	return normalised, nil
}

func (r *Register) prepareJob(out *Entry, in Entry) error {
	out.JobID = strings.TrimSpace(in.JobID)
	if out.JobID == "" {
		return fmt.Errorf("%w: a job needs a reference of its own", ErrEntry)
	}
	if _, exists := r.Job(out.JobID); exists {
		return fmt.Errorf("%w: job %s is already open; reverse it before opening it again", ErrEntry, out.JobID)
	}
	basis, err := ParseBasis(string(in.Basis))
	if err != nil {
		return err
	}
	if in.RatePaise <= 0 {
		return fmt.Errorf("%w: a job needs a rate %s", ErrEntry, basis.RateUnit())
	}
	if in.RatePaise > MaxPaise {
		return fmt.Errorf("%w: that rate is larger than this tool will hold", ErrEntry)
	}
	out.Basis = basis
	out.RatePaise = in.RatePaise
	out.Design = strings.TrimSpace(in.Design)
	out.Technique = strings.TrimSpace(in.Technique)
	return nil
}

func (r *Register) prepareWork(out *Entry, in Entry) error {
	job, err := r.jobFor(in, out.KarigarCode)
	if err != nil {
		return err
	}
	out.JobID = job.JobID

	// The basis on the work line must be the one the job was quoted on. This
	// is the refusal that stops a per-motif job being re-costed per thousand
	// stitches by whoever is typing up the week's work.
	if in.Basis != "" && in.Basis != job.Basis {
		return fmt.Errorf("%w: job %s was priced %s and work against it must be too, not %s",
			ErrQuantityMismatch, job.JobID, job.Basis.Label(), in.Basis.Label())
	}

	quote, err := Price(job.Basis, job.RatePaise, in.Quantity)
	if err != nil {
		return err
	}
	if quote.Count <= 0 {
		return fmt.Errorf("%w: work posted against job %s needs a count in %s",
			ErrEntry, job.JobID, job.Basis.CountUnit())
	}
	if in.AmountPaise != 0 && in.AmountPaise != quote.AmountPaise {
		return fmt.Errorf("%w: %s does not price out at %s on this job's frozen rate; it comes to %s",
			ErrEntry, quote.Working, FormatPaise(in.AmountPaise), FormatPaise(quote.AmountPaise))
	}
	out.Basis = job.Basis
	out.RatePaise = job.RatePaise
	out.Quantity = in.Quantity
	out.AmountPaise = quote.AmountPaise
	return nil
}

func (r *Register) prepareIssue(out *Entry, in Entry) error {
	job, err := r.jobFor(in, out.KarigarCode)
	if err != nil {
		return err
	}
	out.JobID = job.JobID
	out.Technique = strings.TrimSpace(in.Technique)
	if out.Technique == "" {
		out.Technique = job.Technique
	}

	out.Material = strings.TrimSpace(in.Material)
	if out.Material == "" {
		return fmt.Errorf("%w: say what was issued — gold zari, silver zari, dabka, stones", ErrEntry)
	}
	if in.IssuedMg <= 0 {
		return fmt.Errorf("%w: an issue needs a weight in milligrams", ErrEntry)
	}
	if in.IssuedMg > MaxMilligrams {
		return fmt.Errorf("%w: that weight is heavier than this tool will hold", ErrEntry)
	}
	out.IssuedMg = in.IssuedMg

	// The allowance is snapshotted here and read from here ever after. A
	// default changed next month cannot reach back and widen or narrow it.
	switch in.AllowanceKind {
	case AllowancePercent:
		if in.AllowanceBp < 0 || in.AllowanceBp > 10_000 {
			return fmt.Errorf("%w: a permissible wastage of %s%% is not a share of the issue",
				ErrEntry, formatFixed(int64(in.AllowanceBp), 2))
		}
		out.AllowanceKind, out.AllowanceBp = AllowancePercent, in.AllowanceBp
	case AllowanceFlat:
		if in.AllowanceFlatMg < 0 {
			return fmt.Errorf("%w: a permissible wastage cannot be negative", ErrEntry)
		}
		if in.AllowanceFlatMg > in.IssuedMg {
			return fmt.Errorf("%w: a permissible wastage of %s g is more than the %s g issued",
				ErrEntry, FormatGrams(in.AllowanceFlatMg), FormatGrams(in.IssuedMg))
		}
		out.AllowanceKind, out.AllowanceFlatMg = AllowanceFlat, in.AllowanceFlatMg
	default:
		return fmt.Errorf("%w: say whether the permissible wastage is a percentage of the issue or a flat weight", ErrEntry)
	}

	// Permissible wastage is a trade norm and this tool ships none. The figure
	// has to come from somewhere the operator can name, and the issue is
	// refused until they have named it — because this figure is the difference
	// between a karigar being paid and being docked.
	out.AllowanceBasis = strings.TrimSpace(in.AllowanceBasis)
	if out.AllowanceBasis == "" {
		return fmt.Errorf("%w: state where this permissible wastage comes from — your unit's own norm, "+
			"what the karigar panel agreed, the buyer's terms — and when it was set. "+
			"It is deducted from a person's wages, so it cannot go in unattributed", ErrEntry)
	}
	return nil
}

func (r *Register) prepareWeighing(out *Entry, in Entry) error {
	issue, err := r.issueFor(in, out.KarigarCode)
	if err != nil {
		return err
	}
	out.IssueSeq, out.JobID, out.Material = issue.Seq, issue.JobID, issue.Material

	switch in.Weighing {
	case WeighWork, WeighWaste:
		out.Weighing = in.Weighing
	default:
		return fmt.Errorf("%w: a weighing is either of the work that came back or of the waste that came back", ErrEntry)
	}

	// Zero is allowed and is a real reading: the karigar brought back no waste
	// at all, and somebody put it on the scales and saw nought. That is a
	// different fact from nobody weighing it, and the register keeps them
	// apart by whether this line exists.
	if in.WeightMg < 0 {
		return fmt.Errorf("%w: a weighing cannot be negative", ErrEntry)
	}
	if in.WeightMg > MaxMilligrams {
		return fmt.Errorf("%w: that weight is heavier than this tool will hold", ErrEntry)
	}
	out.WeightMg = in.WeightMg

	if out.OnDate < issue.OnDate {
		return fmt.Errorf("%w: %s is before the material went out on %s", ErrEntry, out.OnDate, issue.OnDate)
	}

	// Nothing may be written behind a deduction that still stands. Once money
	// has come off somebody's dues on the strength of a balance, the weighings
	// that produced it are settled; a late weighing means reversing the
	// deduction first, in the open.
	if seq, posted := r.liveDeduction(issue.Seq); posted {
		return fmt.Errorf("%w: line %d has already taken a shortfall off this issue; reverse it before weighing anything else back",
			ErrEntry, seq)
	}

	work, waste := r.weighedBack(issue.Seq)
	if work+waste+out.WeightMg > issue.IssuedMg {
		return fmt.Errorf("%w: %s g was issued on line %d, %s g has already been weighed back, and this weighing of %s g would make %s g",
			ErrOverReturn, FormatGrams(issue.IssuedMg), issue.Seq, FormatGrams(work+waste),
			FormatGrams(out.WeightMg), FormatGrams(work+waste+out.WeightMg))
	}
	return nil
}

func (r *Register) prepareClose(out *Entry, in Entry) error {
	issue, err := r.issueFor(in, out.KarigarCode)
	if err != nil {
		return err
	}
	out.IssueSeq, out.JobID, out.Material = issue.Seq, issue.JobID, issue.Material
	if out.OnDate < issue.OnDate {
		return fmt.Errorf("%w: %s is before the material went out on %s", ErrEntry, out.OnDate, issue.OnDate)
	}
	for _, e := range r.LiveEntries() {
		if e.Kind == KindClose && e.IssueSeq == issue.Seq {
			return fmt.Errorf("%w: line %d already records this job coming back", ErrEntry, e.Seq)
		}
	}
	return nil
}

func (r *Register) prepareDeduction(out *Entry, in Entry) error {
	issue, err := r.issueFor(in, out.KarigarCode)
	if err != nil {
		return err
	}
	out.IssueSeq, out.JobID, out.Material = issue.Seq, issue.JobID, issue.Material

	if seq, posted := r.liveDeduction(issue.Seq); posted {
		return fmt.Errorf("%w: line %d has already taken a shortfall off this issue", ErrEntry, seq)
	}

	balance, err := r.MaterialBalance(issue.Seq)
	if err != nil {
		return err
	}
	// The refusal this whole tool is built around. An unknown shortfall is not
	// a shortfall of everything; it is a weighing somebody still has to do.
	if !balance.ShortfallKnown {
		return fmt.Errorf("%w: %s", ErrNotWeighed, strings.Join(balance.Pending, "; "))
	}
	if balance.ShortfallMg == 0 {
		return fmt.Errorf("%w: there is no shortfall on issue %d to deduct", ErrEntry, issue.Seq)
	}

	if in.ShortfallRatePerGram <= 0 {
		return fmt.Errorf("%w: say what a gram of %s is worth before recovering it from somebody's wages", ErrEntry, issue.Material)
	}
	if in.ShortfallRatePerGram > MaxPaise {
		return fmt.Errorf("%w: that rate is larger than this tool will hold", ErrEntry)
	}
	amount, err := mulDivHalfUp(int64(balance.ShortfallMg), int64(in.ShortfallRatePerGram), 1000)
	if err != nil {
		return err
	}
	out.ShortfallMg = balance.ShortfallMg
	out.ShortfallRatePerGram = in.ShortfallRatePerGram
	out.AmountPaise = Paise(amount)
	return nil
}

func preparePayment(out *Entry, in Entry) error {
	if in.AmountPaise <= 0 {
		return fmt.Errorf("%w: an amount is needed, in paise", ErrEntry)
	}
	if in.AmountPaise > MaxPaise {
		return fmt.Errorf("%w: that amount is larger than this tool will hold", ErrEntry)
	}
	out.AmountPaise = in.AmountPaise
	out.JobID = strings.TrimSpace(in.JobID)
	return nil
}

func (r *Register) prepareReversal(out *Entry, in Entry) error {
	target, ok := r.Entry(in.Supersedes)
	if !ok {
		return fmt.Errorf("%w: there is no line %d to reverse", ErrEntry, in.Supersedes)
	}
	if target.Kind == KindReversal {
		return fmt.Errorf("%w: line %d is itself a reversal; write the corrected line instead", ErrEntry, target.Seq)
	}
	if !r.Live(target.Seq) {
		return fmt.Errorf("%w: line %d has already been reversed", ErrEntry, target.Seq)
	}
	if target.KarigarCode != out.KarigarCode {
		return fmt.Errorf("%w: line %d belongs to %s", ErrEntry, target.Seq, target.KarigarCode)
	}
	out.Reason = strings.TrimSpace(in.Reason)
	if out.Reason == "" {
		return fmt.Errorf("%w: a reversal carries the reason for it; that is what makes it a correction and not a deletion", ErrEntry)
	}

	// A line that other standing lines were built on cannot be pulled out from
	// under them. Reverse the lines that depend on it first, visibly, in order.
	for _, e := range r.LiveEntries() {
		if e.Seq == target.Seq {
			continue
		}
		switch {
		case target.Kind == KindJob && e.JobID == target.JobID && (e.Kind == KindWork || e.Kind == KindIssue):
			return fmt.Errorf("%w: line %d still stands against job %s; reverse it first", ErrEntry, e.Seq, target.JobID)
		case target.Kind == KindIssue && e.IssueSeq == target.Seq:
			return fmt.Errorf("%w: line %d still stands against issue %d; reverse it first", ErrEntry, e.Seq, target.Seq)
		}
	}

	out.Supersedes = target.Seq
	out.JobID = target.JobID
	out.IssueSeq = target.IssueSeq
	return nil
}

// jobFor resolves and checks the job a line is written against.
func (r *Register) jobFor(in Entry, karigar string) (Entry, error) {
	jobID := strings.TrimSpace(in.JobID)
	if jobID == "" {
		return Entry{}, fmt.Errorf("%w: say which job this is against", ErrEntry)
	}
	job, ok := r.Job(jobID)
	if !ok {
		return Entry{}, fmt.Errorf("%w: job %s is not open on this register", ErrEntry, jobID)
	}
	if job.KarigarCode != karigar {
		return Entry{}, fmt.Errorf("%w: job %s belongs to %s, not %s", ErrEntry, jobID, job.KarigarCode, karigar)
	}
	return job, nil
}

// issueFor resolves and checks the issue a weighing, a close or a deduction is
// written against.
func (r *Register) issueFor(in Entry, karigar string) (Entry, error) {
	if in.IssueSeq == 0 {
		return Entry{}, fmt.Errorf("%w: say which issue line this is against", ErrEntry)
	}
	issue, ok := r.Issue(in.IssueSeq)
	if !ok {
		return Entry{}, fmt.Errorf("%w: line %d is not a standing issue of material", ErrEntry, in.IssueSeq)
	}
	if issue.KarigarCode != karigar {
		return Entry{}, fmt.Errorf("%w: issue %d belongs to %s, not %s", ErrEntry, issue.Seq, issue.KarigarCode, karigar)
	}
	return issue, nil
}

// liveDeduction reports a standing deduction against an issue.
func (r *Register) liveDeduction(issueSeq int) (int, bool) {
	for _, e := range r.LiveEntries() {
		if e.Kind == KindDeduction && e.IssueSeq == issueSeq {
			return e.Seq, true
		}
	}
	return 0, false
}

// weighedBack totals the standing weighings against an issue, by kind.
func (r *Register) weighedBack(issueSeq int) (work, waste Milligrams) {
	for _, e := range r.LiveEntries() {
		if e.Kind != KindWeighing || e.IssueSeq != issueSeq {
			continue
		}
		if e.Weighing == WeighWork {
			work += e.WeightMg
		} else {
			waste += e.WeightMg
		}
	}
	return work, waste
}
