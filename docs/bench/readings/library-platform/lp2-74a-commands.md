LP2-74a verdict: FAIL. The bar was missed: 0.69 of native commands lie in files not marked partial, under 0.80.

# LP2-74a: the command listing against npm, go-task and make

Make causes the miss. Every other bar is met. The verb ships as experimental.

The regression floor is 0.6856, the share measured here (1686 of 2459). It is not the bar. `oracle.py grade` exits 1 on
any wrong answer or a share under the floor. `TestCommandsAgreeWithNativeListings` runs offline on the test tree, where
every file reads, so its floor is 1.00.

Grade: `calibration/oracles/lang-library/lp2-74a/oracle.py grade`. `pins.json` holds the pins. It ran with npm
11.19.0, go-task 3.54.0, GNU Make 3.81, Python 3.15.2 and Go 1.27.4. Native runs have no network, cannot read the home
folder and write only in the work folder.

| Measure | npm | Task | Make |
|---|---|---|---|
| Native commands (bar 60, total 300) | 644 | 775 | 1040 |
| In files not marked partial | 644 | 759 | 283 |
| Share of those | 1.00 | 0.98 | 0.27 |
| Through a Taskfile include (bar 30) | | 142 | |
| Outside the root folder (bar 50) | 571 | 578 | 802 |
| Names missing, extra, in files not partial | 0, 0 | 0, 0 | 0, 0 |
| Directories checked (bar 15), wrong | 125, 0 | 99, 0 | 79, 0 |
| Sampled commands that did not run | 0 | 0 | 14 |

The total is 2459 native commands from 15 repositories, 1686 of them in files not marked partial. The callable flag of
Task commands matched the listing with and without `internal` lines. A rerun gave the same bytes. Output SHA-256 over
all repositories: `7fdb1b78744d81c3f61efa699e35485a7d40b79b738cb4b58ae7e2271d44bc73`.

## Why Make misses

48 Make files are partial. A file can have more than one cause.

| Cause | Files |
|---|---|
| A target built from a variable | 39 |
| A `.PHONY` list built from a variable or wildcard | 23 |
| A `%` rule that matches any name | 8 |
| A rule inside a condition | 3 |
| A line that can generate rules | 2 |
| An include built from a variable | 2 |

The reader evaluates no variable, and the row reads such a name as unknown. Reaching the bar on projects like these
would need variable expansion. The pins were not changed after the first measurement.

## What changed during the grade

The first runs found four reader faults. `excludes` did not reach nested or `ns:*` names. A variable or wildcard in
`.PHONY` did not mark the file partial. A `%` rule did not either. They are fixed, and the test tree holds them. A review then found two more: a `.PHONY` inside a condition and a
two-dot file name read as a suffix rule. Both are fixed, and the output over the pins did not change. They
also found two grade faults. It took a task label as the name, and it read the databases of recursive make runs.

## Limits of the comparison

- A native tool that refuses a file gives no names to compare: 25 Taskfiles and 2 `package.json` files. Many are
  broken on purpose.
- The directory check rewrites every command to print its directory. It runs without prerequisites of Task and npm
  hooks. For Make it keeps prerequisites, and 14 sampled targets did not run.
- A Make directory is the Makefile's folder. `make -f` from another folder runs elsewhere.
- Vendored and test fixture files are counted like any other file.
- Projects were picked by hand. They are not a random sample.
- The corpus grade does not compare the Make kind. The offline test does, for phony and file.
- The file kinds read are `package.json`, Taskfiles and Makefiles. A justfile and other kinds are only named.
