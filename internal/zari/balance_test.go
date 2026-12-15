package zari

import (
	"errors"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 5, 20, 10, 0, 0, 0, time.UTC)

func testRegister(t *testing.T) *Register {
	t.Helper()
	r := New()
	r.Unit = Unit{Name: "Noor Zari Works", Place: "Bareilly"}
	if err := r.PutKarigar(Karigar{Code: "KR-1", Name: "Rafiq Ansari", Technique: "zardozi"}); err != nil {
		t.Fatalf("roll: %v", err)
	}
	return r
}

func mustAppend(t *testing.T, r *Register, e Entry) Entry {
	t.Helper()
	out, err := r.Append(e, testNow)
	if err != nil {
		t.Fatalf("appending a %s line: %v", e.Kind, err)
	}
	return out
}

// openJob opens a job priced per thousand stitches at 120.00.
func openJob(t *testing.T, r *Register, jobID string) Entry {
	t.Helper()
	return mustAppend(t, r, Entry{
		Kind: KindJob, KarigarCode: "KR-1", OnDate: "2026-05-01", JobID: jobID,
		Design: "dupatta border", Technique: "zardozi",
		Basis: BasisStitch1000, RatePaise: 12000,
	})
}

// issueZari issues 12.000 g of gold zari with a 2% allowance.
func issueZari(t *testing.T, r *Register, jobID string) Entry {
	t.Helper()
	return mustAppend(t, r, Entry{
		Kind: KindIssue, KarigarCode: "KR-1", OnDate: "2026-05-01", JobID: jobID,
		Material: "gold zari", IssuedMg: 12_000,
		AllowanceKind: AllowancePercent, AllowanceBp: 200,
		AllowanceBasis: "unit norm agreed with the karigar panel, set 2026-04-01",
	})
}

// TestMissingWeighingIsNeverATotalLoss is the test this tool exists for.
//
// The work came back and was weighed. The waste was never put on the scales.
// The shortfall is therefore unknown — and the wrong answer here, the one that
// would wipe out a karigar's dues, is to treat the un-weighed return as nil
// and call the whole 12 g of gold zari short.
func TestMissingWeighingIsNeverATotalLoss(t *testing.T) {
	r := testRegister(t)
	openJob(t, r, "JOB-7")
	issue := issueZari(t, r, "JOB-7")
	mustAppend(t, r, Entry{Kind: KindWork, KarigarCode: "KR-1", OnDate: "2026-05-04",
		JobID: "JOB-7", Quantity: Quantity{Stitches: 48_000}})
	mustAppend(t, r, Entry{Kind: KindClose, KarigarCode: "KR-1", OnDate: "2026-05-04", IssueSeq: issue.Seq})
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-04",
		IssueSeq: issue.Seq, Weighing: WeighWork, WeightMg: 9_200})

	balance, err := r.MaterialBalance(issue.Seq)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if balance.ShortfallKnown {
		t.Fatal("the shortfall is reported as known while the waste return has never been weighed")
	}
	if balance.ShortfallMg != 0 {
		t.Fatalf("an unknown shortfall must not carry a figure; got %s g", FormatGrams(balance.ShortfallMg))
	}
	if balance.ShortfallMg == balance.IssuedMg {
		t.Fatal("a missing weighing has been treated as a total loss of the issued zari")
	}
	if !balance.WorkWeighed || balance.WasteWeighed {
		t.Fatalf("weighed state wrong: work %v, waste %v", balance.WorkWeighed, balance.WasteWeighed)
	}
	if len(balance.Pending) == 0 || !strings.Contains(strings.Join(balance.Pending, " "), "waste") {
		t.Fatalf("the missing weighing is not named in the pending reasons: %v", balance.Pending)
	}

	// It cannot be priced.
	if _, _, err := balance.Deduction(420); !errors.Is(err, ErrNotWeighed) {
		t.Fatalf("pricing an unknown shortfall should give ErrNotWeighed, got %v", err)
	}

	// And it cannot be posted to the register either.
	_, err = r.Append(Entry{Kind: KindDeduction, KarigarCode: "KR-1", OnDate: "2026-05-05",
		IssueSeq: issue.Seq, ShortfallRatePerGram: 420}, testNow)
	if !errors.Is(err, ErrNotWeighed) {
		t.Fatalf("posting a deduction from an unknown shortfall should be refused with ErrNotWeighed, got %v", err)
	}

	// The dues are untouched: the karigar is owed everything the work earned.
	account, err := r.Account("KR-1")
	if err != nil {
		t.Fatalf("account: %v", err)
	}
	if account.DeductedPaise != 0 {
		t.Fatalf("something was deducted from an unknown shortfall: %s", FormatPaise(account.DeductedPaise))
	}
	if account.NetPayablePaise != account.EarnedPaise {
		t.Fatalf("net payable %s is not the %s earned", FormatPaise(account.NetPayablePaise), FormatPaise(account.EarnedPaise))
	}
	if len(account.Pending) == 0 {
		t.Fatal("an account with an un-weighed return reads as settled")
	}

	// And the slip says so, where the figure would have been.
	slip, err := r.Slip("KR-1", "2026-05-20")
	if err != nil {
		t.Fatalf("slip: %v", err)
	}
	for _, want := range []string{"NOT WEIGHED", "NOT COMPUTED", "A missing weighing is NOT a nil return",
		"THIS SLIP IS NOT FINAL"} {
		if !strings.Contains(slip, want) {
			t.Fatalf("the slip does not say %q:\n%s", want, slip)
		}
	}
	if strings.Contains(slip, "12.000 g short") {
		t.Fatalf("the slip prices the whole issued weight as short:\n%s", slip)
	}
}

