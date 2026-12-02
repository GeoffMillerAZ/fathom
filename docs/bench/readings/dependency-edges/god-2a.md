Verdict: PASS for portable Go runtime identity. Go remains unmeasured for dependency completeness.

# GOD-2a · Go runtime imports

The reader labels a Go toolchain import `runtime` when the target is in
the portable inventory and the module has no competing claim. The inventory
contains 177 packages common to 47 Go 1.27.4 non-cgo targets in default
and nojsonv2 modes. The selected toolchain supplies the packages to the build.

The built-in reader, SDK and boundary evaluator check membership with
`goruntime.ContainsTarget`. The CUE membership expression is generated
from the same inventory and compared exactly in a test. The `runtime` wire
shape carries an empty version. The four historical resolution values and
their CLI row export encodings passed byte equality controls.

The reader fixtures check an admitted runtime package, an absent dotless
package, a platform-specific package, an experiment-specific package and a
competing requirement or replacement. Declaration, boundary and schema
fixtures check identity, Go dialect, provenance and empty version.
The built-in external-import fixture keeps a checksum-backed module import
unversioned, with an `external-unpinned` unknown. A resolver can still
provide existing external evidence through the existing contract.

```sh
fathom-lang deps -trust-unmeasured go path/to/file.go
fathom-lang deps -trust-unmeasured go -export path/to/file.go
```

The inventory test runs against the pinned Go. Pass
`FATHOM_COV_GO_CONTROL=1` to enable it. The native control covers synthetic
inputs. The development and sealed admission measurements have their own
readings.
