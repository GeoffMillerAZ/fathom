LP2-243 verdict: PASS

One link no longer stops every package import, pnpm and Yarn lockfiles pin versions, and JSX adds its import. On five
public projects 2,893 of 2,893 judged pins equal the package manager's answer, and 0 of 2,133 external edges resolve
to a tree file under the compiler, over more than 6,000 judged imports.

## Method

The subjects are in `calibration/oracles/lang-library/lp2-243/pins.json`, written before the first run. `run.sh`
there repeats it. The compiler is TypeScript 5.9.3. Packages were installed with scripts off. The files read are all
tracked `.ts`, `.tsx`, `.mts` and `.cts` files, on a clone with no packages.

| Project | Manager | Committed links |
|---|---|---|
| TanStack/query | pnpm | 43 |
| jestjs/jest | Yarn Berry | 2 |
| emotion-js/emotion | Yarn Berry | 0 |
| Shopify/quilt | Yarn classic | 0 |
| jaredpalmer/formik | Yarn classic | 2 |

## Pins

A probe file beside each tracked manifest imports each of its dependencies. The judge is `pnpm list --lockfile-only`
for pnpm, and `@yarnpkg/parsers` or `@yarnpkg/lockfile` for Yarn.

| Project | Judged pins | Equal | Wrong | Judge has a version, reader none |
|---|---|---|---|---|
| query | 1,905 | 1,905 | 0 | 7 |
| jest | 458 | 458 | 0 | 21 |
| emotion | 199 | 199 | 0 | 14 |
| quilt | 220 | 220 | 0 | 0 |
| formik | 111 | 111 | 0 | 4 |
| All | 2,893 | 2,893 | 0 | 46 |

Two changes to the harness came after a first run.

- The probe runs with every `tsconfig` and `jsconfig` removed. With them in place a parent configuration from an
  uninstalled package leaves every name unknown, and quilt and formik gave no pin to judge.
- A jest fixture folder with its own `yarn.lock` is now judged by that lockfile. `run.sh` saved the first jest judge
  result, so `judge.cjs` was run again on the saved rows. It gave 458 of 458.

22 pins of query and formik are not judged. Each is an exact range in a folder that no workspace lists and that has no
lockfile. The reader has always pinned the written version there.

## Imports

| Project | File edges | Equal | Runtime sibling | External edges | External that is a tree file | JSX imports |
|---|---|---|---|---|---|---|
| query | 3,232 | 3,229 | 3 | 2,023 | 0 | 237 |
| jest | 1,528 | 1,526 | 2 | 4 | 0 | 2 |
| emotion | 149 | 149 | 0 | 101 | 0 | 0 |
| quilt | 1,281 | 1,281 | 0 | 2 | 0 | 0 |
| formik | 86 | 86 | 0 | 3 | 0 | 0 |

No JSX import is external or names another file than the compiler's. Apart from imports, Node judges `require` calls
in TypeScript files. 64 calls in jest and 3 in quilt differ, all file edges and none external. LP2-240 reports the
same class.

## Files with no unknown

| Project | Files | Before | After |
|---|---|---|---|
| query | 2,111 | 195 | 603 |
| jest | 1,000 | 7 | 7 |
| emotion | 186 | 47 | 77 |
| quilt | 776 | 0 | 0 |
| formik | 88 | 0 | 0 |
| All | 4,161 | 249 | 687 |

Reasons left, as files that have each code. One file may have several.

| Project | unresolved-alias | unsupported-construct | config-extends-unread | external-unpinned | Other |
|---|---|---|---|---|---|
| query | 931 | 483 | 175 | 435 | 29 |
| jest | 640 | 75 | 983 | 3 | 33 |
| emotion | 78 | 86 | 0 | 6 | 3 |
| quilt | 448 | 19 | 774 | 2 | 3 |
| formik | 68 | 87 | 0 | 1 | 3 |

jest and quilt do not move because their configurations extend a package that is not installed.

## Other readers that stop on a link

- `java_tree.go` makes the whole Java tree a gap on any link. Not changed. A Java absence is over compiled sources,
  and a link out of the tree can add some.
- `python_absence.go` refuses the tree only for a linked archive or root initializer. Not changed.
- `dockerfile_context.go`, `cue_embed.go`, `go_embed.go` and the C include reader judge the linked path only.
- `pkg/depgraph/compose` rollup and unit keys mark the linked path only.

## Not covered

- A lockfile is found at the folder or at the workspace root that lists it.
- A Yarn `catalog:` range and any dependency named by a root `resolutions` entry get no pin.
- `unused-exports` still does not count the names JSX takes from a local runtime.
