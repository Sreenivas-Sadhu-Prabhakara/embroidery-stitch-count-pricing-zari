# Embroidery Stitch-Count Pricing & Zari Karigar Ledger

A free, single-binary tool for embroidery units. Price each job **per 1000 stitches, per motif or
per head-hour** — one basis, frozen when the job is opened — issue **zari to karigars by weight**,
weigh both returns back, and pay dues net of advances and any material shortfall, on a slip the
karigar can check themselves.

It runs on your own machine, serves a small web interface from the binary itself, and stores
everything in one local JSON file. It makes no outbound network call of any kind.

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**, free open-source
tools for micro and small businesses in India and the Philippines. Explainer:
<https://sreenivas-sadhu-prabhakara.github.io/embroidery-stitch-count-pricing-zari/>

## The one thing to know

**A return weighing that nobody recorded makes the shortfall unknown — not total.**

When zari comes back there are two weighings: the thread that went into the piece, and the waste
handed back. If one never happens, the arithmetic has a hole in it. The dangerous thing a tool can
do at that moment is treat the un-weighed return as nothing and call the whole issued weight short —
on gold zari that is more than a month's wages, taken off a person because of a blank line.

So *not weighed* and *weighed at nought* are two different facts here:

| | what it means | what the tool does |
| --- | --- | --- |
| **weighed at nought** | somebody put it on the scales and read zero | the balance closes; the shortfall is known and recoverable |
| **not weighed** | nobody weighed it | the shortfall is **unknown**; the deduction is **refused**; the slip says so where the figure would be; dues are untouched |

## What it does

- **Three pricing bases, kept apart.** Per 1000 stitches (`rate x stitches / 1000`), per motif
  (`rate x motifs`), per head-hour (`rate x head-minutes / 60`). The basis and rate are frozen on
  the job when it is opened; work booked against it must name the same basis and carry the quantity
  that basis counts. A per-motif job handed a stitch count is **refused, not converted** — there is
  no honest conversion between a motif and a thousand stitches. Every quote and slip states the
  basis and shows the arithmetic.
- **Zari issued and weighed back.** Material goes out against a job; it comes back in two weighings,
  over as many lines as it takes. The identity the tool proves, exactly, in whole milligrams:
  `issued = returned as work + returned as waste + permissible wastage + shortfall`. A weighing that
  would make the returns heavier than the issue is refused as a scale error.
- **The allowance is frozen at issue.** The permissible wastage is snapshotted onto the issue line
  with your own note of where the figure comes from, and read from there ever after. Changing your
  default tomorrow cannot reach back and widen or narrow what a karigar is held to on work already
  done.
- **Dues, advances and payments, append-only.** One account per karigar. There is no edit path and
  no delete path: a mistake is corrected by a **reversal** — a new line naming the one it cancels,
  carrying your reason — and both stay on the record. Nothing may be written behind a deduction that
  still stands.
- **Every total is derived by replay.** No running total is stored anywhere. A work line is
  re-priced from its job's frozen basis and rate on every read, and a line whose stored amount
  disagrees is reported loudly rather than totalled — a hand-edited file is caught, not trusted.
- **A slip the karigar can check.** Issued weight, every weighing with its line number, the
  allowance and its stated basis, the shortfall, the rate applied, the dues, and the arithmetic
  written out. 62 columns, prints on half a sheet.
- **Worst first.** The board puts issues nobody can settle at the top. An empty list never reads as
  "all clear" while a weighing is outstanding.

### The worked example

Rafiq Ansari, code `KR-1`, zardozi. Job `JOB-7`, quoted **per 1000 stitches at ₹120.00**. 12 g of
gold zari out on 1 May with a 2% permissible wastage. 48,000 stitches. The piece comes back on the
6th: 9.2 g of zari on it, 1.5 g of katran.

```
work      48000 stitches / 1000 x 120.00            = 5760.00
zari      issued                        12.000 g
          returned as work               9.200 g   line 6
          returned as waste              1.500 g   line 7
          permissible wastage            0.240 g   2.00% of the issue
          SHORTFALL                      1.060 g
          check: 12.000 = 9.200 + 1.500 + 0.240 + 1.060 g
          1.060 g short x 4.20 per gram             =    4.45
dues      work earned                               = 5760.00
          less zari shortfall recovered             =   -4.45
          less cash advanced                        =-2000.00
          NET PAYABLE                               = 3755.55
```

Take away one line — nobody weighs the katran — and the slip reads `NOT WEIGHED`,
`SHORTFALL NOT COMPUTED`, *"A missing weighing is NOT a nil return"*, and the net payable stays at
**5760.00**. The register will not accept a deduction against that issue until somebody weighs it.

## Who it's for

Machine embroidery units (Schiffli, multi-head) and hand units (aari, zardozi) in India, and the
job-workers who take their work — Bareilly, Surat, Lucknow, Delhi, Mumbai. Anywhere a unit prices by
stitch count, motif or head-hour and issues zari, dabka or stones by weight, and the alternative is
a notebook only one person can read.

