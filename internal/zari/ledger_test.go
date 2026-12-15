package zari

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestAppendRefusesAnUnknownKarigar(t *testing.T) {
	r := testRegister(t)
	_, err := r.Append(Entry{Kind: KindJob, KarigarCode: "NOBODY", OnDate: "2026-05-01",
		JobID: "JOB-1", Basis: BasisMotif, RatePaise: 5_000}, testNow)
	if !errors.Is(err, ErrUnknownKarigar) {
		t.Fatalf("want ErrUnknownKarigar, got %v", err)
	}
	if len(r.Entries) != 0 {
		t.Fatal("a refused line was written anyway")
	}
}

func TestAppendRefusesAnUnknownKind(t *testing.T) {
	r := testRegister(t)
	for _, kind := range []Kind{"", "Issue", "wage", "— choose —"} {
		if _, err := r.Append(Entry{Kind: kind, KarigarCode: "KR-1", OnDate: "2026-05-01"}, testNow); !errors.Is(err, ErrEntry) {
			t.Errorf("kind %q was accepted: %v", kind, err)
		}
	}
}

func TestAppendRefusesBadDates(t *testing.T) {
	r := testRegister(t)
	for _, date := range []string{"", "2026-13-01", "2026-02-30", "01/05/2026", "2026-05-21", "1999-12-31"} {
		_, err := r.Append(Entry{Kind: KindJob, KarigarCode: "KR-1", OnDate: date,
			JobID: "JOB-X", Basis: BasisMotif, RatePaise: 5_000}, testNow)
		if err == nil {
			t.Errorf("the date %q was accepted", date)
		}
	}
	// Today itself is fine, tomorrow is not.
	if _, err := r.Append(Entry{Kind: KindJob, KarigarCode: "KR-1", OnDate: "2026-05-20",
		JobID: "JOB-TODAY", Basis: BasisMotif, RatePaise: 5_000}, testNow); err != nil {
		t.Errorf("today was refused: %v", err)
	}
}

func TestRecordingTimeAndEventDateAreSeparate(t *testing.T) {
	r := testRegister(t)
	entry := mustAppend(t, r, Entry{Kind: KindJob, KarigarCode: "KR-1", OnDate: "2026-05-01",
		JobID: "JOB-1", Basis: BasisMotif, RatePaise: 5_000})
	if entry.OnDate != "2026-05-01" {
		t.Errorf("the event date was changed to %q", entry.OnDate)
	}
	if entry.RecordedAt.IsZero() || entry.RecordedAt.Format(dateLayout) != "2026-05-20" {
		t.Errorf("the recording time is %v, want the day the line was written", entry.RecordedAt)
	}
}