// TestWeighedAsZeroIsNotTheSameAsNotWeighed proves the distinction the whole
// design rests on. Somebody put the waste on the scales and read nought: that
// is a fact, the shortfall is known, and it is recoverable.
func TestWeighedAsZeroIsNotTheSameAsNotWeighed(t *testing.T) {
	r := testRegister(t)
	openJob(t, r, "JOB-7")
	issue := issueZari(t, r, "JOB-7")
	mustAppend(t, r, Entry{Kind: KindClose, KarigarCode: "KR-1", OnDate: "2026-05-04", IssueSeq: issue.Seq})
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-04",
		IssueSeq: issue.Seq, Weighing: WeighWork, WeightMg: 9_200})
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-04",
		IssueSeq: issue.Seq, Weighing: WeighWaste, WeightMg: 0})

	balance, err := r.MaterialBalance(issue.Seq)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if !balance.WasteWeighed {
		t.Fatal("a weighing that read nought grams has not been counted as a weighing")
	}
	if !balance.ShortfallKnown {
		t.Fatalf("the shortfall should be known once both returns are weighed: %v", balance.Pending)
	}
	// 12.000 issued - 9.200 work - 0 waste - 0.240 allowed = 2.560 g
	if balance.AllowanceAppliedMg != 240 {
		t.Fatalf("allowance applied %s g, want 0.240", FormatGrams(balance.AllowanceAppliedMg))
	}
	if balance.ShortfallMg != 2_560 {
		t.Fatalf("shortfall %s g, want 2.560", FormatGrams(balance.ShortfallMg))
	}
	if _, _, err := balance.Deduction(420); err != nil {
		t.Fatalf("a known shortfall should price: %v", err)
	}
}

