package zari

import (
	"fmt"
	"strings"
)

// The slip is the point of the whole tool.
//
// A deduction a karigar cannot check is a deduction a karigar cannot dispute.
// So the slip does not print a net figure and leave it there: it prints the
// weight issued, every return weighing with the line number it was recorded
// on, the permissible wastage AND where that allowance came from, the
// shortfall, the rate applied to it, and the arithmetic laid out so the person
// being docked can add it up themselves on paper.
//
// Where a weighing is missing it says so in those words, in the place where
// the figure would have been, and says plainly that nothing has been deducted.

const slipWidth = 62

// Slip renders a karigar's work and zari slip as plain text, 62 columns, which
// prints on a half sheet and reads on a phone.
func (r *Register) Slip(code, asOf string) (string, error) {
	account, err := r.Account(code)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	rule := func(char string) { b.WriteString(strings.Repeat(char, slipWidth) + "\n") }
	say := func(format string, args ...any) {
		text := fmt.Sprintf(format, args...)
		if text == "" {
			b.WriteString("\n")
			return
		}
		b.WriteString(" " + text + "\n")
	}
	section := func(title string) {
		b.WriteString("\n")
		heading := "--- " + title + " "
		if len(heading) < slipWidth {
			heading += strings.Repeat("-", slipWidth-len(heading))
		}
		b.WriteString(heading + "\n")
	}

	unit := r.Unit.Name
	if strings.TrimSpace(unit) == "" {
		unit = "(this unit has not set its name)"
	}

	rule("=")
	say("%s", unit)
	if r.Unit.Place != "" {
		say("%s", r.Unit.Place)
	}
	say("EMBROIDERY WORK AND ZARI SLIP")
	say("as at %s", asOf)
	rule("=")
	say("Karigar   %s   %s", account.KarigarCode, account.KarigarName)
	say("Weights are in grams; the register keeps whole milligrams.")
	say("Money is in rupees; the register keeps whole paise.")

	// ---- the work, and the basis it was priced on ----
	section("WORK PRICED")
	jobs := []string{}
	byJob := map[string][]Line{}
	for _, line := range account.Lines {
		if line.Kind != KindWork || line.Reversed {
			continue
		}
		if _, seen := byJob[line.JobID]; !seen {
			jobs = append(jobs, line.JobID)
		}
		byJob[line.JobID] = append(byJob[line.JobID], line)
	}
	if len(jobs) == 0 {
		say("No work has been accepted on this account yet.")
	}
	for _, jobID := range jobs {
		job, found := r.Job(jobID)
		if !found {
			say("Job %s  (the line that opened this job has been reversed)", jobID)
			continue
		}
		say("Job %s   %s", jobID, job.Design)
		say("  priced %s at %s %s", job.Basis.Label(), FormatPaise(job.RatePaise), job.Basis.RateUnit())
		for _, line := range byJob[jobID] {
			say("  line %d  %s", line.Seq, line.OnDate)
			b.WriteString(amountRow("    "+trimWorking(line.What), FormatPaise(line.AmountPaise)))
		}
	}
	if len(jobs) > 0 {
		say("")
		say("Each job is priced on ONE basis, fixed when the job was")
		say("opened, and the basis is named above. No job on this slip")
		say("has been re-costed on a different basis.")
	}

	// ---- the zari, weighing by weighing ----
	section("ZARI ISSUED AND WEIGHED BACK")
	if len(account.Material) == 0 {
		say("No material has been issued on this account.")
	}
	for _, balance := range account.Material {
		writeMaterialBlock(&b, balance, say)
	}

	// ---- what is due ----
	section("WHAT IS DUE")
	b.WriteString(amountRow("  work earned", FormatPaise(account.EarnedPaise)))
	b.WriteString(amountRow("  less zari shortfall recovered", less(account.DeductedPaise)))
	b.WriteString(amountRow("  less cash advanced", less(account.AdvancedPaise)))
	b.WriteString(amountRow("  less already paid", less(account.PaidPaise)))
	b.WriteString(amountRow("  NET PAYABLE", FormatPaise(account.NetPayablePaise)))
	say("")
	say("Rounding: every amount is rounded half away from zero, to")
	say("the paisa. A half paisa goes up, never to the even number.")

	// ---- anything not final, said loudly ----
	if len(account.Pending) > 0 {
		section("THIS SLIP IS NOT FINAL")
		for _, pending := range account.Pending {
			for _, wrapped := range wrap(pending, slipWidth-6) {
				say("!!! %s", wrapped)
			}
		}
		say("!!!")
		say("!!! The net payable above has NOT been reduced for any of")
		say("!!! these. Settle them before treating this slip as final.")
	}

	section("SIGNATURES")
	say("Karigar signature ..................................")
	say("For the unit     ..................................")
	say("")
	for _, wrapped := range wrap("Every line above carries its number in this unit's register. "+
		"Nothing in that register can be edited or deleted: a correction is a new line that names "+
		"the one it replaces, and both are printed. If a figure here is wrong, ask for the correction "+
		"to be written in.", slipWidth-2) {
		say("%s", wrapped)
	}
	rule("=")
	return b.String(), nil
}

