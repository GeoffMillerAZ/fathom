B1 INCONCLUSIVE (0 complete graded files of 1,064, minimum 100 with 50 holding an edge); B2 INCONCLUSIVE (0 complete files, 0 module edges, 0 wrong); module edges of every file 0 outside the crate file set in 0; pins INCONCLUSIVE (0 external edges, minimum 100, 0 wrong); B3 PASS (byte-identical over two runs and a second checkout path, all 1,064 files); file minimums met (1,064 files: just 270, zellij 794); 2026-12-03, holdout read once: casey/just 1.59.0 and zellij-org/zellij v0.46.1 are now spent as holdouts.

## What was read

The holdout reading the development reading (`lx-14-rust-deps.md`, round 4b) owes. One run, by a lane that did not
build the reader, on subjects the reader had never run on. No product code and no reader code changed in this lane.

Subjects (issue 404, named by the maintainer before any run), each at the peeled commit of its newest release tag,
pinned in the `holdout` entry of `calibration/oracles/deps-rust/pins.json` with the development pool's selection
rule (all regular `.rs` files at the pinned commit, no submodules, no untracked files, no symlinks):

| Subject | Tag | Commit | Files |
|---|---|---|---:|
| casey/just | 1.59.0 | `2638e9c0941edb1f409da7426fa7842887656973` | 270 |
| zellij-org/zellij | v0.46.1 | `af1cb35679f933382fd846325babe1a080508c5c` | 794 |

The pin commit was pushed at 2026-12-03T05:53:14Z; the first reader run started at 2026-12-03T05:53:33Z. Neither
subject was replaced: both cloned and both oracles ran on both.

## Aggregate

| Measure | just | zellij | Pooled |
|---|---:|---:|---:|
| Files | 270 | 794 | 1,064 |
| Complete files | 0 | 0 | 0 |
| Complete share | 0.0% | 0.0% | 0.0% |
| Complete with an edge | 0 | 0 | 0 |
| `unsupported-construct` (occurrences in files) | 270 in 270 | 793 in 793 | 1,063 in 1,063 |
| `parse-error` | 0 | 1 in 1 | 1 in 1 |
| Module edges (every file) | 0 | 0 | 0 |
| Module edges outside the source file's crate file set | 0 | 0 | 0 |
| External edges | 0 | 0 | 0 |
| Pinned external edges graded against cargo | 0 | 0 | 0 |
| Wrong pins | 0 | 0 | 0 |
| Runtime edges | 0 | 0 | 0 |

Every unknown but the one parse error is a single file-level record at the manifest (`Cargo.toml`, line 0,
decidable by a config file): the reader found the file's workspace outside its plain forms and read nothing further.
The record does not name its cause. Read from the committed reader's workspace rules and the pinned manifests, one
shape per subject is enough on its own to hold every file of that subject unknown:

- just: the workspace `members` list holds a glob, which the reader leaves unknown by rule (L6, member globs), so
  every file of the workspace reads unknown.
- zellij: the workspace root's `.cargo/config.toml` holds a top-level key outside the reader's list of keys that
  cannot patch or replace sources, so the workspace reads unknown under that rule. Its members list is literal (21
  entries) and the root package inherits a literal workspace edition.

No wrong edge and no wrong pin were observed because no edge was emitted. This reading gives no evidence on B1 or
B2 soundness either way, and none on pin correctness.

### Oracle side (not a bar)

| Oracle | just | zellij |
|---|---:|---:|
| O2 crate roots (`cargo metadata --no-deps` targets, no build scripts) | 5 | 112 |
| O2 files in some crate's module set (dep-info, plain and `--cfg test` plus every feature, unioned) | 266 | 728 |
| O2 non-root module files | 261 | 616 |
| O1 packages resolved (`cargo metadata --locked --offline --all-features`) | 155 | 677 |
| O1 dependency keys of workspace members | 43 | 286 |

Recall proxy (not a bar): a reader file edge reaches 0 of the 877 non-root module files dep-info lists.

## Bars

The bars and minimums are the development reading's, fixed before this run.

| Bar | Result | Sample |
|---|---|---|
| B1 zero oracle direct edges missing from complete files | INCONCLUSIVE. Also ungraded by construction, as in the development reading: dep-info gives each crate's module file set, not a file's own edges. | 0 complete files (minimum 100, 50 with edges) |
| B2 zero wrong file targets among complete files | INCONCLUSIVE: 0 wrong of 0 module edges | 0 complete files (minimum 100, 50 with edges) |
| Module edges of every file (counted, not a bar) | 0 outside the source file's crate file set, of 0. The oracle grades crate membership only: an edge to the wrong file inside the same crate would pass. | |
| Pins against cargo (O1) | INCONCLUSIVE: 0 wrong of 0 external edges, 0 unmatched keys | 0 of 100 |
| B3 byte-identical | PASS: one sha256 per subject over two runs from the first checkout and one from a second clone at another path | all 1,064 files |
| Files (whole reading) | met: 1,064 together, 270 and 794 per subject | minimum 300, 100 per subject |

## Instruments

- Reader: the committed `pkg/lang/deps` at this lane's pin commit (main plus the pin, no reader change), read by a
  scratch harness (not committed) that calls `ReadFiles` over each subject's file list with
  `TrustUnmeasured("rust")` and writes the `oracle.py grade` JSONL. Run outside the repository tree.
- O1 and O2: `calibration/oracles/deps-rust/oracle.py` as committed, rustc and cargo 1.98.1 installed by explicit
  version into a scratch `RUSTUP_HOME`, `RUSTUP_TOOLCHAIN=1.98.1` (overriding zellij's `rust-toolchain.toml`), an
  isolated `CARGO_HOME`, each step on its own scratch copy. Each `Cargo.lock` sha256 was the same before and after,
  and matches the pin. `oracle.py grade` graded both subjects.
- One run. No step was repeated after a result was seen, and no tool failed.
- The site list and the per-file output stay in the lane's scratch directory and are not committed.
