LP2-154 verdict: PASS

LP2-154 verdict: PASS

# CSS line ranges against postcss

Date: 2026-12-24. Oracle: postcss 8.5.35, `rule.selectors` and `--` declarations, compared by name with spaces collapsed.
Sample rule: every tracked `.css` file of each project at the pinned commit.
Script and raw counts: `calibration/oracles/lang-library/lp2-154/`.

| Project | License | Commit | Files | Rules | Entries | Both list | Same lines | Skipped files | Incomplete files |
|---|---|---|---|---|---|---|---|---|---|
| twbs/bootstrap | MIT | 1ad03a13b2e7d34cee40289282ddbfe941108d06 | 33 | 19860 | 28314 | 14258 | 14258 | 4 | 3 |
| jgthms/bulma | MIT | 7e6e20c230b07d75ee794ad2b7ecc84bbe4292f6 | 69 | 73246 | 169980 | 88963 | 88963 | 20 | 16 |
| sindresorhus/github-markdown-css | MIT | 7f38dcb9054bc5d860fac65291f5c98fef47932c | 7 | 1340 | 2272 | 2272 | 2272 | 0 | 0 |
| picocss/pico | MIT | a07563ddc856e6ed31a740e33b0397814227d469 | 238 | 80980 | 266530 | 133265 | 133265 | 119 | 118 |
| andybrewer/mvp | MIT | 629ba5eb91362afe2504fdd09a1ac039e2fca420 | 1 | 87 | 166 | 166 | 166 | 0 | 0 |
| kognise/water.css | MIT | d950cbc9f8607521587fae1aa523f85e25f8396f | 19 | 272 | 590 | 414 | 414 | 2 | 0 |

The first four are development data: earlier tries of this row read them.
mvp and water.css are the grade. No CSS reading or CSS corpus list in this repository names them.
They were chosen before the run, and no reader code changed after it.

- Agreement: 239338 of 239338 entries that both list, 1.000. On mvp and water.css: 580 of 580.
- Listed by postcss only: 228514, all in files skipped as `generated` (minified). The reader refuses them whole and `at` answers unknown.
- Listed by postcss only in a file that was read: 0.
- Listed by this reader only: 0.

## Seeded files

`internal/extractor/testdata/css_spans` holds hand-written files and the recorded postcss answers.
`TestCSSSpansAgreeWithPostCSS` replays them.

## Not proven

- A parse error makes the whole file incomplete: 137 of the 222 files that were read. `at` answers unknown in them.
  Their listed ranges agreed, but the reader cannot show that an error lost no rule.
  Seen causes include nested `.r &`, and lines that hold `@-moz-document`, `@container` and range media queries.
- Keyframe steps are not selectors and are not graded.
- CSS `occurrences` stays capped unmeasured.