// writeMaterialBlock prints one issue: what went out, every weighing that came
// back, the allowance with its basis, and either the shortfall arithmetic or
// the reason there is not one.
func writeMaterialBlock(b *strings.Builder, balance MaterialBalance, say func(string, ...any)) {
	say("Issue %d   %s   job %s   issued %s",
		balance.IssueSeq, balance.Material, balance.JobID, balance.IssuedOn)
	b.WriteString(amountRow("  issued", FormatGrams(balance.IssuedMg)+" g"))

	writeWeighings := func(kind WeighKind, label string, weighed bool, total Milligrams, count int) {
		if !weighed {
			b.WriteString(amountRow("  "+label, "NOT WEIGHED"))
			return
		}
		b.WriteString(amountRow(fmt.Sprintf("  %s (%s)", label, plural(count, "weighing")), FormatGrams(total)+" g"))
		for _, weighing := range balance.Weighings {
			if weighing.Weighing != kind {
				continue
			}
			b.WriteString(amountRow(fmt.Sprintf("    line %d  %s", weighing.Seq, weighing.OnDate),
				FormatGrams(weighing.WeightMg)+" g"))
		}
	}
	writeWeighings(WeighWork, "returned as work", balance.WorkWeighed, balance.WorkMg, balance.WorkWeighings)
	writeWeighings(WeighWaste, "returned as waste", balance.WasteWeighed, balance.WasteMg, balance.WasteWeighings)

	if !balance.ShortfallKnown {
		b.WriteString(amountRow("  permissible wastage", "not applied yet"))
		b.WriteString(amountRow("  SHORTFALL", "NOT COMPUTED"))
		say("  ***")
		for _, pending := range balance.Pending {
			for _, wrapped := range wrap(pending, slipWidth-8) {
				say("  *** %s", wrapped)
			}
		}
		for _, wrapped := range wrap(fmt.Sprintf(
			"A missing weighing is NOT a nil return. The shortfall on this issue is unknown, "+
				"not %s g, and nothing has been deducted for it.", FormatGrams(balance.IssuedMg)), slipWidth-8) {
			say("  *** %s", wrapped)
		}
		say("")
		return
	}

	b.WriteString(amountRow("  permissible wastage", FormatGrams(balance.AllowanceAppliedMg)+" g"))
	say("    %s", balance.AllowanceText)
	for _, wrapped := range wrap("basis: "+balance.AllowanceBasis, slipWidth-6) {
		say("    %s", wrapped)
	}
	say("    fixed when the material was issued; a later change to")
	say("    the unit's default does not touch this figure.")
	b.WriteString(amountRow("  SHORTFALL", FormatGrams(balance.ShortfallMg)+" g"))

	holds, working := balance.Identity()
	say("  check it yourself:")
	say("    %s", working)
	say("    issued = work + waste + permissible wastage + shortfall")
	if !holds {
		say("    *** these do not add up; tell the unit, do not accept")
		say("    *** this slip")
	}
	if balance.DeductionSeq != 0 {
		amount, deductionWorking, err := balance.Deduction(balance.ShortfallRatePerGram)
		if err == nil {
			say("  recovered on line %d:", balance.DeductionSeq)
			for _, wrapped := range wrap(deductionWorking, slipWidth-6) {
				say("    %s", wrapped)
			}
			if amount != balance.DeductedPaise {
				say("    *** line %d records %s, which is not what that",
					balance.DeductionSeq, FormatPaise(balance.DeductedPaise))
				say("    *** arithmetic gives; tell the unit")
			}
		}
	} else if balance.ShortfallMg > 0 {
		say("  no deduction has been posted for this shortfall yet.")
	}
	say("")
}

// less writes a figure that is taken off the dues, with a minus sign only when
// there is actually something to take off.
func less(amount Paise) string {
	if amount == 0 {
		return FormatPaise(0)
	}
	return "-" + FormatPaise(amount)
}

// plural writes "1 weighing" or "2 weighings".
func plural(count int, noun string) string {
	if count == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", count, noun)
}

// amountRow lays a label out on the left and a figure on the right.
func amountRow(label, value string) string {
	gap := slipWidth - 1 - len([]rune(label)) - len([]rune(value))
	if gap < 1 {
		gap = 1
	}
	return " " + label + strings.Repeat(" ", gap) + value + "\n"
}

// trimWorking drops the leading prose from a statement line, leaving the
// arithmetic, which is what the slip wants beside a figure.
func trimWorking(what string) string {
	if _, working, found := strings.Cut(what, " — "); found {
		return working
	}
	return what
}

// wrap breaks a sentence into lines of at most width characters, on spaces.
func wrap(text string, width int) []string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}
	lines := []string{}
	current := words[0]
	for _, word := range words[1:] {
		if len(current)+1+len(word) > width {
			lines = append(lines, current)
			current = word
			continue
		}
		current += " " + word
	}
	return append(lines, current)
}
