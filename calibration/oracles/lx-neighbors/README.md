# lx-neighbors — LX-45's census of name-neighbor strategies

LX-45 (`docs/plans/library-excellence.md`) counts before it builds. This command reads a native SCIP index of a
development subject and the subject's source at the indexed SHA, and counts, per ring 1 language:

- `n_native`: call pairs (caller definition, callee definition) the index resolves, with the callee defined in
  the index and a caller definition whose enclosing range holds the call. A call is a reference whose written
  name is followed by `(` (Go `[..]` and TypeScript `<..>` type arguments, TypeScript `!` / `?.` and Rust's
  macro `!` allowed).
- `n_same` (strategy `same-file`, C1): a pair with a call written bare (no `.`, `->` or `::` before the name)
  whose callee is the one definition of the written name in the caller's file.
- `n_imp` (strategy `imported-file`, C2; Go `imported-package`): a pair whose callee, outside the caller's file,
  is the one definition of the written name across the files the caller's file imports directly (Go: the
  packages it imports). Import truth is the index's: the module an import statement names (a line the
  language's import pattern matches, continued through an open bracket, or a reference with the Import role),
  resolved by the index to the file that defines that module symbol. A re-export is not followed.
  `n_imp_through_reexports` also counts the files the index resolves each imported name to (the re-export
  followed to its definition); it is reported beside the floor, never instead of it.
- The rest of `n_native` by why neither rule took it, and the sites outside the floor: a callee the index does
  not define (`sites_callee_outside_index`), a local (`sites_callee_local`), a call outside every definition, and
  an approximate lexical count of `name(` outside comments and strings where the index writes no occurrence
  (`sites_oracle_blind`).

The floor (20 percent of `n_native` for each strategy) and the 300-pair sample minimum are applied to the pooled
counts. The command never runs a tool, uses the network or uses git; reads stay under the subject root, follow
no symlink and are bounded.

    go run ./calibration/oracles/lx-neighbors -lang go \
      -subject spf13/cobra=<checkout>=<index.scip>=<sha> -subject cli/cli=<checkout>=<index.scip>=<sha> > go.json

Indexes are taken with each producer's own recipe (`calibration/oracles/scip-go/README.md` C-R11 flags,
`scip-python/run.sh`, `scip-typescript/run.sh`, `rust-analyzer/README.md` with all features) in a scratch directory outside the repository. The frozen census
is `docs/bench/readings/library-excellence/lx-45-census-<language>.json`. `TestCensusFrozen` recomputes it
when `LX45_CENSUS` names a file of `<language> <subject spec>` lines, and compares byte for byte.
