LP2-74a verdict: PASS. The second reading has 0.84 of native commands in files not marked partial, over 0.80.

# LP2-74a: the command listing against npm, go-task and make

The first reading missed with 0.69 (1686 of 2459), mostly because of Make. Two changes were ruled on 2026-12-24. A file
under a `vendor` directory is listed, marked vendored and left out of the share. A literal Make variable is expanded in
target and `.PHONY` names. The 0.80 bar stayed. The pins gained `kubernetes-sigs/controller-runtime` at
`2d47743cb31c055d319b7d84e71babc85a0b52e6`.

The regression floor is 0.8371, the share measured here. `oracle.py grade` exits 1 on any wrong answer or a share under
the floor. `TestCommandsAgreeWithNativeListings` runs offline on the test tree, where every file reads, so its floor is
1.00.

Grade: `calibration/oracles/lang-library/lp2-74a/oracle.py grade`. `pins.json` holds the pins. It ran with npm
11.19.0, go-task 3.54.0, GNU Make 3.81, Python 3.15.2 and Go 1.27.4. Native runs have no network, cannot read the home
folder and write only in the work folder.

| Measure | npm | Task | Make |
|---|---|---|---|
| Native commands (bar 60, total 300) | 644 | 775 | 619 |
| In files not marked partial | 644 | 760 | 302 |
| Share of those | 1.00 | 0.98 | 0.49 |
| Through a Taskfile include (bar 30) | | 142 | |
| Outside the root folder (bar 50) | 571 | 578 | 360 |
| Names missing, extra, in files not partial | 0, 0 | 0, 0 | 0, 0 |
| Directories checked (bar 15), wrong | 125, 0 | 99, 0 | 66, 0 |
| Sampled commands that did not run | 0 | 0 | 19 |
| Native commands in vendored files, not counted above | 0 | 0 | 455 |

The total is 2038 native commands from 16 repositories, 1706 of them in files not marked partial. The vendored files are
30 Makefiles of one repository, `containerd/containerd`. The callable flag of Task commands matched the listing with and
without `internal` lines. A rerun gave the same bytes. Output SHA-256 over all repositories:
`5fa64239c9d1a72af805e701fb287a8e9c88208ee05d85625f150c4234d27aae`.

## Why Make is still partial

16 Make files outside `vendor` are partial. A file can have more than one cause.

| Cause | Files |
|---|---|
| A target built from a variable that is not literal | 9 |
| A `.PHONY` list built from such a variable or a wildcard | 7 |
| A `%` rule that matches any name | 6 |
| A line that can generate rules | 2 |
| A rule inside a condition | 2 |
| An include built from a variable | 1 |

A variable expands only when it is literal and assigned once, outside every condition, with `=`, `:=` or `::=`, before
the line that uses it. No variable expands in a file with an include that was not read, a line that can generate rules
or an `eval`.

## What changed during the grade

The first run of the second reading found one reader fault. A `.PHONY` word that expanded to a name with a leading `./`
kept it, and make drops it. It is fixed and a test holds it.

The first reading found six reader faults, all fixed then, and two grade faults.

## Limits of the comparison

- A native tool that refuses a file gives no names to compare: 25 Taskfiles and 2 `package.json` files. Many are
  broken on purpose.
- The directory check rewrites every command to print its directory. It runs without prerequisites of Task and npm
  hooks. For Make it keeps prerequisites, and 14 sampled targets did not run.
- A Make directory is the Makefile's folder. `make -f` from another folder runs elsewhere.
- Test fixture files are counted like any other file. Vendored files are checked for names and left out of the counts.
- Projects were picked by hand. They are not a random sample. The second reading added one.
- The corpus grade does not compare the Make kind. The offline test does, for phony and file.
- The file kinds read are `package.json`, Taskfiles and Makefiles. A justfile and other kinds are only named.
