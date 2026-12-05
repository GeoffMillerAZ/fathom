# LX-67d · Go standard packages across shipped ports

**PASS.** Four omitted public packages qualify for the `needs`
standard-library rule. All six public dependency wire controls match
their LAND-131 readings.

F82's count ran on public LAND-131
`1783fceecfe607efcc4aaee06938931e3e0373cf` after green ACK-131 and
before the implementation. Pinned Go 1.27.4 listed 391 unique paths
across 47 shipped GOOS/GOARCH pairs. The 177 portable runtime paths
appear in every non-cgo listing.

The 88 native listings comprise one `go list std` with cgo disabled
for each port and one with cgo enabled for each of the 41 ports for
which the toolchain reports cgo support. Go used its default
experiment settings with modules and workspaces disabled.

Of 214 paths absent from the portable inventory, four are public
package names. The other 210 include 186 internal paths and
24 vendored paths, counting a vendored internal path as vendored.
The full names and per-port receipts are in the census artifacts.

| Public omitted package | Ports with cgo off | Ports with cgo on |
|---|---:|---:|
| `encoding/json/jsontext` | 47 | 41 |
| `encoding/json/v2` | 47 | 41 |
| `runtime/cgo` | 0 | 41 |
| `syscall/js` | 1 | 0 |

The pinned inventory supplies these four packages to the existing
`needs` standard-library outside rule. The focused fixture resolves
each of the four without a U2 stopper. An unlisted dotless path and
a toolchain-internal package still stop the view. The context controls
also preserve the U2 stoppers for a local namespace, local replacement,
workspace, and vendor directory. The outcome and outside-rule lists
are the same closed sets.

The public dependency wire readings for all six focused inputs
are byte-identical before and after. In those reads, each of the
four public names has `unresolved-alias` and no import edge. The
portable runtime inventory and its schema remain covered by ADR-117.

## Replay

Use the pinned Go binary and run the native census from an empty
scratch output directory. The output includes all missing names,
their contexts and each listing's count and digest.

```sh
python3 -B calibration/oracles/dep-coverage/cov_go_needs_std.py \
  "$repo" "$pinned_go" "$output"
cmp "$output/public-missing-packages.txt" \
  pkg/lang/deps/internal/goruntime/port-packages.txt
GOMAXPROCS=4 go test -p 2 -race -count=1 \
  -run '^(TestNeedsStandardPackagesAcrossPorts|TestNeedsPortStdlibKeepsContextStoppers|TestNeedsOutcomesAreAClosedList|TestGoToolchainImportResolution)$' \
  -v ./pkg/lang/deps
```

Census aggregate SHA-256
`6e03eaeb160c69732000e4ff88ce8aecececff4680b8db323fbbc885e361ff9f`.