// TestAccountingIdentityHolds checks that
// issued = work + waste + permissible wastage + shortfall
// closes exactly, in whole milligrams, across the shapes a real job takes.
func TestAccountingIdentityHolds(t *testing.T) {
	cases := []struct {
		name          string
		issuedMg      Milligrams
		allowanceKind AllowanceKind
		bp            int
		flatMg        Milligrams
		work          []Milligrams
		waste         []Milligrams
		wantAllowance Milligrams
		wantShortfall Milligrams
	}{
		{
			name: "a whole job back with a little short", issuedMg: 12_000,
			allowanceKind: AllowancePercent, bp: 200,
			work: []Milligrams{9_200}, waste: []Milligrams{1_500},
			wantAllowance: 240, wantShortfall: 1_060,
		},
		{
			name: "a part return: most of it is still unaccounted for", issuedMg: 20_000,
			allowanceKind: AllowancePercent, bp: 150,
			work: []Milligrams{4_000}, waste: []Milligrams{500},
			wantAllowance: 300, wantShortfall: 15_200,
		},
		{
			name: "returned across two weighings on different days", issuedMg: 30_000,
			allowanceKind: AllowancePercent, bp: 250,
			work: []Milligrams{12_000, 9_500}, waste: []Milligrams{3_250, 4_500},
			wantAllowance: 750, wantShortfall: 0,
		},
		{
			name: "a flat allowance, nothing short", issuedMg: 8_000,
			allowanceKind: AllowanceFlat, flatMg: 500,
			work: []Milligrams{7_000}, waste: []Milligrams{1_000},
			wantAllowance: 0, wantShortfall: 0,
		},
		{
			name: "nothing came back at all, and it was weighed", issuedMg: 5_000,
			allowanceKind: AllowancePercent, bp: 100,
			work: []Milligrams{0}, waste: []Milligrams{0},
			wantAllowance: 50, wantShortfall: 4_950,
		},
		{
			name: "the allowance is wider than what is missing", issuedMg: 10_000,
			allowanceKind: AllowanceFlat, flatMg: 900,
			work: []Milligrams{9_600}, waste: []Milligrams{0},
			wantAllowance: 400, wantShortfall: 0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := testRegister(t)
			openJob(t, r, "JOB-1")
			issue := mustAppend(t, r, Entry{
				Kind: KindIssue, KarigarCode: "KR-1", OnDate: "2026-05-01", JobID: "JOB-1",
				Material: "gold zari", IssuedMg: tc.issuedMg,
				AllowanceKind: tc.allowanceKind, AllowanceBp: tc.bp, AllowanceFlatMg: tc.flatMg,
				AllowanceBasis: "unit norm, set 2026-04-01",
			})
			mustAppend(t, r, Entry{Kind: KindClose, KarigarCode: "KR-1", OnDate: "2026-05-06", IssueSeq: issue.Seq})
			for _, mg := range tc.work {
				mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-06",
					IssueSeq: issue.Seq, Weighing: WeighWork, WeightMg: mg})
			}
			for _, mg := range tc.waste {
				mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-07",
					IssueSeq: issue.Seq, Weighing: WeighWaste, WeightMg: mg})
			}

			balance, err := r.MaterialBalance(issue.Seq)
			if err != nil {
				t.Fatalf("balance: %v", err)
			}
			if !balance.ShortfallKnown {
				t.Fatalf("shortfall unknown: %v", balance.Pending)
			}
			if balance.AllowanceAppliedMg != tc.wantAllowance {
				t.Errorf("allowance applied %s g, want %s", FormatGrams(balance.AllowanceAppliedMg), FormatGrams(tc.wantAllowance))
			}
			if balance.ShortfallMg != tc.wantShortfall {
				t.Errorf("shortfall %s g, want %s", FormatGrams(balance.ShortfallMg), FormatGrams(tc.wantShortfall))
			}
			holds, working := balance.Identity()
			if !holds {
				t.Fatalf("the identity does not close: %s", working)
			}
			if balance.IssuedMg != balance.WorkMg+balance.WasteMg+balance.AllowanceAppliedMg+balance.ShortfallMg {
				t.Fatal("issued is not work + waste + wastage + shortfall")
			}
		})
	}
}

// TestReturnBeyondWhatWasIssuedIsRefused — a weighing that would make the
// returns heavier than the issue is a scale error or the wrong issue line, and
// it is refused rather than netted off into a negative shortfall.
func TestReturnBeyondWhatWasIssuedIsRefused(t *testing.T) {
	r := testRegister(t)
	openJob(t, r, "JOB-7")
	issue := issueZari(t, r, "JOB-7")
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-04",
		IssueSeq: issue.Seq, Weighing: WeighWork, WeightMg: 9_200})

	_, err := r.Append(Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-04",
		IssueSeq: issue.Seq, Weighing: WeighWaste, WeightMg: 3_000}, testNow)
	if !errors.Is(err, ErrOverReturn) {
		t.Fatalf("weighing 12.200 g back against a 12.000 g issue should be refused, got %v", err)
	}
	// The register is unchanged by a refused line.
	if work, waste := r.weighedBack(issue.Seq); work != 9_200 || waste != 0 {
		t.Fatalf("a refused weighing changed the register: work %s, waste %s", FormatGrams(work), FormatGrams(waste))
	}
	// Up to the issued weight exactly is fine.
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-04",
		IssueSeq: issue.Seq, Weighing: WeighWaste, WeightMg: 2_800})
}

