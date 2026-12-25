LP2-96b verdict: PASS

# LP2-96b: `affected` for embedded files, against go list

No answer misses a test package that `go list -test -deps` names. The median
count of core test packages is at most 1.5 times Go's on each tree.

## Method

`calibration/oracles/lang-library/lp2-96b` holds the grader, the sample rule and
`record.json`. The trees are this repository at `eaba94f94` with the
LP2-96b change, `etcd-io/etcd` at `f5d605a93` and `gohugoio/hugo` at
`3f35721fb`. Every package gives one changed file.

## Result

| Tree | Modules | Packages | Cases | Missed | Missed by core alone | Median Go | Median core |
|---|---:|---:|---:|---:|---:|---:|---:|
| fathom | 78 | 411 | 475 | 0 | 2 | 1 | 1 |
| etcd | 12 | 176 | 176 | 0 | 2756 | 18.5 | 1 |
| hugo | 2 | 184 | 190 | 0 | 0 | 74 | 74 |

`Missed` counts against core and widened together. The embed cases number
64, 0 and 6.

## How to read it

- No read limit was reached. Folders that git ignores are not walked and links
  are not followed, as in every tree read. `etcd` has 11 linked paths,
  and the Go ones are stops.
- An ignored folder is a stop that widens to every folder. That is the case in
  this repository and in `hugo`, so their zero in `Missed` proves little. Their
  core column is the stronger figure.
- In `etcd` the modules take each other through `replace`, which is a stop and
  not a core arc. Its core is far smaller than Go's answer, and only core and
  widened together cover it. The bar limits the core from above only.
- `go list` refuses 2 oracle modules of this repository until they are
  tidied. Their packages give no case.

## Limits

- The native side is the host build only.
- `-go-config` has no corpus measurement. `TestAffectedEmbeddedSeed` proves it on
  seeded cases.
- `etcd` has no package with an embed.
