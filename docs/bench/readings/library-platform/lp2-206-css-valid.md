LP2-206 verdict: PASS

# LP2-206: valid CSS reads complete

PostCSS 8.5.35 parsed 12 seeded valid files. "Before" is the parent commit, "after" is this change.

| Case | Before | After |
|---|---|---|
| Seeded valid files read clean, with the selectors and lines of the plain twin | 0 of 12 | 12 of 12 |
| Seeded Go templates read complete | 0 of 8 | 8 of 8 |
| Seeded broken files stay unclean | 4 of 4 | 4 of 4 |

Every tracked `.css` and `.html` file of three projects, compared by `outline` symbol names, kinds and lines:

| Project at commit | Files | Complete before | Of those, changed | Newly complete |
|---|---|---|---|---|
| miniflux/v2 09473722554f9996a22b9abbcea1ad75f68c2e52 | 52 | 50 | 0 | 2 |
| twbs/bootstrap 6e1f75f420f68e1d52733b8e407fc7c3766c9dba | 150 | 140 | 0 | 0 |
| jgthms/bulma 3fd2f6502678c09dc39d2fe37980b88c2c5bc534 | 423 | 383 | 0 | 5 |

No incomplete file has fewer symbols than before. In miniflux `find` now reads `common.css` and its 304 symbols.

The first run found one loss. A 1.4 MB incomplete stylesheet in bulma lost all 19974 symbols, because two parse trees passed the grammar module's 64 MiB limit. CSS now frees the written tree before it parses the rewrite. `TestCSSRepairLargeFileKeepsSymbols` holds this.

A name that a template action is part of, such as `.btn-{{ .v }}`, is dropped and the file reads incomplete. A review found that such names were first reported as written or cut short. The corpus table was measured before this rule. The rule only touches a file that was rewritten or holds an action outside comments and strings.

Not measured: the added parse time on large broken files.