// TestAllowanceIsFrozenAtIssue — the operator changes the unit's default
// permissible wastage after the material has gone out. The issue already made
// must not move, because a wider or narrower allowance applied retroactively
// changes what a karigar is docked for work already done.
func TestAllowanceIsFrozenAtIssue(t *testing.T) {
	r := testRegister(t)
	r.Defaults = []AllowanceDefault{{
		Technique: "zardozi", Material: "gold zari", Kind: AllowancePercent, Bp: 200,
		Basis: "unit norm agreed with the karigar panel", SetOn: "2026-04-01",
	}}
	openJob(t, r, "JOB-7")
	issue := issueZari(t, r, "JOB-7")
	mustAppend(t, r, Entry{Kind: KindClose, KarigarCode: "KR-1", OnDate: "2026-05-06", IssueSeq: issue.Seq})
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-06",
		IssueSeq: issue.Seq, Weighing: WeighWork, WeightMg: 9_200})
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-06",
		IssueSeq: issue.Seq, Weighing: WeighWaste, WeightMg: 1_500})

	before, err := r.MaterialBalance(issue.Seq)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}

	// The unit tightens its norm from 2% to 0.5%, which on a retroactive
	// reading would turn a 1.060 g shortfall into 1.240 g.
	r.Defaults = []AllowanceDefault{{
		Technique: "zardozi", Material: "gold zari", Kind: AllowancePercent, Bp: 50,
		Basis: "revised after a buyer audit", SetOn: "2026-05-18",
	}}

	after, err := r.MaterialBalance(issue.Seq)
	if err != nil {
		t.Fatalf("balance after the default changed: %v", err)
	}
	if after.AllowanceMg != before.AllowanceMg || after.AllowanceAppliedMg != before.AllowanceAppliedMg {
		t.Fatalf("the allowance on an existing issue moved with the default: %s g -> %s g",
			FormatGrams(before.AllowanceAppliedMg), FormatGrams(after.AllowanceAppliedMg))
	}
	if after.ShortfallMg != before.ShortfallMg {
		t.Fatalf("the shortfall on work already done moved with the default: %s g -> %s g",
			FormatGrams(before.ShortfallMg), FormatGrams(after.ShortfallMg))
	}
	if after.ShortfallMg != 1_060 {
		t.Fatalf("shortfall %s g, want 1.060 from the snapshot", FormatGrams(after.ShortfallMg))
	}
	if after.AllowanceBasis != "unit norm agreed with the karigar panel, set 2026-04-01" {
		t.Fatalf("the basis recorded at issue was overwritten: %q", after.AllowanceBasis)
	}

	// A new issue takes the new figure; the old one keeps the old.
	openJob(t, r, "JOB-8")
	fresh := mustAppend(t, r, Entry{
		Kind: KindIssue, KarigarCode: "KR-1", OnDate: "2026-05-19", JobID: "JOB-8",
		Material: "gold zari", IssuedMg: 12_000,
		AllowanceKind: AllowancePercent, AllowanceBp: 50,
		AllowanceBasis: "revised after a buyer audit, set 2026-05-18",
	})
	freshBalance, err := r.MaterialBalance(fresh.Seq)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if freshBalance.AllowanceMg != 60 {
		t.Fatalf("the new issue should allow 0.060 g, got %s", FormatGrams(freshBalance.AllowanceMg))
	}
}

