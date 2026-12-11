# LX-3c sizing: three ways to skip the syntax-error query on a clean file

This reading sizes, as a count, three prototype ways to skip the syntax-error query when a TypeScript, TSX or
JavaScript file is known to be clean (F169, F170). It is a reading, not a build. The prototypes stay on a scratch
branch on `95d18ee71` and are not part of this delivery (F169-R6). Whether to build one is the architect's
build note.

| Candidate | Prototype commit | What it is |
|---|---|---|
| K1 | `c9a98754` | an optional export from the TypeScript (with TSX) and JavaScript grammar blobs that reports whether the root holds an error |
| K2 | `36b959f4` | the host reads the same fact from guest memory at the pinned runtime's layout, with no blob rebuild |
| K3 | `09eccef3` | the error query joined to the tag query, so one run serves both |

## Instruments

- **`calibration/oracles/lang-library/lx3c-sizing/`** is the verdict and output reading. It has three parts:
  - `sizing.py`;
  - the driver `main.go.txt`, copied into the tree under test as `main.go`;
  - the probe text.
- **`calibration/oracles/lang-library/lx53b-cost/`** is the cost timer, the N-B9 method (`cost.py` and its driver).

The verdict's truth comes from a scratch probe hook, `9d8e99de2` on `95d18ee71`, present on every tree read. It
supplies `tsErrorCount`, the K1 export flag, the K2 memory flag and each syntax step's gate. `cmp-probe-*.json` is
its control: the hook tree against `95d18ee71` reads 0 result, syntax and incomplete differences, public and raw,
on both populations. Every tree reads the same number of syntax steps: 9,381 on the pools and 11,824 on LX-3.

The receipts in `lx-3c/` were written by the instrument at this delivery's tree (`sizing.py compare` and
`cost.py ratios`). `lx-3c/SHA256SUMS` lists every file.

## Populations

- **The pools.** The T83 manifest, 9,382 reads, with one named skip (F167-R2: kysely
  `site/src/components/snippets.generated.ts`, generated). The skip reaches no syntax step, so the pools have
  9,381 syntax steps.
- **The LX-3 frozen corpus.** 24,333 cases with a file to read; the other 506 have no edit site and no file.
  - The output reading covers all 24,333.
  - The verdict reads the 11,824 syntax steps the tree-sitter door takes.
  - 35 tree-sitter reads (33 csharp, 2 cpp) reach no syntax step, so they are outside the verdict. The instrument
    README states this.

## Lines (F169-R5 and F170-R2 to R3, fixed before the readings)

Each cell is a count, and every line requires zero. A dash means the line does not apply to that candidate.

| Line | K1 pools | K1 LX-3 | K2 pools | K2 LX-3 | K3 pools | K3 LX-3 |
|---|---|---|---|---|---|---|
| (a) final answer disagrees with `tsErrorCount == 0` | 0 | 0 | 0 | 0 | 0 | 0 |
| (b1) gate clean while the query has a capture | 0 | 0 | 0 | 0 | — | — |
| Gate and flag disagree (`gate_flag_splits`) | 0 | 0 | 0 | 0 | — | — |
| K1 flag differs from K2 flag (F170-R3) | 0 of 9,381 | 0 of 4,624 | — | — | — | — |
| Output differences in result, syntax or incomplete state (public and raw) | 0 | 0 | 0 | 0 | 0 | 0 |
| Failed syntax runs | 0 | 0 | 0 | 0 | no measurement | no measurement |

- **(b1) for the two gates.** (b1) is read on the gate's own decision (`b1_basis: gate`).
- **The F170-R3 cross-check.** It is real only on the K1 tree, where both flags exist: 9,381 pool steps, and
  4,624 LX-3 steps whose dialect carries the K1 export.
- **K3's failed syntax runs.** K3 joins the error query to the tag query, so a joined-run failure is a tag-query
  fault and shows in the output differences, which read 0. The instrument records "failed syntax runs" for K3 as
  no measurement.

**(b2): flag set while the query finds nothing.** (b2) has no line. K1 reads 0 on both populations, and K2 reads 0
on the pools and 20 on LX-3, all csharp. K1 gates only TypeScript, TSX and JavaScript, so it reads no csharp.

## Cost (F169-R4, the N-B9 method)

Each candidate ran against `c17fbd141` in three orders over 24 pools. A pool's ratio is its highest over the three
orders, and the line is 1.10.

| Candidate | Pools over 1.10 | Highest pool ratio |
|---|---|---|
| K1 | 0 of 24 | 1.0866, LX-6/gcanti/fp-ts, order A |
| K2 | 0 of 24 | 1.0702, LX-6/gcanti/fp-ts, order A |
| K3 | 0 of 24 | 1.0823, LX-54/T66/react-bootstrap (17 files), order A |

- **Run records.** Each candidate's six run records are in `lx-3c/cost-K*/`, with its `ratios.json`. Each record
  names its tree commit and the sha256 of its orders (`fa136da6`, the file `lx-3c/orders.json`), plan, driver
  (`7c482379`) and binary. So the ratios can be recomputed, and the preregistration checked, from what is
  published.
- **Same subject, two pools.** Pools that read the same subject (for example LX-54/T66/headlessui and
  LX-6/tailwindlabs/headlessui) time up to 1.1154 apart on one side of one order (K1, order B, base side). That
  is about the size of the line's margin. Each pool's ratio divides its own head time by its own base time, so
  this spread between partner pools does not enter a ratio. It does show the timing noise the line sits on.
- **Slots.** Every timing ran in an exclusive slot granted on a shared machine, with free disk checked before each
  run. The run logs are lane records and are not in this delivery.

## The LX-53t count (F170-R4, no line)

The count is of LX-3 cases where the K2 memory flag (read by the probe hook on every tree) is set and the syntax
error count is 0. There are 20, all csharp. By the LX-3a native verdict, 17 are accepted and 3 are rejected.

A tree with a hidden MISSING terminal has an error cost and no capture, so its count reads 0. This count decides
nothing here.

## What this reading does not cover

The pools hold TypeScript, TSX and JavaScript only, so the cost of LX-3a on the other tree-sitter dialects is not
measured. The one-slot timing F170-R6 names is deferred until the reset schedules it.
