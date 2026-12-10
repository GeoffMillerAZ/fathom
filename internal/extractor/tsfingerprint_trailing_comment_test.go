package extractor

import (
	"fmt"
	"strings"
	"testing"
)

// T66-R3: the grammar may include same-line trailing comments in a declaration
// node when an automatic semicolon ends a block-bodied construct. Fingerprints
// must stop at the last non-comment token in both TypeScript and JavaScript.
func TestFingerprintNodeEndsBeforeTrailingComment(t *testing.T) {
	typescript := []struct {
		name, src, symbol string
	}{
		{"function", "function f() {}", "f"},
		{"generator", "function* f() {}", "f"},
		{"class", "class C {}", "C"},
		{"abstract class", "abstract class C {}", "C"},
		{"exported function", "export function f() {}", "f"},
		{"default exported function", "export default function f() {}", "f"},
		{"method", "class C { m() {} /*PLACEHOLDER*/\n}", "C.m"},
		{"static block", "class C { static {} }", "C"},
		{"arrow variable", "const f = () => {}", "f"},
		{"type alias", "type T = string", "T"},
		{"namespace function", "namespace N { export function f() {} /*PLACEHOLDER*/\n}", "f"},
	}
	javascript := []struct {
		name, src, symbol string
	}{
		{"function", "function f() {}", "f"},
		{"generator", "function* f() {}", "f"},
		{"class", "class C {}", "C"},
		{"exported function", "export function f() {}", "f"},
		{"default exported function", "export default function f() {}", "f"},
		{"method", "class C { m() {} /*PLACEHOLDER*/\n}", "C.m"},
		{"static block", "class C { static {} }", "C"},
		{"arrow variable", "const f = () => {}", "f"},
	}

	for _, dialect := range []struct {
		id, ext string
		cases   []struct{ name, src, symbol string }
	}{{"typescript", ".ts", typescript}, {"javascript", ".js", javascript}} {
		t.Run(dialect.id, func(t *testing.T) {
			e, err := NewTSExtractor(dialect.id)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			for i, tc := range dialect.cases {
				for _, comment := range []struct{ label, text string }{
					{"line", " // trailing"},
					{"block", " /* trailing */"},
				} {
					t.Run(fmt.Sprintf("%s/%s", tc.name, comment.label), func(t *testing.T) {
						base := tc.src
						if strings.Contains(base, "/*PLACEHOLDER*/") {
							base = strings.Replace(base, "/*PLACEHOLDER*/", comment.text, 1)
						} else {
							base += comment.text
						}
						src := []byte(base + "\n")
						commentAt := strings.Index(base, "// trailing")
						if commentAt < 0 {
							commentAt = strings.Index(base, "/* trailing */")
						}
						wantEnd := len(strings.TrimRight(base[:commentAt], " \t"))
						nodes, out, _, err := e.ExtractDoor("svc", fmt.Sprintf("case-%d%s", i, dialect.ext), src, DoorWant{Fingerprints: true})
						if err != nil {
							t.Fatal(err)
						}
						if len(nodes) != len(out.Fingerprints) {
							t.Fatalf("got %d nodes and %d fingerprints", len(nodes), len(out.Fingerprints))
						}
						found := false
						for j, node := range nodes {
							if node.Name != tc.symbol {
								continue
							}
							found = true
							fp := out.Fingerprints[j]
							if fp.Node == nil {
								t.Fatalf("%s has no exact node: %+v", node.Name, fp)
							}
							if fp.Node.EndByte != wantEnd {
								t.Errorf("%s node end=%d, want last non-comment byte %d (source %q)", node.Name, fp.Node.EndByte, wantEnd, src)
							}
						}
						if !found {
							t.Fatalf("fixture symbol %q not extracted: %v", tc.symbol, symStrings(nodes))
						}
					})
				}
			}
		})
	}
}

func TestFingerprintNodeTrailingCommentControls(t *testing.T) {
	tests := []struct {
		name, dialect, ext, src, symbol string
		wantEnd                         int
		withheld                        string
	}{
		{"next line", "typescript", ".ts", "function f() {}\n// next line", "f", len("function f() {}"), ""},
		{"inside body", "typescript", ".ts", "function f() { /* inside */ }", "f", len("function f() { /* inside */ }"), ""},
		{"semicolon before comment", "typescript", ".ts", "type T = string; // trailing", "T", len("type T = string;"), ""},
		{"decorator boundary", "typescript", ".ts", "@dec /* between */\nfunction f() {}", "f", 0, WithheldNoExactNode},
		{"next line", "javascript", ".js", "function f() {}\n// next line", "f", len("function f() {}"), ""},
		{"inside body", "javascript", ".js", "function f() { /* inside */ }", "f", len("function f() { /* inside */ }"), ""},
	}
	for _, tc := range tests {
		t.Run(tc.dialect+"/"+tc.name, func(t *testing.T) {
			e, err := NewTSExtractor(tc.dialect)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			nodes, out, _, err := e.ExtractDoor("svc", "control"+tc.ext, []byte(tc.src), DoorWant{Fingerprints: true})
			if err != nil {
				t.Fatal(err)
			}
			for i, node := range nodes {
				if node.Name != tc.symbol {
					continue
				}
				if tc.withheld != "" {
					if got := out.Fingerprints[i].Withheld; got != tc.withheld || out.Fingerprints[i].Node != nil {
						t.Errorf("%s fingerprint = %+v, want withheld %q", node.Name, out.Fingerprints[i], tc.withheld)
					}
					return
				}
				if out.Fingerprints[i].Node == nil {
					t.Fatalf("%s has no exact node: %+v", node.Name, out.Fingerprints[i])
				}
				if got := out.Fingerprints[i].Node.EndByte; got != tc.wantEnd {
					t.Errorf("%s node end=%d, want %d", node.Name, got, tc.wantEnd)
				}
				return
			}
			t.Fatalf("fixture symbol %q not extracted: %v", tc.symbol, symStrings(nodes))
		})
	}
}
