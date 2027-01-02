# LH-4. Integration challenge

## Measure a restart

The clean reader at `f915d8db7` put 1,312 native candidates in a single
ordered queue. The first assignments covered ten and twenty distinct
items. The split checker reviewed the reports, including the unresolved
state. It rejected one missing report, a duplicate, a foreign job, an
exhausted attempt budget and mixed evidence in each batch. We checked
the mixed denial's reason because an earlier malformed control had
failed on an unrelated field.

| Measure | First | Next |
|---|---:|---:|
| Recorded native attempts | 10 | 20 |
| Needs work | 9 | 20 |
| Held for diagnosis | 1 | 0 |
| Retry | 0 | 0 |
| Native seconds | 2.119 | 2.098 |
| Deliberately invalid batches refused | 5 | 5 |

After reopening the queue and both tool copies, reconciliation produced
the original report bytes, left the event history unchanged and consumed
no attempts. There were 1,282 queued items. The single hold was the
[TypeScript span reading](lh-4-grader.md). Grading an open item supplies
a baseline. No capability was promoted from either report.

The second batch took about 37 seconds end to end. The native commands
accounted for 5.7% of that interval. A second worker cannot remove the
cost of setup, isolation, and checking receipts. Production calibration
stays serial. Recheck capacity before each launch and require repeated
matched trials without quality loss before widening. A busy gate, growing
swap or an expired sample withholds capacity.

## Challenge the candidate

The controller passed 138 local tests. The two-worker fixture ran real
local child processes in different temporary directories. It tested
overlap, cancellation between registration and dispatch, and loss of
capacity between claims. The owner records worker identity before
authorizing a command. Cancellation or timeout with an uncertain exit
reserves the slot until the owner reconciles it. Each native assignment
allows at most two attempts.

A review of one item used to apply to another with identical evidence,
revision and attempt number. The reviewer now supplies the assignment
ticket. Tests also reject a decision from a recreated journal, an invalid
owner label, a Boolean attempt, the same owner and superseded evidence.
Model independence needs its own [routing checks](lh-3.md).

The cohort check compared the CLI with all 54 release rows in the source
catalog at both `d435237ef` and `f915d8db7`. Independent saved trials
matched the checked Go and Python fixtures, 53 TypeScript outcomes and
58 Terraform trial records including unavailable cases. The fresh
reader and consumer stream had 39 terminal test and subtest passes.
It rejected cached output, a missing top-level test, skips, empty runs
and incomplete streams in controls. A shared omission in both reports
fails comparison with the source catalog.

The local comparison approved 23 distinct cohort changes. A second pass
recovered the same decisions. Publication is a separate transaction. It
requires the full local receipt at the reviewed revision, a successful
strict plan verdict, the push exit and an independent branch lookup.
A test substitutes another remote revision and verifies refusal.
No result in this reading attests a live provider or release.

## Repeat

Follow the [controller instructions](../../../../calibration/oracles/lang-library/harness/README.md)
for the suite, baseline and replay. Keep each assignment at its original
revision and use its original tool pair. Compare the report digest,
attempt count and recorded duration before and after reconciliation.
Rerun the negative controls on any change to acceptance or recovery.

LH-4 integration measured