## The rules it implements

Every figure in this tool is **yours**. It ships none and asserts none.

| Rule | Source | How the tool uses it |
| --- | --- | --- |
| `amount = rate x stitches / 1000` | this tool's own arithmetic for a stitch-count quote | priced on the job's frozen rate; shown as working on the slip |
| `amount = rate x motifs` | this tool's own arithmetic for a per-motif quote | as above; a motif job is never re-costed per 1000 stitches |
| `amount = rate x head-minutes / 60` | this tool's own arithmetic for a head-hour quote | as above; 6 heads for 90 minutes is 540 head-minutes |
| `issued = work + waste + permissible wastage + shortfall` | this tool's own material accounting identity | closes exactly in whole milligrams; printed on the slip for checking |
| Permissible wastage on zari | **a trade norm, not law — nothing is shipped** | operator-set per job, snapshotted onto the issue with your stated source and date; an issue is refused until the source is given |
| Value of a gram of zari | **the day's market — nothing is shipped** | operator-set; snapshotted onto the deduction line and printed on the slip |
| Rounding: half away from zero, to the paisa | this tool's own rule | applied to every money figure; stated on the slip and tested |
| Money in whole paise, weights in whole milligrams | this tool's own rule | no floating-point arithmetic anywhere, in Go or the browser |
| Append-only register; corrections by reversal | this tool's own rule | no edit or delete path; totals derived by replay |

No tax rate, minimum wage or statutory deduction limit is encoded anywhere in this tool, and none
is implied. **Whether your karigars are employees or job-workers**, and how much may lawfully be
deducted from a worker's pay, turns on facts about your unit that a register cannot see and has real
consequences under wage law. Take the figures here to whoever advises you. *Check current rules.*

## Install and run

Nothing outside the Go standard library. With Go 1.25 or later:

```sh
# build it once, then run the binary anywhere
go build -o embroidery-stitch-count-pricing-zari .
./embroidery-stitch-count-pricing-zari

# or run it straight from the source directory
go run .

# choose a different port or data file
./embroidery-stitch-count-pricing-zari -addr 127.0.0.1:8613 -data ~/zari.json

# the checks
gofmt -l .
go vet ./...
go test ./...
```

Then open <http://127.0.0.1:8080/>. It binds to the loopback address, so it is not reachable from
your network unless you deliberately change `-addr`.

Start under **People & settings**: your unit's name, then the karigar roll. Open a job, issue
material against it, and weigh both returns.

## Where your data lives, and who can read it

One JSON file at the path given by `-data`, printed at startup and shown in the interface. It holds
your unit's name, the **karigar roll — names, phone numbers, the technique each works — and what
each person is owed**. That is personal data about low-paid workers.

- The file is written **atomically** (temporary file, then renamed) with **owner-only permissions,
  mode 600**.
- **Who can read it:** the operating-system user account that runs the tool, anyone with
  administrator or root access on that machine, and anyone who can read a backup copy of the file.
  Nobody else — there is no account, no server, no cloud and no sharing in this tool.
- A downloaded slip is named by the karigar's **code**, never their name.
- The tool makes **no outbound network call of any kind**: no telemetry, no analytics, no update
  check, no third-party script or font.

Back it up by copying that one file, and keep the copy somewhere only the people who run the unit's
payments can reach.

## Scope and accuracy — what it does NOT do

- **It does not decide how much may lawfully be deducted from anybody's wages.** It computes what
  is short and what that is worth at the rate you entered. Whether you may recover it, and how much
  of it, is a question of law for your unit.
- **It ships no permissible-wastage figures.** Not one. The norm varies by technique, material, unit
  and agreement, and no published figure exists that could honestly be shipped. A wrong figure here
  comes out of a person's wages, so the tool refuses an issue until you have written down where your
  figure came from.
- **It does not value your stock** or track material that is not issued against a job.
- **It does not send anything anywhere** — no SMS, WhatsApp, email, sync or backup.
- **It cannot know what you did not record.** Material not entered cannot appear; a weight typed
  wrongly stays wrong until a correcting line is written.
- **It is not an attendance, GST or payroll system**, and it does not make anyone compliant with
  anything.

## Companion tools

Neighbouring parts of a textile unit's week, same disciplines, no overlap:

- [Handloom Piece-Rate Wage Register](https://sreenivas-sadhu-prabhakara.github.io/handloom-piece-rate-wage-register/)
  — yarn issued to weavers, pieces received, piece-rate dues net of advances, printed slip.
- [Artisan Payment & Wage Ledger](https://sreenivas-sadhu-prabhakara.github.io/artisan-payment-wage-ledger/)
  — one append-only account per artisan, reconciled against the UPI, GCash or bank payout file.
- [Dye House Recipe & Batch-Lot Manager](https://sreenivas-sadhu-prabhakara.github.io/dye-house-recipe-batch-lot-manager/)
  — recipes, batch cards, actual against target, shade matching.

## Licence

MIT. See [LICENSE](LICENSE).
