# LX-54d Python delta holdout instrument

This directory preserves the exact sources used by the first
independent Python delta holdout. See `instrument.md` for the frozen
native protocol and release order. The required CPython is 3.13.16,
with the historical and seeded files checked by the product
candidate's pinned grammar.

The independent operator builds the grammar adapter from
`_grammar/grammar.go` in the exact product archive's ignored
workspace. The product grader and controls are in `_grade/`.
Copy them to a separate ignored workspace package in that archive
and run the controls there. Build the grader outside any
enclosing checkout or turn off the version stamp.

```sh
GOWORK=off go build -buildvcs=false -o GRADER ./workspace/_lx54d_grader
```

Before the product invocation, bind the binary digest and source
archive to the independent release receipt. Keep the frozen
plan, witnesses, raw result and private cases in custody.
`instrument-sources.sha256` binds the graded sources.
