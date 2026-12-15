package zari

import (
	"strings"
	"testing"
)

// TestSlipShowsTheKarigarEveryFigureBehindTheDeduction — the deduction has to
// be checkable by the person it comes out of, which means the slip carries the
// issued weight, both weighings, the allowance AND where it came from, the
// shortfall, the rate, and the arithmetic.
func TestSlipShowsTheKarigarEveryFigureBehindTheDeduction(t *testing.T) {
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

	slip, err := r.Slip("KR-1", "2026-05-20")
	if err != nil {
		t.Fatalf("slip: %v", err)
	}

	want := []string{
		"Noor Zari Works",
		"KR-1",
		"Rafiq Ansari",
		"per 1000 stitches", // the basis the job was priced on
		"48000 stitches / 1000 x 120.00 = 5760.00", // the working, not just the total
		"issued",
		"12.000 g", // what went out
		"returned as work",
		"9.200 g", // first weighing
		"returned as waste",
		"1.500 g", // second weighing
		"permissible wastage",
		"0.240 g",                      // the allowance applied
		"2.00% of the 12.000 g issued", // how it was expressed
		"basis: unit norm agreed with the karigar panel", // where it came from
		"fixed when the material was issued",             // and that it cannot move
		"SHORTFALL",
		"1.060 g",
		"check it yourself:",
		"issued = work + waste + permissible wastage + shortfall",
		"1.060 g short x 4.20 per gram = 4.45", // the rate, applied
		"work earned",
		"less zari shortfall recovered",
		"less cash advanced",
		"NET PAYABLE",
		"rounded half away from zero",
		"Karigar signature",
	}
	for _, text := range want {
		if !strings.Contains(slip, text) {
			t.Errorf("the slip does not show %q", text)
		}
	}
	if strings.Contains(slip, "NOT FINAL") {
		t.Error("a settled slip is marked not final")
	}
	if t.Failed() {
		t.Logf("the slip was:\n%s", slip)
	}

	// 5760.00 earned - 4.45 short - 2000.00 advanced = 3755.55
	if !strings.Contains(slip, "3755.55") {
		t.Errorf("the net payable is not on the slip:\n%s", slip)
	}
}

// TestSlipNamesTheBasisAndDoesNotMentionAnother — a job priced per motif must
// not read anywhere as though it were priced by stitch count.
func TestSlipNamesTheBasisAndDoesNotMentionAnother(t *testing.T) {
	r := testRegister(t)
	mustAppend(t, r, Entry{Kind: KindJob, KarigarCode: "KR-1", OnDate: "2026-05-01",
		JobID: "JOB-M", Design: "aari buti all over", Basis: BasisMotif, RatePaise: 2_500})
	mustAppend(t, r, Entry{Kind: KindWork, KarigarCode: "KR-1", OnDate: "2026-05-04",
		JobID: "JOB-M", Quantity: Quantity{Motifs: 40}})

	slip, err := r.Slip("KR-1", "2026-05-20")
	if err != nil {
		t.Fatalf("slip: %v", err)
	}
	if !strings.Contains(slip, "priced per motif at 25.00 per motif") {
		t.Errorf("the slip does not state the basis:\n%s", slip)
	}
	if strings.Contains(slip, "stitches") {
		t.Errorf("a per-motif slip mentions stitches:\n%s", slip)
	}
	if !strings.Contains(slip, "40 motifs x 25.00 = 1000.00") {
		t.Errorf("the slip does not show the working:\n%s", slip)
	}
}

func TestSlipRefusesAnUnknownKarigar(t *testing.T) {
	r := testRegister(t)
	if _, err := r.Slip("NOBODY", "2026-05-20"); err == nil {
		t.Fatal("a slip was produced for somebody not on the roll")
	}
}

func TestSlipFitsItsWidth(t *testing.T) {
	r := testRegister(t)
	openJob(t, r, "JOB-7")
	issue := issueZari(t, r, "JOB-7")
	mustAppend(t, r, Entry{Kind: KindWeighing, KarigarCode: "KR-1", OnDate: "2026-05-06",
		IssueSeq: issue.Seq, Weighing: WeighWork, WeightMg: 9_200})
	slip, err := r.Slip("KR-1", "2026-05-20")
	if err != nil {
		t.Fatalf("slip: %v", err)
	}
	for i, line := range strings.Split(slip, "\n") {
		if len([]rune(line)) > slipWidth+1 {
			t.Errorf("line %d is %d characters wide: %q", i+1, len([]rune(line)), line)
		}
	}
}
