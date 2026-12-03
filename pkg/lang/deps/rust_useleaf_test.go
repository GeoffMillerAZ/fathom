package deps_test

import "testing"

// TestRustOneSegmentUseLeaf pins a round 2 defect found while adding D1: a
// one-segment use leaf (`use x as y;`) resolved its head twice, so a path
// through the binding lost its edge to the module file.
func TestRustOneSegmentUseLeaf(t *testing.T) {
	runRustShapes(t, []rustShape{
		{"one-segment use binding walks to its module", map[string]string{"Cargo.toml": rustManifest,
			"src/lib.rs": "mod x;\nuse x as y;\nfn f() { y::g(); }\n", "src/x.rs": "pub fn g() {}\n"},
			"src/lib.rs", true, []string{"edge L1 import src/x.rs@", "edge L2 import src/x.rs@", "edge L3 import src/x.rs@"}},
	})
}
