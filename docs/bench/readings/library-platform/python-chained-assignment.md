# Python chained assignments

On 2026-12-28, CPython 3.14.7 parsed the fixture in
`TestPythonChainedAssignmentTargets` with `ast.parse`. The comparison
walked `Assign.targets` recursively through names and tuple or list targets.
It skipped attributes, subscripts and function bodies, and qualified class
targets. CPython returned `a`, `b`, `c`, `d`, `e`, `f`, `x`, `y`, `pair`,
`C.one` and `C.two`.

| Synthetic fixture | Before | After |
|---|---:|---:|
| Expected declarations found | 6/11 | 11/11 |
| Unexpected names among seven exclusions | 0/7 | 0/7 |

The original reader missed `b`, `c`, `d`, `e` and `pair`. The member and
golden tests passed under `-race`. The alignment tests check that repeated
names keep their separate ranges and shared assignments remain without a
fingerprint. This measurement leaves the corpus grade unchanged.
