package extractor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func bashPrint(t *testing.T, e *TSExtractor, src string) NodeFingerprint {
	t.Helper()
	nodes, out, _, err := e.ExtractDoor("s", "d/f.sh", []byte(src), DoorWant{Fingerprints: true})
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range nodes {
		if n.Kind == "BashFunction" && n.Name == "f" {
			return out.Fingerprints[i]
		}
	}
	t.Fatalf("no function f in %q", src)
	return NodeFingerprint{}
}

// The pairs carry what "declare -f" printed, recorded by
// calibration/oracles/lang-library/bash-fingerprint/record.py. Functions bash
// prints differently never share a fingerprint. Every pair it prints the same
// here is layout only, so those must share one.
func TestBashFingerprintAgreesWithBash(t *testing.T) {
	replayBashPairs(t, filepath.Join("testdata", "bash-fingerprint", "pairs.json"))
}

// replayBashPairs fingerprints both sides of each recorded pair and returns the
// pair names.
func replayBashPairs(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var pairs []struct {
		Name, A, B string
		Identical  bool `json:"bash_identical"`
		Withheld   bool `json:"withheld"`
	}
	if err := json.Unmarshal(data, &pairs); err != nil || len(pairs) == 0 {
		t.Fatalf("pairs: %d, %v", len(pairs), err)
	}
	e, err := NewTSExtractor("bash")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, pair := range pairs {
		names = append(names, pair.Name)
		t.Run(pair.Name, func(t *testing.T) {
			a, b := bashPrint(t, e, pair.A), bashPrint(t, e, pair.B)
			if withheld := a.Body == "" || b.Body == ""; withheld || pair.Withheld {
				if withheld != pair.Withheld {
					t.Fatalf("withheld=%v (%q %q), expected %v", withheld, a.Withheld, b.Withheld, pair.Withheld)
				}
				return
			}
			same := a.Body == b.Body && a.Signature == b.Signature
			if same != pair.Identical {
				t.Fatalf("fingerprints same=%v, bash identical=%v", same, pair.Identical)
			}
		})
	}
	return names
}

func TestBashFingerprintWithholds(t *testing.T) {
	e, err := NewTSExtractor("bash")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, src, why string }{
		{"syntax error", "f() { a; }\nif\n", WithheldNoExactNode},
		{"carriage return", "f() {\r\n a\r\n}\r\n", WithheldNoExactNode},
		{"extended pattern", "f() { ls @(a|b); }\n", ""},
		{"case in quoted substitution", "f() { echo \"$(case x in x) echo;; esac)\"; }\n", WithheldUnreadShell},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fp := bashPrint(t, e, tc.src)
			if fp.Body != "" || fp.Signature != "" || tc.why != "" && fp.Withheld != tc.why {
				t.Fatalf("got body %q withheld %q", fp.Body, fp.Withheld)
			}
		})
	}
}

func TestScanBashTokensRefusesOpenHeredoc(t *testing.T) {
	for _, src := range []string{"f() { cat <<E; }", "f() {\n cat <<E\nx\n}", "f() {\n cat <<$x\n$x\n}"} {
		if _, ok := scanBashTokens([]byte(src)); ok {
			t.Errorf("read %q", src)
		}
	}
}

func TestBashTokensBareBraceInAnExpansion(t *testing.T) {
	if _, ok := scanBashTokens([]byte("f() {\n echo ${x:-{} # } \"\n echo \"a b\" # \"\n}")); ok {
		t.Error("a bare brace inside an expansion was followed")
	}
	if _, ok := scanBashTokens([]byte("f() { echo ${a:-${b}} ; }")); !ok {
		t.Error("a nested expansion was not followed")
	}
}

func TestBashFingerprintReadsArrayLineBreaksAsLayout(t *testing.T) {
	e, err := NewTSExtractor("bash")
	if err != nil {
		t.Fatal(err)
	}
	one := bashPrint(t, e, "f() { a=(x y); b+=($(g) z); }\n")
	wrapped := bashPrint(t, e, "f() {\n  a=(\n    x # first\n    y\n  )\n  b+=(\n    $(g)\n    z\n  )\n}\n")
	if one.Body == "" || one.Body != wrapped.Body {
		t.Errorf("reflowed array: %q %q", one.Body, wrapped.Body)
	}
	const block = "f() {\n case $1 in x) g;; esac\n a=(%s)\n b=$(\n case $1 in x) g;; esac\n )\n}\n"
	one = bashPrint(t, e, fmt.Sprintf(block, "x y"))
	wrapped = bashPrint(t, e, fmt.Sprintf(block, "\n x\n y\n "))
	if one.Body == "" || one.Body != wrapped.Body {
		t.Errorf("reflowed array after a case: %q %q %q", one.Body, wrapped.Body, wrapped.Withheld)
	}
	for _, pair := range [][2]string{
		{"f() { a=($(g h)); }\n", "f() { a=($(g\n h)); }\n"},
		{"f() { a=(<(g h)); }\n", "f() { a=(<(g\n h)); }\n"},
		{"f() { (g h); }\n", "f() { (g\n h); }\n"},
		{"f() { a=(x); g h; }\n", "f() { a=(x); g\n h; }\n"},
	} {
		x, y := bashPrint(t, e, pair[0]), bashPrint(t, e, pair[1])
		if x.Body != "" && x.Body == y.Body {
			t.Errorf("a command separator read as layout: %q", pair[1])
		}
	}
}

func TestShellSignatureHoldsNoComment(t *testing.T) {
	for _, c := range []struct{ dialect, path, src, want string }{
		{"bash", "a.sh", "f() # token=abc123\n{ :; }\n", "f()"},
		{"python", "a.py", "def f(a,  # token=abc123\n      b):  # token=abc123\n    pass\n", "def f(a, b):"},
		{"typescript", "a.ts", "function f(a /* token=abc123 */, b) // token=abc123\n{ }\n", "function f(a , b)"},
		{"rust", "a.rs", "fn f(a: u8) // token=abc123\n/* token=abc123 */ {}\n", "fn f(a: u8)"},
		{"java", "A.java", "class A { void f(int a /* token=abc123 */) // token=abc123\n{} }\n", "void f(int a )"},
	} {
		e, err := NewTSExtractor(c.dialect)
		if err != nil {
			t.Fatal(err)
		}
		nodes, _, _, err := e.ExtractDoor("s", c.path, []byte(c.src), DoorWant{})
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, n := range nodes {
			if n.Name == "f" || strings.HasSuffix(n.Name, ".f") {
				got = n.Signature
			}
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.dialect, got, c.want)
		}
	}
}