// TestReplayGivesTheSameBalanceTwice — nothing is stored as a running total,
// so replaying the register must give the same answer every time, and the
// answer must not depend on having replayed it before.
func TestReplayGivesTheSameBalanceTwice(t *testing.T) {
	r := testRegister(t)
	openJob(t, r, "JOB-7")
	issue := issueZari(t, r, "JOB-7")
	mustAppend(t, r, Entry{Kind: KindWork, KarigarCode: "KR-1", OnDate: "2026-05-04",
		JobID: "JOB-7", Quantity: Quantity{Stitches: 48_000}})
	mustAppend(t, r, Entry{Kind: KindAdvance, KarigarCode: "KR-1", OnDate: "2026-05-02", AmountPaise: 200_000})
	mustAppend(t, r, Entry{Kind: KindClose, KarigarCode: "KR-1", OnDate: "2026-05-06", IssueSeq: issue.Seq})
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-06",
		IssueSeq: issue.Seq, Weighing: WeighWork, WeightMg: 9_200})
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-06",
		IssueSeq: issue.Seq, Weighing: WeighWaste, WeightMg: 1_500})
	mustAppend(t, r, Entry{Kind: KindDeduction, KarigarCode: "KR-1", OnDate: "2026-05-07",
		IssueSeq: issue.Seq, ShortfallRatePerGram: 420})
	mustAppend(t, r, Entry{Kind: KindPayment, KarigarCode: "KR-1", OnDate: "2026-05-08", AmountPaise: 100_000})

	first, err := r.Account("KR-1")
	if err != nil {
		t.Fatalf("first replay: %v", err)
	}
	second, err := r.Account("KR-1")
	if err != nil {
		t.Fatalf("second replay: %v", err)
	}

	if first.EarnedPaise != second.EarnedPaise || first.DeductedPaise != second.DeductedPaise ||
		first.AdvancedPaise != second.AdvancedPaise || first.PaidPaise != second.PaidPaise ||
		first.NetPayablePaise != second.NetPayablePaise {
		t.Fatalf("two replays disagree: %+v vs %+v", first, second)
	}
	// 5760.00 earned - 4.45 shortfall - 2000.00 advanced - 1000.00 paid
	if first.EarnedPaise != 576_000 {
		t.Fatalf("earned %s, want 5760.00", FormatPaise(first.EarnedPaise))
	}
	if first.DeductedPaise != 445 {
		t.Fatalf("deducted %s, want 4.45", FormatPaise(first.DeductedPaise))
	}
	if first.NetPayablePaise != 576_000-445-200_000-100_000 {
		t.Fatalf("net payable %s, want %s", FormatPaise(first.NetPayablePaise),
			FormatPaise(576_000-445-200_000-100_000))
	}
	if len(first.Pending) != 0 {
		t.Fatalf("a fully settled account still reports %v", first.Pending)
	}
	if last := first.Lines[len(first.Lines)-1]; last.RunningPaise != first.NetPayablePaise {
		t.Fatalf("the running balance %s does not end at the net payable %s",
			FormatPaise(last.RunningPaise), FormatPaise(first.NetPayablePaise))
	}
}

// TestJobStillOutIsNotAShortfall — material in a karigar's hands is not
// missing material. Until the job is handed back nothing is short.
func TestJobStillOutIsNotAShortfall(t *testing.T) {
	r := testRegister(t)
	openJob(t, r, "JOB-7")
	issue := issueZari(t, r, "JOB-7")

	balance, err := r.MaterialBalance(issue.Seq)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	if balance.ShortfallKnown || balance.ShortfallMg != 0 {
		t.Fatalf("an open job shows a shortfall of %s g", FormatGrams(balance.ShortfallMg))
	}
	if !strings.Contains(strings.Join(balance.Pending, " "), "still out") {
		t.Fatalf("the pending reasons do not say the job is still out: %v", balance.Pending)
	}
}

// TestHandEditedAmountIsReportedNotTotalled — a work line whose stored amount
// disagrees with its own frozen basis and rate means the file was edited
// outside this tool. That is reported loudly; it is never quietly used.
func TestHandEditedAmountIsReportedNotTotalled(t *testing.T) {
	r := testRegister(t)
	openJob(t, r, "JOB-7")
	work := mustAppend(t, r, Entry{Kind: KindWork, KarigarCode: "KR-1", OnDate: "2026-05-04",
		JobID: "JOB-7", Quantity: Quantity{Stitches: 48_000}})

	for i := range r.Entries {
		if r.Entries[i].Seq == work.Seq {
			r.Entries[i].AmountPaise = 999_999
		}
	}
	if _, err := r.Account("KR-1"); err == nil {
		t.Fatal("an account was totalled from a hand-edited amount")
	} else if !strings.Contains(err.Error(), "edited outside this tool") {
		t.Fatalf("the error does not say what happened: %v", err)
	}
}
