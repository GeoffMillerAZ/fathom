package deps_test

import (
	"context"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type rustShape struct {
	name     string
	files    map[string]string
	read     string
	complete bool
	want     []string
}

func runRustShapes(t *testing.T, cases []rustShape) {
	t.Helper()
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

const rustLockHex = "version = 4\n\n[[package]]\nname = \"hex\"\nversion = \"0.4.3\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\n"

// TestRustSoundnessRound2 pins the false-complete defects of the LX-14 round 2
// review: each shape here read complete in round 1.
func TestRustSoundnessRound2(t *testing.T) {
	hexManifest := rustManifest + "[dependencies]\nhex = \"0.4\"\n"
	runRustShapes(t, []rustShape{
		// A1: a macro inside an attribute value is unknown, and the package
		// scan matches every include form.
		{"include_str in a doc attribute (A1)", map[string]string{"Cargo.toml": rustManifest, "README.md": "x",
			"src/lib.rs": "#![doc = include_str!(\"../README.md\")]\nmod x;\n", "src/x.rs": ""},
			"src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"macro in an attribute value (A1)", map[string]string{"Cargo.toml": rustManifest,
			"src/lib.rs": "#[doc = concat!(\"a\", \"b\")]\npub fn f() {}\n"},
			"src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"include_bytes elsewhere in the package (A1)", map[string]string{"Cargo.toml": rustManifest,
			"src/lib.rs": "mod x;\n", "src/x.rs": "pub const B: &[u8] = include_bytes!(\"b.bin\");\n", "src/b.bin": "x"},
			"src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
		// A2: value items do not bind a path head; rustc resolves the
		// prefix in the type namespace.
		{"fn named like a crate (A2)", map[string]string{"Cargo.toml": hexManifest, "Cargo.lock": rustLockHex,
			"src/lib.rs": "pub fn hex(b: &[u8]) -> String { hex::encode(b) }\n"},
			"src/lib.rs", true, []string{"edge L1 import cargo:hex@0.4.3"}},
		{"const and static named like a crate (A2)", map[string]string{"Cargo.toml": hexManifest, "Cargo.lock": rustLockHex,
			"src/lib.rs": "pub const hex: u8 = 0;\nfn f() { hex::encode(); }\nmod m {\n    static hex: u8 = 0;\n    fn g() { hex::decode(); }\n}\n"},
			"src/lib.rs", true, []string{"edge L2 import cargo:hex@0.4.3", "edge L5 import cargo:hex@0.4.3"}},
		{"struct named like a crate shadows it (A2)", map[string]string{"Cargo.toml": hexManifest, "Cargo.lock": rustLockHex,
			"src/lib.rs": "pub struct hex;\nfn f() { hex::encode(); }\n"},
			"src/lib.rs", true, nil},
		// A3: a `use` binding or a glob in the walked scope can re-export a
		// module, so the walk reads unknown there.
		{"glob re-export in the walked scope (A3)", map[string]string{"Cargo.toml": rustManifest,
			"src/lib.rs":     "mod prelude;\nmod util;\nfn g() { crate::prelude::foo::bar(); }\n",
			"src/prelude.rs": "pub use crate::util::*;\n", "src/util.rs": "pub mod foo {\n    pub fn bar() {}\n}\n"},
			"src/lib.rs", false, []string{"edge L1 import src/prelude.rs@", "edge L2 import src/util.rs@",
				"edge L3 import src/prelude.rs@", "unknown L3 unsupported-construct"}},
		{"named re-export in the walked scope (A3)", map[string]string{"Cargo.toml": rustManifest,
			"src/lib.rs":     "mod prelude;\nmod util;\nfn g() { crate::prelude::foo::bar(); }\n",
			"src/prelude.rs": "pub use crate::util::foo;\n", "src/util.rs": "pub mod foo {\n    pub fn bar() {}\n}\n"},
			"src/lib.rs", false, []string{"edge L1 import src/prelude.rs@", "edge L2 import src/util.rs@",
				"edge L3 import src/prelude.rs@", "unknown L3 unsupported-construct"}},
		{"plain item in the walked scope stays complete (A3)", map[string]string{"Cargo.toml": rustManifest,
			"src/lib.rs":  "mod util;\nfn g() { crate::util::Thing::new(); }\n",
			"src/util.rs": "pub struct Thing;\nimpl Thing {\n    pub fn new() {}\n}\n"},
			"src/lib.rs", true, []string{"edge L1 import src/util.rs@", "edge L2 import src/util.rs@"}},
		// A4: a target's own edition, and member names only through a
		// listed dependency.
		{"lib with its own edition (A4)", map[string]string{"Cargo.toml": rustManifest + "[lib]\nedition = \"2018\"\n",
			"src/lib.rs": "mod x;\n", "src/x.rs": ""},
			"src/lib.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"bin with its own edition (A4)", map[string]string{"Cargo.toml": rustManifest + "[[bin]]\nname = \"shape\"\npath = \"src/main.rs\"\nedition = \"2018\"\n",
			"src/lib.rs": "mod x;\n", "src/x.rs": "", "src/main.rs": "fn main() {}\n"},
			"src/main.rs", false, []string{"unknown L0 unsupported-construct"}},
		{"lib of a package whose bin sets an edition stays plain (A4)", map[string]string{"Cargo.toml": rustManifest + "[[bin]]\nname = \"shape\"\npath = \"src/main.rs\"\nedition = \"2018\"\n",
			"src/lib.rs": "mod x;\n", "src/x.rs": "", "src/main.rs": "fn main() {}\n"},
			"src/lib.rs", true, []string{"edge L1 import src/x.rs@"}},
		{"member not listed as a dependency (A4)", map[string]string{
			"Cargo.toml":   "[workspace]\nmembers = [\"a\", \"b\"]\n",
			"a/Cargo.toml": "[package]\nname = \"a\"\nedition = \"2021\"\n", "a/src/lib.rs": "use b::X;\n",
			"b/Cargo.toml": "[package]\nname = \"b\"\nedition = \"2021\"\n", "b/src/lib.rs": "pub struct X;\n"},
			"a/src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"member listed as a path dependency (A4)", map[string]string{
			"Cargo.toml":   "[workspace]\nmembers = [\"a\", \"b\"]\n",
			"a/Cargo.toml": "[package]\nname = \"a\"\nedition = \"2021\"\n[dependencies]\nb = { path = \"../b\" }\n", "a/src/lib.rs": "use b::X;\n",
			"b/Cargo.toml": "[package]\nname = \"b\"\nedition = \"2021\"\n", "b/src/lib.rs": "pub struct X;\n"},
			"a/src/lib.rs", true, []string{"edge L1 import b/src/lib.rs@"}},
	})
}