// TestAnIssueNeedsTheBasisOfItsAllowance — the structural block. Permissible
// wastage is a trade norm this tool ships none of, so an issue cannot be
// written until the operator has said where their figure comes from.
func TestAnIssueNeedsTheBasisOfItsAllowance(t *testing.T) {
	r := testRegister(t)
	openJob(t, r, "JOB-7")

	_, err := r.Append(Entry{Kind: KindIssue, KarigarCode: "KR-1", OnDate: "2026-05-01", JobID: "JOB-7",
		Material: "gold zari", IssuedMg: 12_000, AllowanceKind: AllowancePercent, AllowanceBp: 200}, testNow)
	if err == nil {
		t.Fatal("an issue was accepted with no stated basis for its permissible wastage")
	}
	if !strings.Contains(err.Error(), "wages") {
		t.Errorf("the refusal does not say why it matters: %v", err)
	}

	// And it will not take an allowance that does not say how it was expressed.
	_, err = r.Append(Entry{Kind: KindIssue, KarigarCode: "KR-1", OnDate: "2026-05-01", JobID: "JOB-7",
		Material: "gold zari", IssuedMg: 12_000, AllowanceBasis: "unit norm"}, testNow)
	if err == nil {
		t.Fatal("an issue was accepted with no allowance kind")
	}
	// Nor an allowance that is more than the issue, nor a share over 100%.
	_, err = r.Append(Entry{Kind: KindIssue, KarigarCode: "KR-1", OnDate: "2026-05-01", JobID: "JOB-7",
		Material: "gold zari", IssuedMg: 12_000, AllowanceKind: AllowanceFlat, AllowanceFlatMg: 13_000,
		AllowanceBasis: "unit norm"}, testNow)
	if err == nil {
		t.Fatal("an allowance heavier than the issue was accepted")
	}
	_, err = r.Append(Entry{Kind: KindIssue, KarigarCode: "KR-1", OnDate: "2026-05-01", JobID: "JOB-7",
		Material: "gold zari", IssuedMg: 12_000, AllowanceKind: AllowancePercent, AllowanceBp: 10_001,
		AllowanceBasis: "unit norm"}, testNow)
	if err == nil {
		t.Fatal("an allowance of more than 100% was accepted")
	}
	// An allowance of nothing at all is a real choice and is allowed.
	if _, err := r.Append(Entry{Kind: KindIssue, KarigarCode: "KR-1", OnDate: "2026-05-01", JobID: "JOB-7",
		Material: "gold zari", IssuedMg: 12_000, AllowanceKind: AllowancePercent, AllowanceBp: 0,
		AllowanceBasis: "no wastage allowed on this buyer's work"}, testNow); err != nil {
		t.Fatalf("a nil allowance with a stated basis was refused: %v", err)
	}
}

func TestWorkMustUseTheJobsFrozenBasis(t *testing.T) {
	r := testRegister(t)
	mustAppend(t, r, Entry{Kind: KindJob, KarigarCode: "KR-1", OnDate: "2026-05-01",
		JobID: "JOB-M", Design: "aari buti", Basis: BasisMotif, RatePaise: 2_500})

	// The week's work typed up against the wrong basis is refused at the form.
	_, err := r.Append(Entry{Kind: KindWork, KarigarCode: "KR-1", OnDate: "2026-05-04",
		JobID: "JOB-M", Basis: BasisStitch1000, Quantity: Quantity{Stitches: 48_000}}, testNow)
	if !errors.Is(err, ErrQuantityMismatch) {
		t.Fatalf("want ErrQuantityMismatch, got %v", err)
	}
	// So is a stitch count with no basis named at all, because the job counts
	// motifs and a stitch count is not a motif count.
	_, err = r.Append(Entry{Kind: KindWork, KarigarCode: "KR-1", OnDate: "2026-05-04",
		JobID: "JOB-M", Quantity: Quantity{Stitches: 48_000}}, testNow)
	if !errors.Is(err, ErrQuantityMismatch) {
		t.Fatalf("want ErrQuantityMismatch, got %v", err)
	}
	work := mustAppend(t, r, Entry{Kind: KindWork, KarigarCode: "KR-1", OnDate: "2026-05-04",
		JobID: "JOB-M", Quantity: Quantity{Motifs: 40}})
	if work.Basis != BasisMotif || work.AmountPaise != 100_000 {
		t.Fatalf("40 motifs at 25.00 = %s on basis %s, want 1000.00 per motif",
			FormatPaise(work.AmountPaise), work.Basis)
	}
}

func TestWorkMustNameAnOpenJobOfTheSameKarigar(t *testing.T) {
	r := testRegister(t)
	if err := r.PutKarigar(Karigar{Code: "KR-2", Name: "Shabnam Bano"}); err != nil {
		t.Fatal(err)
	}
	openJob(t, r, "JOB-7")

	if _, err := r.Append(Entry{Kind: KindWork, KarigarCode: "KR-1", OnDate: "2026-05-04",
		JobID: "JOB-NONE", Quantity: Quantity{Stitches: 1_000}}, testNow); err == nil {
		t.Error("work was posted against a job that is not open")
	}
	if _, err := r.Append(Entry{Kind: KindWork, KarigarCode: "KR-2", OnDate: "2026-05-04",
		JobID: "JOB-7", Quantity: Quantity{Stitches: 1_000}}, testNow); err == nil {
		t.Error("work was posted against another karigar's job")
	}
	if _, err := r.Append(Entry{Kind: KindJob, KarigarCode: "KR-1", OnDate: "2026-05-02",
		JobID: "JOB-7", Basis: BasisMotif, RatePaise: 100}, testNow); err == nil {
		t.Error("the same job reference was opened twice")
	}
}

