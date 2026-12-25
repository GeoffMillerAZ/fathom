# LP2-66b needed sets read by building from them

`pins.json` names the subjects. It was written before any run. None of them is
graded by LP2-66a.
A subject with `"round": 2` is of the second reading. It adds TypeScript
subjects only, pinned before its runs. Every step reads the latest round, and
`report` keeps the stored results of the earlier one.

Run from this folder, with `node`, `npm` and `jq` present:

```sh
./prepare.sh "$WORK"
go run . sets "$WORK"     # the product reads the clean clones
go run . gate "$WORK"     # the compiler compiles each full tree
go run . grade "$WORK"    # two workers, saves each case, resumes
go run . report "$WORK"   # writes results.json and prints the verdict
```

`FATHOM_LP266B_LIMIT=3` ends a grade after three cases.

Each case writes one `tsconfig` file beside the target's nearest configuration,
in the full tree and in the copy. It extends that configuration, names the
target as its only file and sets `noEmit`, `allowJs` and
`ignoreDeprecations`. The copy gets links to the installed packages. A link
that points into the full tree points into the copy instead.

`go test .` grades the comparison on hand cases and checks that the verdict of
`results.json` is the first line of the reading. It runs no compiler.