// TestRustRuntimeNames pins ruling D1: a sysroot crate name reads runtime
// only when no dependency key, member, extern crate rename or in-scope
// binding has that name.
func TestRustRuntimeNames(t *testing.T) {
	runRustShapes(t, []rustShape{
		{"sysroot crates read runtime (D1)", map[string]string{"Cargo.toml": rustManifest,
			"src/lib.rs": "use std::fmt;\nfn f() -> core::cell::Cell<u8> {\n    todo!()\n}\nfn g() { alloc::vec::Vec::<u8>::new(); }\n"},
			"src/lib.rs", true, []string{"edge L1 import rust:std@", "edge L2 import rust:core@", "edge L5 import rust:alloc@"}},
		{"dependency key named like a sysroot crate (D1)", map[string]string{"Cargo.toml": rustManifest + "[dependencies]\ncore = { package = \"corelib\", version = \"1\" }\n",
			"src/lib.rs": "use core::cell::Cell;\n"},
			"src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"member named like a sysroot crate (D1)", map[string]string{
			"Cargo.toml":   "[workspace]\nmembers = [\"a\", \"std\"]\n",
			"a/Cargo.toml": "[package]\nname = \"a\"\nedition = \"2021\"\n", "a/src/lib.rs": "use std::fmt;\n",
			"std/Cargo.toml": "[package]\nname = \"std\"\nedition = \"2021\"\n", "std/src/lib.rs": ""},
			"a/src/lib.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"extern crate rename to a sysroot name in the package (D1)", map[string]string{"Cargo.toml": rustManifest,
			"src/lib.rs": "extern crate alloc as std;\nmod m;\n", "src/m.rs": "use std::fmt;\n"},
			"src/m.rs", false, []string{"unknown L1 unsupported-construct"}},
		{"in-scope binding of a sysroot name (D1)", map[string]string{"Cargo.toml": rustManifest,
			"src/lib.rs": "mod x;\nuse x as std;\nfn f() { std::g(); }\n", "src/x.rs": "pub fn g() {}\n"},
			"src/lib.rs", true, []string{"edge L1 import src/x.rs@", "edge L2 import src/x.rs@", "edge L3 import src/x.rs@"}},
	})
}

const (
	regexManifest = rustManifest + "\n[dependencies]\nregex = \"1\"\n"
	rustLockRegex = "version = 4\n\n[[package]]\nname = \"regex\"\nversion = \"1.11.1\"\nsource = \"registry+https://github.com/rust-lang/crates.io-index\"\n"
)