func TestStrayFieldsNeverReachTheFile(t *testing.T) {
	r := testRegister(t)
	payment := mustAppend(t, r, Entry{Kind: KindPayment, KarigarCode: "KR-1", OnDate: "2026-05-08",
		AmountPaise: 100_000, IssuedMg: 9_999, Material: "gold zari", RatePaise: 4_242,
		AllowanceBp: 500, Supersedes: 3})
	if payment.IssuedMg != 0 || payment.Material != "" || payment.RatePaise != 0 ||
		payment.AllowanceBp != 0 || payment.Supersedes != 0 {
		t.Fatalf("a payment line kept fields that do not belong to it: %+v", payment)
	}
	if payment.AmountPaise != 100_000 {
		t.Fatalf("the amount was lost: %s", FormatPaise(payment.AmountPaise))
	}
	if _, err := r.Append(Entry{Kind: KindPayment, KarigarCode: "KR-1", OnDate: "2026-05-08"}, testNow); err == nil {
		t.Error("a payment of nothing was accepted")
	}
}

func TestWeighingRules(t *testing.T) {
	r := testRegister(t)
	openJob(t, r, "JOB-7")
	issue := issueZari(t, r, "JOB-7")

	if _, err := r.Append(Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-04",
		IssueSeq: issue.Seq, Weighing: "returned", WeightMg: 100}, testNow); err == nil {
		t.Error("a weighing of an unknown kind was accepted")
	}
	if _, err := r.Append(Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-04-28",
		IssueSeq: issue.Seq, Weighing: WeighWork, WeightMg: 100}, testNow); err == nil {
		t.Error("a weighing dated before the material went out was accepted")
	}
	if _, err := r.Append(Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-04",
		IssueSeq: 99, Weighing: WeighWork, WeightMg: 100}, testNow); err == nil {
		t.Error("a weighing against a line that is not an issue was accepted")
	}

	mustAppend(t, r, Entry{Kind: KindClose, KarigarCode: "KR-1", OnDate: "2026-05-04", IssueSeq: issue.Seq})
	if _, err := r.Append(Entry{Kind: KindClose, KarigarCode: "KR-1", OnDate: "2026-05-05",
		IssueSeq: issue.Seq}, testNow); err == nil {
		t.Error("the same issue was closed twice")
	}
}

// TestNothingIsWrittenBehindADeduction — once money has come off somebody's
// dues on the strength of a balance, a late weighing means reversing the
// deduction in the open, not quietly changing the figures behind it.
func TestNothingIsWrittenBehindADeduction(t *testing.T) {
	r := testRegister(t)
	openJob(t, r, "JOB-7")
	issue := issueZari(t, r, "JOB-7")
	mustAppend(t, r, Entry{Kind: KindClose, KarigarCode: "KR-1", OnDate: "2026-05-06", IssueSeq: issue.Seq})
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-06",
		IssueSeq: issue.Seq, Weighing: WeighWork, WeightMg: 9_200})
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-06",
		IssueSeq: issue.Seq, Weighing: WeighWaste, WeightMg: 1_000})
	deduction := mustAppend(t, r, Entry{Kind: KindDeduction, KarigarCode: "KR-1", OnDate: "2026-05-07",
		IssueSeq: issue.Seq, ShortfallRatePerGram: 420})

	if _, err := r.Append(Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-08",
		IssueSeq: issue.Seq, Weighing: WeighWaste, WeightMg: 400}, testNow); err == nil {
		t.Error("a weighing was written behind a standing deduction")
	}
	if _, err := r.Append(Entry{Kind: KindDeduction, KarigarCode: "KR-1", OnDate: "2026-05-08",
		IssueSeq: issue.Seq, ShortfallRatePerGram: 420}, testNow); err == nil {
		t.Error("a second deduction was posted against the same issue")
	}

	// Reverse it, and the late weighing goes in.
	mustAppend(t, r, Entry{Kind: KindReversal, KarigarCode: "KR-1", OnDate: "2026-05-08",
		Supersedes: deduction.Seq, Reason: "the karigar brought the rest of the katran the next day"})
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-08",
		IssueSeq: issue.Seq, Weighing: WeighWaste, WeightMg: 400})

	balance, err := r.MaterialBalance(issue.Seq)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if balance.ShortfallMg != 1_160 {
		t.Fatalf("shortfall %s g, want 1.160 after the late weighing", FormatGrams(balance.ShortfallMg))
	}
	account, err := r.Account("KR-1")
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	if account.DeductedPaise != 0 {
		t.Fatalf("the reversed deduction is still in the totals: %s", FormatPaise(account.DeductedPaise))
	}
	if len(account.Pending) == 0 {
		t.Fatal("a shortfall with no deduction posted is not flagged")
	}
}

