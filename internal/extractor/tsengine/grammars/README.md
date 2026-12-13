## Compare generated parser sources

A change to the generator pin or a new generated row requires a source comparison. Use upstream's committed `src/parser.c` when available. For existing rows, also use the previous locked generator's output from the same grammar archive and patches. Preserve the exact new `parser.c` used in the new build before its temporary directory is removed.

```sh
python3 internal/extractor/tsengine/grammars/compare-generated-lexers.py actions \
  OLD/src/parser.c NEW/src/parser.c workspace/artifacts/lexer-actions.json
```

Run the comparator in `--upstream` mode for the upstream baseline. File written-set differences and the affected states' action comparisons, including unmatched states if present. Record the cause of each difference and grade any newly admitted case-fold keyword against its language's specification or native tool. The report identifies changed exact case-fold sets as well as per-site ranges.

For each generated lexer function and each of its states, the comparator evaluates the first transition for each integer from zero through U+10FFFF with EOF false. It evaluates EOF separately using lookahead zero, as core `lib/src/lexer.c` does. An action is advance, skip or no action. Targets are part of action equality. The receipt lists each changed action. It also pairs the written sets by state and ordinal, with range tables paired by their references. The comparator records every mask span and compares the remaining source exactly, preserving token acceptances, action kinds and targets, and guard order. Use `--write-action-streams` to preserve the full maximal inclusive code-point partitions and the EOF action for an independent check.

Compare the other files written by generation, `src/grammar.json`, `src/node-types.json` and the `src/tree_sitter/{alloc,array,parser}.h` headers. File the identities and full diff for any support header change. The proof of a header exception must exercise the compiled program or trace the compiled sources' local includes to show the changed header is unused. File the accepted witness readings and the exact build identities with the change.