// TestRustSoundnessRound3 pins round 3 item 2: an `extern crate` in the
// walked scope binds a name in the type namespace, so a path through that
// scope can reach a crate the walk would read as a local item.
func TestRustSoundnessRound3(t *testing.T) {
	runRustShapes(t, []rustShape{
		{"renamed extern crate in the walked scope (R3-2)", map[string]string{"Cargo.toml": regexManifest, "Cargo.lock": rustLockRegex,
			"src/lib.rs":     "mod prelude;\nfn g() { crate::prelude::foo::Regex::new(); }\n",
			"src/prelude.rs": "pub extern crate regex as foo;\n"},
			"src/lib.rs", false, []string{"edge L1 import src/prelude.rs@", "edge L2 import src/prelude.rs@",
				"unknown L2 unsupported-construct"}},
		{"sysroot extern crate in an inline module reached by path (R3-2)", map[string]string{"Cargo.toml": rustManifest,
			"src/lib.rs":  "pub mod __private {\n    pub extern crate core;\n}\nmod user;\n",
			"src/user.rs": "fn g() { crate::__private::core::mem::drop(1); }\n"},
			"src/user.rs", false, []string{"edge L1 import src/lib.rs@", "unknown L1 unsupported-construct"}},
		{"inline module without an extern crate stays complete (R3-2)", map[string]string{"Cargo.toml": rustManifest,
			"src/lib.rs":  "pub mod __private {\n    pub fn drop(_: u8) {}\n}\nmod user;\n",
			"src/user.rs": "fn g() { crate::__private::drop(1); }\n"},
			"src/user.rs", true, []string{"edge L1 import src/lib.rs@"}},
	})
}

// TestRustSoundnessRound4 pins round 4: the walked scope is scanned for every
// declaration count, so a cfg-gated module beside a cfg-gated binding of the
// same name reads unknown (item 1), and an item-level `m!(...);`, which
// tree-sitter-rust parses as an expression_statement, counts as a macro
// invocation there (item 2).
func TestRustSoundnessRound4(t *testing.T) {
	const (
		lib     = "mod prelude;\nfn g() { crate::prelude::foo::Regex::new(); }\n"
		cfgMod  = "#[cfg(feature = \"local\")]\npub mod foo {\n    pub struct Regex;\n    impl Regex {\n        pub fn new() {}\n    }\n}\n"
		macroRs = "macro_rules! reexport {\n    () => {\n        pub extern crate regex as foo;\n    };\n}\n"
	)
	walkUnknown := []string{"edge L1 import src/prelude.rs@", "edge L2 import src/prelude.rs@", "unknown L2 unsupported-construct"}
	shape := func(name, prelude string, complete bool, want []string) rustShape {
		return rustShape{name, map[string]string{"Cargo.toml": regexManifest, "Cargo.lock": rustLockRegex,
			"src/lib.rs": lib, "src/prelude.rs": prelude}, "src/lib.rs", complete, want}
	}
	runRustShapes(t, []rustShape{
		shape("cfg-gated mod beside a cfg-gated extern crate (R4-1)",
			cfgMod+"#[cfg(not(feature = \"local\"))]\npub extern crate regex as foo;\n", false, walkUnknown),
		shape("cfg-gated mod beside a cfg-gated use (R4-1)",
			cfgMod+"#[cfg(not(feature = \"local\"))]\npub use regex as foo;\n", false, walkUnknown),
		shape("a declared mod beside any glob reads unknown (R4-1, no glob exemption)",
			cfgMod+"pub use regex::*;\n", false, walkUnknown),
		shape("a lone cfg-gated mod stays complete (R4-1 control)",
			cfgMod, true, []string{"edge L1 import src/prelude.rs@", "edge L2 import src/prelude.rs@"}),
		shape("item-level m!(); in the walked scope (R4-2)",
			macroRs+"reexport!();\n", false, walkUnknown),
		shape("item-level m! { } in the walked scope (R4-2)",
			macroRs+"reexport! {}\n", false, walkUnknown),
		shape("an unlisted attribute in the walked scope (R4b)",
			"#[go]\npub fn h() {}\n", false, walkUnknown),
		shape("an unlisted derive in the walked scope (R4b)",
			"#[derive(Reexport)]\npub struct S;\n", false, walkUnknown),
		shape("a cfg-gated mod beside an unlisted attribute (R4b)",
			cfgMod+"#[go]\npub fn h() {}\n", false, walkUnknown),
		shape("a listed attribute in the walked scope stays complete (R4b control)",
			"#[inline]\npub fn h() {}\n", true, []string{"edge L1 import src/prelude.rs@", "edge L2 import src/prelude.rs@"}),
		shape("a listed derive in the walked scope stays complete (R4b control)",
			"#[derive(Debug)]\npub struct S;\n", true, []string{"edge L1 import src/prelude.rs@", "edge L2 import src/prelude.rs@"}),
	})
}