// TestReversalIsTheOnlyCorrection — there is no edit and no delete, and a
// reversal has to say why and cannot be hidden.
func TestReversalIsTheOnlyCorrection(t *testing.T) {
	r := testRegister(t)
	openJob(t, r, "JOB-7")
	advance := mustAppend(t, r, Entry{Kind: KindAdvance, KarigarCode: "KR-1",
		OnDate: "2026-05-02", AmountPaise: 200_000})

	if _, err := r.Append(Entry{Kind: KindReversal, KarigarCode: "KR-1", OnDate: "2026-05-03",
		Supersedes: advance.Seq}, testNow); err == nil {
		t.Error("a reversal with no reason was accepted")
	}
	if _, err := r.Append(Entry{Kind: KindReversal, KarigarCode: "KR-1", OnDate: "2026-05-03",
		Supersedes: 404, Reason: "typo"}, testNow); err == nil {
		t.Error("a reversal of a line that does not exist was accepted")
	}

	reversal := mustAppend(t, r, Entry{Kind: KindReversal, KarigarCode: "KR-1", OnDate: "2026-05-03",
		Supersedes: advance.Seq, Reason: "entered against the wrong karigar"})

	if _, err := r.Append(Entry{Kind: KindReversal, KarigarCode: "KR-1", OnDate: "2026-05-04",
		Supersedes: advance.Seq, Reason: "again"}, testNow); err == nil {
		t.Error("the same line was reversed twice")
	}
	if _, err := r.Append(Entry{Kind: KindReversal, KarigarCode: "KR-1", OnDate: "2026-05-04",
		Supersedes: reversal.Seq, Reason: "undo the undo"}, testNow); err == nil {
		t.Error("a reversal was reversed")
	}

	account, err := r.Account("KR-1")
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	if account.AdvancedPaise != 0 {
		t.Fatalf("the reversed advance is still counted: %s", FormatPaise(account.AdvancedPaise))
	}
	// Both lines are still on the statement; nothing disappears.
	var found bool
	for _, line := range account.Lines {
		if line.Seq == advance.Seq {
			found = true
			if !line.Reversed || line.ReversedBy != reversal.Seq || line.Reason == "" {
				t.Errorf("the reversed line does not show what cancelled it: %+v", line)
			}
		}
	}
	if !found {
		t.Error("the reversed line has vanished from the statement")
	}
	if len(r.Entries) != 3 {
		t.Errorf("the register holds %d lines; nothing should ever be removed", len(r.Entries))
	}
}

