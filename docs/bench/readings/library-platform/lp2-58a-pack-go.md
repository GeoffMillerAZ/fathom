# LP2-58a the pack for Go

LP2-58a verdict: PASS

## Method

- Subjects: the three pins of `calibration/oracles/lang-library/lp2-58a/subjects.json` (caddy, gin, prometheus).
- Commits: walked back from each pin, single parent only, the first 50 with at least three needed declarations.
- Diff: non-test, non-vendor Go files, renames off.
- Needed: an in-tree top-level declaration that `go/types` resolves from the changed declarations and that lies outside them.
- Score: the share of needed declarations whose name line the output holds, averaged over commits.
- Baseline: aider-chat 0.86.2 (scipy 1.18.1), a token counted as a byte, the changed files as chat files.
- Run: `go run record.go -checkouts DIR -pack FATHOM_LANG -python PYTHON` in the oracle folder.
- Output: `record.json` holds counts, sizes and a digest of each map. It holds no map text.

## Result

150 commits. Skipped: 73 with fewer than three needed declarations, 169 with no Go change. Plans over budget: 0. Unequal reruns: 0.

| Budget | Pack | aider | aider with the given files credited |
|---|---|---|---|
| 8 KiB | 0.729 | 0.164 | 0.715 |
| 32 KiB | 0.907 | 0.262 | 0.813 |

The last column also credits aider with every needed declaration in a given file, at no bytes. It is the stricter comparison, because aider's map leaves those files out.

| Subject | Budget | Pack | aider | aider with the given files credited |
|---|---|---|---|---|
| caddy | 8 KiB | 0.686 | 0.233 | 0.689 |
| caddy | 32 KiB | 0.960 | 0.377 | 0.832 |
| gin | 8 KiB | 0.889 | 0.169 | 0.829 |
| gin | 32 KiB | 0.958 | 0.257 | 0.916 |
| prometheus | 8 KiB | 0.611 | 0.091 | 0.628 |
| prometheus | 32 KiB | 0.803 | 0.152 | 0.690 |

## Limits

- At 8 KiB the pack is slightly under the stricter column on caddy and prometheus. The bar is the mean over all commits.
- aider's map passed the byte budget on some commits. That favours aider.
- The record was made before diff entries with no new lines got `unheld` rows. That change adds no span.
