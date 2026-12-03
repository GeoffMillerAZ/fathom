package deps_test

import "testing"

// TestRustInheritedEdition pins round 2 item 7: `edition.workspace = true`
// reads the literal edition in `[workspace.package]` of the root whose literal
// members list names the package; every other shape stays unknown.
func TestRustInheritedEdition(t *testing.T) {
	inherit := "[package]\nname = \"a\"\nedition.workspace = true\n"
	runRustShapes(t, []rustShape{
		{"member inherits the root's edition", map[string]string{
			"Cargo.toml":   "[workspace]\nmembers = [\"a\"]\n[workspace.package]\nedition = \"2021\"\n",
			"a/Cargo.toml": inherit, "a/src/lib.rs": "mod x;\nfn f() -> u8 { u8::try_from(1u16).unwrap() }\n", "a/src/x.rs": ""},
			"a/src/lib.rs", true, []string{"edge L1 import a/src/x.rs@"}},
		{"root package inherits its own workspace edition", map[string]string{
			"Cargo.toml": "[package]\nname = \"a\"\nedition.workspace = true\n[workspace]\n[workspace.package]\nedition = \"2024\"\n",
			"src/lib.rs": "mod x;\n", "src/x.rs": ""},
			"src/lib.rs", true, []string{"edge L1 import src/x.rs@"}},
		{"the edition read is the inherited one (2018 has no TryFrom in its prelude)", map[string]string{
			"Cargo.toml":   "[workspace]\nmembers = [\"a\"]\n[workspace.package]\nedition = \"2018\"\n",
			"a/Cargo.toml": inherit, "a/src/lib.rs": "fn f() -> u8 { TryFrom::try_from(1u16).unwrap() }\n"},
			"a/src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"no edition in the workspace package table", map[string]string{
			"Cargo.toml":   "[workspace]\nmembers = [\"a\"]\n[workspace.package]\nversion = \"1.0.0\"\n",
			"a/Cargo.toml": inherit, "a/src/lib.rs": ""},
			"a/src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"non-literal workspace edition", map[string]string{
			"Cargo.toml":   "[workspace]\nmembers = [\"a\"]\n[workspace.package]\nedition = 2021\n",
			"a/Cargo.toml": inherit, "a/src/lib.rs": ""},
			"a/src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"root does not list the package", map[string]string{
			"Cargo.toml":   "[workspace]\nmembers = [\"b\"]\n[workspace.package]\nedition = \"2021\"\n",
			"a/Cargo.toml": inherit, "a/src/lib.rs": "",
			"b/Cargo.toml": "[package]\nname = \"b\"\nedition = \"2021\"\n", "b/src/lib.rs": ""},
			"a/src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"member glob in the root", map[string]string{
			"Cargo.toml":   "[workspace]\nmembers = [\"a*\"]\n[workspace.package]\nedition = \"2021\"\n",
			"a/Cargo.toml": inherit, "a/src/lib.rs": ""},
			"a/src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"no workspace at all", map[string]string{
			"Cargo.toml": inherit, "src/lib.rs": ""},
			"src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"edition table with another key", map[string]string{
			"Cargo.toml":   "[workspace]\nmembers = [\"a\"]\n[workspace.package]\nedition = \"2021\"\n",
			"a/Cargo.toml": "[package]\nname = \"a\"\nedition = { workspace = true, x = 1 }\n", "a/src/lib.rs": ""},
			"a/src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
	})
}
