CEILING: LX-57 tsconfig admission for importHelpers and types decides 0 more of 1,829 undecided TypeScript sites on the four pins (0.0 percent against the 20 percent floor), because the rule 3 byte guard fires in all four pinned roots. Nothing is built in this lane.

# LX-57 tsconfig admission: count before build

The issue's ruling sets the gate on the gain, not on count (a). On the four TypeScript pins the
lane prints (1) written import and embed sites, (2) sites decided today, and (3) sites that rules 1
to 6 of the design note would decide. The bundle is built only if (3) minus (2) is at least
20 percent of (1) minus (2). The count reads existing reader output at main `7bcab194` with no
reader change.

## Count

| Pin | Files | (1) sites | (2) decided today | (3) decided under rules 1 to 6 | Gain | Option config | Rule 3 guard |
|---|---:|---:|---:|---:|---:|---|---|
| fp-ts `669cd3ed` | 204 | 1,829 | 1,805 | 1,805 | 0 | `tsconfig.json` `types: ["vitest/globals"]` | fires (47 files) |
| rxjs `72bc9219` | 586 | 2,364 | 1,420 | 1,420 | 0 | none | fires (35 files) |
| react-bootstrap `8b1cb721` | 233 | 1,437 | 761 | 761 | 0 | none (both configs use `extends`) | fires (10 files) |
| headlessui `d13526d0` | 201 | 970 | 785 | 785 | 0 | `packages/@headlessui-react/tsconfig.json` `importHelpers: true` | fires (1 file) |
| Total | 1,224 | 6,600 | 4,771 | 4,771 | **0** | | 4 of 4 roots |

Gate: (3) minus (2) is 0. 20 percent of (1) minus (2) is 365.8 sites (1,829 times 0.2). **Under
the floor. CEILING.**

The file total matches the note (1,224). The site totals are new in this lane. Today's decided
sites for fp-ts (1,805) and headlessui (785) equal the note's written-binding figures. Every
decided site today is a tree file. No pin has an `npm:` or `node:` edge today. rxjs has 250
complete files today. The other three pins have none.

### Why the gain is zero

Rule 3 refuses absence for every name in every config when any tracked TypeScript-family file
contains the bytes `module`. Every pin has such a file, so rule 2 can never pass and neither
option config is admitted. A config accepted today loses its absence proof as well (R3). On these
pins that change touches no site, because no site is decided by an `npm:` edge today.

| Pin | Tracked TypeScript-family files with the bytes `module` | Of which match `declare\s+module` | Tracked symlinks or Git links |
|---|---:|---:|---:|
| fp-ts | 47 | 40 | 0 |
| rxjs | 35 | 0 | 0 |
| react-bootstrap | 10 | 0 | 0 |
| headlessui | 1 (outside the selection, in the Vue package) | 0 | 0 |

R3 ruling: the guard refuses the absence proof in **4 of 4** pinned TypeScript roots. In 3 of 4
pins, no tracked file declares an ambient module, so the refusal is over-refusal (R8).

### Without rule 3 (diagnostic, not the gate)

The guard is part of the exact core (D3 ruled as its first recommendation). To show the gate does
not depend on the guard alone, the count was repeated with rule 3 removed. Rule 2's probes pass
for both option configs: no tracked `node_modules` on any ancestor chain, no tracked manifest
named `vitest`, `@types/vitest` or `tslib`, and neither config has `paths` or `baseUrl`. The
options were then deleted from a copy of each config and the reader run again.

| Pin | Decided | Gain | Of which |
|---|---:|---:|---|
| fp-ts | 1,809 | 4 | 4 `npm:` edges (a further 20 `npm:` sites carry more than one unknown and are counted undecided) |
| headlessui | 970 | 185 | 185 `npm:` edges |
| Total | 4,960 | 189 | 10.3 percent of 1,829 (209, 11.4 percent, if the 20 fp-ts sites count) |

Even without the guard the share stays under the floor. Every gained site is a bare name decided
by absence. Rule 6 keeps such a name `unresolved-alias` in bundle 1, so under rule 6 read
literally the gain is 0 here too.

## Method

- Pins and selection: the four `typescript` subjects of `calibration/oracles/deps-tsjs/pins.json`.
  Each selection was rebuilt from `git ls-tree` with the pin's prefixes and suffixes and matched
  the frozen file count and selection SHA-256.
- Tree view: `git archive` of each pinned commit into a scratch directory outside the repository,
  so the reader sees only tracked files. The reader was `deps.New()` with default admission,
  through `ReadFiles` over `os.DirFS`.
- Sites: one site per distinct (file, line, raw operand) carried by an `import` or `embed` edge or
  by a line-bearing unknown with a raw operand. Line-level construct unknowns with no operand are
  not sites. A site is decided when it has one edge and no unknown. The exception is an `npm:`
  edge whose only unknown is `external-unpinned`, which is a definite absence.
- Rule 3 guard: every tracked entry of the pinned commit. Mode `120000` or `160000` refuses. Any
  `.ts`, `.tsx`, `.mts` or `.cts` blob containing the bytes `module` refuses.
- Scripts: a throwaway count test under `pkg/lang/deps` (SHA-256 `61cfa26d…`) and an export and
  proof script (SHA-256 `a2a807ac…`). Neither is committed.

## Bars

B1 to B4 are not measured. Nothing was built, so there is no admitted config, absence verdict,
guard or helper unknown to grade. The pinned TypeScript 6.0.3 harness for B2 was not built. No
holdout was run. One is owed if the row is ever built.

## Decisions applied

- D1: count first. Gate on the gain, per the issue's ruling. Under the floor, so nothing is built.
- D2 to D5: not reached. No `implied-helper-import` code, no byte guard, no reader change. The
  `extends` refusal (`pkg/lang/deps/tsjs_test.go:126-127`) is untouched.

## What the count says about the later bundles

- Only two configs on the four pins set either option, and both become admissible only when
  absence holds. The guard as specified decides nothing on these pins. A parsed ambient scan (L3,
  the proposed LX-R31) can at best recover the no-guard figure above. That is fp-ts's 24 sites
  plus headlessui's 185, 11.4 percent, still under the floor.
- The undecided pool is mostly rxjs (944) and react-bootstrap (676) `unresolved-alias` sites in
  configs that set neither option. This lane did not classify their causes. No bundle of this row
  reaches them.
