LP2-101b verdict: PASS

# LP2-101b: this repository read whole at the default limits

Bar, set in the plan before the reading: on a clean clone, `links`, `inventory`, `affected` and
`closure -reverse -go-packages` list no inventory, file, byte or time limit. Each stays under 4 GiB of peak memory.
`affected` output is byte-equal to the old reader's at the same limits and takes at most half its time.

## Subject

A clean clone of this repository at `e26f847c7`: 15,497 tracked files. The old reader is that commit with only the
default limits raised to the new values, so both binaries read at 200,000 entries, 65,536 files, 512 MiB and
10 minutes. The paths are `affected pkg/lang/deps/reader.go` and
`closure -reverse -go-packages pkg/lang/deps/reader.go`.

Each verb ran once per binary, one at a time, on a shared 10-core machine. Load average was between 10 and 25, so
the times are not comparable to within a few tens of percent. Memory is the resident size summed over the process
tree, sampled every 0.25 s.

## Readings

| Verb | Old seconds | New seconds | Old peak MiB | New peak MiB | Output |
|---|---|---|---|---|---|
| `links` | 108.2 | 101.5 | 1479 | 1411 | byte-equal |
| `inventory` | 82.5 | 111.2 | 1475 | 1456 | byte-equal |
| `affected` | 374.0 | 37.3 | 2390 | 2465 | byte-equal |
| `closure -reverse -go-packages` | 2.5 | 2.8 | 35 | 43 | equal but `binary_digest` |

`affected` takes 10% of the old time. `links` and `inventory` do not use the changed path. Their time differences
are read as load.

No run lists an inventory, file, byte or time limit for the tree. Every run exits 1, which is right: `links` and
`inventory` keep 5 files over the per-file limit as `file-byte-limit`, `affected` keeps 5 `read-limit` stops, and
unreadable testdata and non-regular files stay listed.

## Not measured

`roles` was not run. Memory on Linux was not measured.
