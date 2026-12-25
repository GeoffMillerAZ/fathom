LP2-66b verdict: FAIL

# LP2-66b the needed set, read by building from it

The one missed minimum is TypeScript: 0 targets with a needed source file, wanted 20.
Every graded copy built like the full tree. All of them are JavaScript.

## Method

- Code: `calibration/oracles/lang-library/lp2-66b`. Subjects: its `pins.json`, written before any product or compiler run. All are MIT, have over 500 script files and are not graded by LP2-66a.
- Sets: `compose.ComputeNeeded` on a clean clone, for every script file under the pinned prefixes.
- Compiler: TypeScript 6.0.3, digest as pinned in `deps-tsjs/pins.json`. Node v24.21.0, not the pinned v26.12.0.
- Packages: installed with scripts off. npm ran with `--legacy-peer-deps`.
- Full tree gate: `tsc --noEmit` on the pinned project has no diagnostic. A subject with no project compiles its script files with `allowJs`.
- Sample: per subject, in the order of the SHA-256 of the path, 40 complete targets with a needed source file and 10 without.
- Build: the target and its set are copied into an empty tree. `tsc` runs with `--listFilesOnly`, then for diagnostics, in both trees. Diagnostics compare by code, file and line.
- Control: one needed source file, picked by digest, is removed from the copy.

## Subjects

| Subject | Commit | Full tree | Targets | Complete | With a source file | Built |
|---|---|---|---|---|---|---|
| kysely | `ed80b2c83e179a1eed486a4a7483a5785eeff776` | compiles | 441 | 0 | 0 | 0 |
| date-fns | `a9739fb3e5384a810e90d7376446f6d84ecc5029` | compiles | 1660 | 0 | 0 | 0 |
| typeorm | `a68efbacdfceca3f2b76ffcbdf7de7c1ab8b09a5` | compiles | 3293 | 0 | 0 | 0 |
| vueuse | `84d6a53b046ba8867e5ae4d4f79d3ede5bb8c29a` | left out: 4 diagnostics, TS2307 | 639 | 22 | 2 | 0 |
| nest | `ae947f4d266fce1cc198a70fb145b73a69748d55` | left out: 24 diagnostics | 1114 | 0 | 0 | 0 |
| three.js | `0fe7e6bb91025073059da5e532e569a2e0f377a0` | compiles | 1255 | 1234 | 961 | 50 |
| ramda | `18b27a4e1a1fb22b1c243d73797e8e2cf5a7ddfa` | compiles | 370 | 370 | 328 | 50 |
| core-js | `0510109ef986fd32b7db9597a1c5e44d4ebfbc7d` | compiles | 3130 | 153 | 103 | 50 |
| prettier | `7daf52eaa21350924c6ad5a72c614cc887edd34e` | compiles | 594 | 0 | 0 | 0 |

## Result

| Bar | Wanted | Read |
|---|---|---|
| Complete targets with a source file | 60 from 2 subjects | 120 from 3 |
| TypeScript | 20 | 0 |
| JavaScript | 20 | 120 |
| Same tree files | all copies | 150 of 150 |
| Same diagnostics | all copies | 150 of 150 |
| Control detected | 0.95 | 120 of 120 |

Digests of the graded cases, first 16 hex digits: three.js `590323840d48fc0c`, ramda `01d292e223cff1d4`, core-js `0e56d7f27afeb0f2`. The counts and full digests are in `results.json`.

## Causes

- Five of the five TypeScript subjects give no graded target. Four have no complete TypeScript target. The fifth, vueuse, does not compile, and has only 2 with a source file.
- Unproven TypeScript targets that reach each stopper code. One target can reach several.

| Subject | TypeScript targets | unsupported-construct | parse-error | unresolved-alias | config-extends-unread | dynamic-import | external-unpinned |
|---|---|---|---|---|---|---|---|
| kysely | 440 | 436 | 178 | 133 | 0 | 2 | 0 |
| date-fns | 1659 | 1659 | 1543 | 323 | 1659 | 0 | 0 |
| typeorm | 3293 | 3293 | 3033 | 3059 | 3293 | 3046 | 0 |
| vueuse | 637 | 18 | 0 | 29 | 0 | 0 | 609 |
| nest | 1114 | 1114 | 378 | 826 | 0 | 156 | 0 |

- In the two sets that were opened, `unsupported-construct` names whole files (line 0). Two parse errors that were opened sit on `out T` variance and on `export type * from`. The other stops were not read.
- The same counts came out on the trees with packages installed. So the clean clone does not explain them.

## Limits

- The reading says nothing about TypeScript sets.
- The control is weak. A removed file that the compiler listed must leave the listing, so it shows the copy depends on the file and little more.
- 150 of the complete targets were built. The others were not.
- A diagnostic message is not compared.
- Unproven sets are not graded.
