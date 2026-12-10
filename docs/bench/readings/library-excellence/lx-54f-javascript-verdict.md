LX-54f holdout verdict: PASS

# LX-54f JavaScript fingerprint holdout

T65 accepted the independent JavaScript fingerprint campaign as PASS. One
native preflight and one product run on `b6dcae25c` graded 1,687
declarations on B2 and B8. Every bar and shape had zero issues, and there
were zero whole-file withholds. Both subjects are spent and join the
development pool.

## T66 shared-reader replay

The TypeScript span repair uses the same parser helper for JavaScript and
TypeScript. Before and after outputs on both spent JavaScript subjects were
byte-identical across 543 tracked `.js`, `.cjs`, `.mjs` and `.jsx` files in
19 batches. The JavaScript PASS therefore remains valid and the capability
is proven under T65-R7 and T66-R8. The namespace-variable instrument
correction is TypeScript-only.


Fresh T50 regrades with the T66 reader compare 18,224 development B2 pairs
and 5,673 shifted B7 pairs, with zero disagreements. B8 has 1,987 nodes,
including 300 development nodes and all 1,687 spent holdout declarations, with
zero issues. No holdout predecessor pairs exist. The accepted T65 B2 outcomes
remain unchanged because the repaired reader is byte-identical to its previous
output across all 543 files from both spent subjects. The separate B1 control
still records 2,200 comparisons and 500 repeated files.
