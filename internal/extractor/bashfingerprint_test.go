package extractor

import (
	"encoding/json"
	"os"
	"path/filepath"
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
	data, err := os.ReadFile(filepath.Join("testdata", "bash-fingerprint", "pairs.json"))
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
	for _, pair := range pairs {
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