func TestALineOthersStandOnCannotBePulledOut(t *testing.T) {
	r := testRegister(t)
	job := openJob(t, r, "JOB-7")
	issue := issueZari(t, r, "JOB-7")
	weighing := mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-04",
		IssueSeq: issue.Seq, Weighing: WeighWork, WeightMg: 9_200})

	if _, err := r.Append(Entry{Kind: KindReversal, KarigarCode: "KR-1", OnDate: "2026-05-05",
		Supersedes: job.Seq, Reason: "wrong rate"}, testNow); err == nil {
		t.Error("a job with a standing issue against it was reversed")
	}
	if _, err := r.Append(Entry{Kind: KindReversal, KarigarCode: "KR-1", OnDate: "2026-05-05",
		Supersedes: issue.Seq, Reason: "wrong weight"}, testNow); err == nil {
		t.Error("an issue with a standing weighing against it was reversed")
	}
	// In the right order it works.
	mustAppend(t, r, Entry{Kind: KindReversal, KarigarCode: "KR-1", OnDate: "2026-05-05",
		Supersedes: weighing.Seq, Reason: "the scale was not tared"})
	mustAppend(t, r, Entry{Kind: KindReversal, KarigarCode: "KR-1", OnDate: "2026-05-05",
		Supersedes: issue.Seq, Reason: "the weight issued was written down wrong"})
	if _, standing := r.Issue(issue.Seq); standing {
		t.Error("the reversed issue still stands")
	}
}

func TestSequenceNumbersAreNeverReused(t *testing.T) {
	r := testRegister(t)
	seen := map[int]bool{}
	for i := 0; i < 4; i++ {
		entry := mustAppend(t, r, Entry{Kind: KindAdvance, KarigarCode: "KR-1",
			OnDate: "2026-05-02", AmountPaise: 1_000})
		if seen[entry.Seq] {
			t.Fatalf("line number %d was used twice", entry.Seq)
		}
		seen[entry.Seq] = true
		if entry.Seq != i+1 {
			t.Fatalf("line number %d, want %d", entry.Seq, i+1)
		}
	}
}

func TestPutKarigarValidates(t *testing.T) {
	r := New()
	if err := r.PutKarigar(Karigar{Name: "No Code"}); err == nil {
		t.Error("a karigar with no code was accepted")
	}
	if err := r.PutKarigar(Karigar{Code: "KR-9"}); err == nil {
		t.Error("a karigar with no name was accepted")
	}
	if err := r.PutKarigar(Karigar{Code: " KR-9 ", Name: " Asha "}); err != nil {
		t.Fatalf("put: %v", err)
	}
	karigar, ok := r.Karigar("KR-9")
	if !ok || karigar.Name != "Asha" {
		t.Fatalf("the roll holds %+v", karigar)
	}
	if err := r.PutKarigar(Karigar{Code: "KR-9", Name: "Asha Devi"}); err != nil {
		t.Fatalf("correcting a name: %v", err)
	}
	if len(r.Karigars) != 1 {
		t.Errorf("correcting a name added a second person: %d on the roll", len(r.Karigars))
	}
}

func TestNormaliseSortsAndFillsEmptyLists(t *testing.T) {
	r := &Register{Entries: []Entry{{Seq: 3, Kind: KindAdvance}, {Seq: 1, Kind: KindJob}}}
	r.Normalise()
	if r.Karigars == nil || r.Defaults == nil || r.Rates == nil || r.Materials == nil {
		t.Error("a nil list survived Normalise")
	}
	if r.Entries[0].Seq != 1 || r.Entries[1].Seq != 3 {
		t.Errorf("the lines are not in order: %v", r.Entries)
	}
	if r.nextSeq() != 4 {
		t.Errorf("the next line number is %d, want 4", r.nextSeq())
	}
}

func TestAppendUsesTheClockItIsGiven(t *testing.T) {
	r := testRegister(t)
	later := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	entry, err := r.Append(Entry{Kind: KindAdvance, KarigarCode: "KR-1",
		OnDate: "2026-05-28", AmountPaise: 500}, later)
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	if entry.RecordedAt.Format(dateLayout) != "2026-06-01" {
		t.Errorf("recorded at %v", entry.RecordedAt)
	}
}
