package deps_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const rustManifest = "[package]\nname = \"shape\"\nversion = \"0.1.0\"\nedition = \"2021\"\n"

// TestRustShapes pins one written shape per case: the plain forms give their
// edges, every other shape reads unknown (LX-14 E1 to E9, T7).
func TestRustShapes(t *testing.T) {
	cases := []struct {
		name     string
		files    map[string]string
		read     string
		complete bool
		want     []string
	}{
		{"plain child", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "mod x;\n", "src/x.rs": "pub fn f() {}\n"},
			"src/lib.rs", true, []string{"edge L1 import src/x.rs@"}},
		{"both child files (E2)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "mod x;\n", "src/x.rs": "", "src/x/mod.rs": ""},
			"src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"missing child (E2)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "mod x;\n"},
			"src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"attributed mod (E2)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "#[macro_use]\nmod x;\n", "src/x.rs": ""},
			"src/lib.rs", false, []string{"unknown L1 unsupported-construct", "unknown L2 unsupported-construct"}},
		{"mod inside an inline module (L2)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "mod a {\n    mod b;\n}\n", "src/a/b.rs": ""},
			"src/lib.rs", false, []string{"unknown L2 unsupported-construct"}},
		{"non-root stem owns its directory (E2)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "mod a;\n", "src/a.rs": "mod b;\n", "src/a/b.rs": ""},
			"src/a.rs", true, []string{"edge L1 import src/a/b.rs@"}},
		{"inherited edition (E1)", map[string]string{"Cargo.toml": "[package]\nname = \"shape\"\nedition.workspace = true\n[workspace]\n", "src/lib.rs": ""},
			"src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"member glob (L6)", map[string]string{"Cargo.toml": rustManifest + "[workspace]\nmembers = [\"crates/*\"]\n", "src/lib.rs": ""},
			"src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"path dependency outside the root (T7)", map[string]string{"Cargo.toml": rustManifest + "[dependencies]\nfar = { path = \"../far\" }\n", "src/lib.rs": "use far::X;\n"},
			"src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"patched package (E5)", map[string]string{"Cargo.toml": rustManifest + "[dependencies]\nserde = \"1\"\n[patch.crates-io]\nserde = { path = \"vendor/serde\" }\n", "src/lib.rs": "use serde::X;\n"},
			"src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"glob in an inner scope (E4)", map[string]string{"Cargo.toml": rustManifest + "[dependencies]\nserde = \"1\"\n", "src/lib.rs": "mod a {\n    use super::*;\n    fn f() { serde::g(); }\n}\nfn h() { serde::g(); }\n"},
			"src/lib.rs", false, []string{"edge L5 import cargo:serde@", "unknown L2 unbounded-glob", "unknown L3 unbounded-glob", "unknown L5 external-unpinned"}},
		{"shadowed by a local module (E4)", map[string]string{"Cargo.toml": rustManifest + "[dependencies]\nserde = \"1\"\n", "src/lib.rs": "mod serde {\n    pub fn g() {}\n}\nfn h() { serde::g(); }\n"},
			"src/lib.rs", true, nil},
		{"listed macro with a path (E8)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "fn f() { println!(\"{}\", crate::X); }\nconst X: u8 = 1;\n"},
			"src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"listed macro rebound in the package (E8)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "mod m;\nfn f() { vec![1]; }\n", "src/m.rs": "macro_rules! vec { () => {} }\n"},
			"src/lib.rs", false, []string{"edge L1 import src/m.rs@", "unknown L2 unsupported-construct"}},
		{"unlisted attribute and derive (E8)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "#[derive(Debug, Serialize)]\nstruct S;\n#[cfg_attr(test, allow(x))]\nfn f() {}\n"},
			"src/lib.rs", false, []string{"unknown L1 unsupported-construct", "unknown L3 unsupported-construct"}},
		{"sysroot crate without a runtime class (D1)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "use std::fmt;\n"},
			"src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"embed (D2)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "const S: &str = include_str!(\"x.txt\");\n"},
			"src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"path attribute in the package", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "mod x;\n", "src/x.rs": "#[path = \"y.rs\"]\nmod y;\n", "src/x/y.rs": ""},
			"src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"prelude and primitive heads (E4a)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "fn f() -> Option<u8> { let _ = Vec::<u8>::new(); let _ = u8::MAX; Option::None }\n"},
			"src/lib.rs", true, nil},
		{"super walks to the parent file (E3)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "mod a;\nmod b;\n", "src/a.rs": "use super::b::C;\n", "src/b.rs": "pub struct C;\n"},
			"src/a.rs", true, []string{"edge L1 import src/b.rs@", "edge L1 import src/lib.rs@"}},
		{"build script (E7)", map[string]string{"Cargo.toml": rustManifest, "build.rs": "fn main() {}\n", "src/main.rs": "fn main() {}\n"},
			"src/main.rs", true, []string{"edge L0 build-input build.rs@"}},
		{"build value (E7)", map[string]string{"Cargo.toml": strings.Replace(rustManifest, "edition", "build = \"gen.rs\"\nedition", 1), "gen.rs": "", "src/main.rs": "fn main() {}\n"},
			"src/main.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"parse error (E9)", map[string]string{"Cargo.toml": rustManifest, "src/lib.rs": "fn f( {\n"},
			"src/lib.rs", false, []string{"unknown L0 parse-error"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := fstest.MapFS{}
			for name, body := range c.files {
				repo[name] = &fstest.MapFile{Data: []byte(body)}
			}
			r, err := deps.New(deps.TrustUnmeasured("rust"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := r.ReadFile(context.Background(), repo, deps.Input{Path: c.read}, []byte(c.files[c.read]))
			if err != nil {
				t.Fatal(err)
			}
			if got.Complete != c.complete || !slices.Equal(rustSummary(got), c.want) {
				t.Errorf("complete %v, want %v\n got:  %q\n want: %q", got.Complete, c.complete, rustSummary(got), c.want)
			}
		})
	}
}
