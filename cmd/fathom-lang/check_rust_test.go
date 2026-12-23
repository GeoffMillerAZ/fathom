package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// LX-3r graded Rust's check against rustc's parser. The verdicts below are
// rustc's (`-Z parse-crate-root-only`) on the same hand-written sources.
func TestCheckRustGradedAgainstRustc(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name, src string
		clean     bool
	}{
		{"modern syntax", "pub async fn f<'a, const N: usize>(x: &'a [u8; N]) -> impl Iterator<Item = &'a u8> + 'a {\n    let Some(y) = x.first() else { return x.iter() };\n    let _ = async move { *y }.await;\n    x.iter()\n}\n", true},
		{"macro body is tokens", "macro_rules! m { ($($t:tt)*) => { $($t)* }; }\nm!(=> => ;);\n", true},
		{"missing closer", "fn f() {\n    g(1;\n}\n", false},
		{"doubled operator", "fn f() -> u8 {\n    1 + + 2\n}\n", false},
		{"truncated", "struct S { a: u8, b", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(root, "a.rs"), []byte(tc.src), 0o600); err != nil {
				t.Fatal(err)
			}
			out, errText, code := runCmd(t, "check", "-root", root, "a.rs")
			if code != 0 || errText != "" {
				t.Fatalf("exit %d: %s", code, errText)
			}
			var report struct{ Files []checkFile }
			if err := json.Unmarshal([]byte(out), &report); err != nil {
				t.Fatal(err)
			}
			got := report.Files[0]
			if got.CheckState != "partial" || !got.Checked || got.Clean != tc.clean || got.Advisory == tc.clean {
				t.Fatalf("row: %+v", got)
			}
		})
	}
}
