LP2-160 verdict: PASS

The bar: the grade of every dialect and view is pinned before and after, and only the listed changes differ.

- `pkg/lang/testdata/view_grades.txt` pins 2380 cells, 119 dialects by 20 views, before and after, one line per dialect.
- 92 cells moved. `lp2-160-view-grades.md` lists each one.
- `TestViewGradesSkipInapplicableFacts` compares the pins with the matrix and the listed changes with the pins. The default reader lacks the optional grammar dialects, so the test adds them from the generated table and compares every pin.
- CSS, HTML and Go templates have a not-applicable signature cell. CSS and Go templates also gained a proven read rule.

## Differences from the row's forecast

- `outline`, `find` and `annotate` read proven for docker-compose and github-actions, not unmeasured. Their span fact is already proven.
- The same three views rise from unmeasured to proven for HTML, from the new signature cell.
- `pathrefs` has 6 newly partial dialects, not 9.

## Closing rows

The new view debt names LX-54 for `delta`, LX-49 for `facts`, LX-67f for `needs` and `pathrefs`, LX-47 for `sbom`, LX-42 for `treedelta` and LX-55 for `occurrences`. No open row names `facts` or `pathrefs` views, so LX-49 and LX-67f are the nearest owners.
