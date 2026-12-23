package lang_test

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// byteFingerprintFixtures is one file per covered dialect. Each holds a symbol
// f whose span holds the number 1.
var byteFingerprintFixtures = []struct{ dialect, path, name, src string }{
	{"java", "A.java", "A.f", "class A {\n  int f() {\n    return 1;\n  }\n}\n"},
	{"rust", "a.rs", "f", "pub fn f() -> i32 {\n    1\n}\n"},
	{"php", "a.php", "f", "<?php\nfunction f() {\n  return 1;\n}\n"},
	{"jenkinsfile", "Jenkinsfile", "f", "def f() {\n  return 1\n}\n"},
}

func TestFingerprintBytesChangesOnSingleTokenMutation(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, tc := range byteFingerprintFixtures {
		base := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, tc.path, tc.src), tc.name)
		if !strings.HasPrefix(base.ByteFingerprint, "byte:sha256:") || base.BodyFingerprint != "" {
			t.Errorf("%s: got %+v", tc.dialect, base)
			continue
		}
		lines := strings.SplitAfter(tc.src, "\n")
		span := strings.TrimSuffix(strings.Join(lines[base.Line-1:base.EndLine], ""), "\n")
		sum := sha256.Sum256([]byte(span))
		if want := "byte:sha256:" + hex.EncodeToString(sum[:]); base.ByteFingerprint != want {
			t.Errorf("%s: %s, want the span digest %s", tc.dialect, base.ByteFingerprint, want)
		}
		for _, to := range []string{"2", "x", "1 + 1"} {
			got := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, tc.path, strings.Replace(tc.src, "1", to, 1)), tc.name)
			if got.ByteFingerprint == "" || got.ByteFingerprint == base.ByteFingerprint {
				t.Errorf("%s: mutation to %q kept %q", tc.dialect, to, got.ByteFingerprint)
			}
		}
		crlf := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, tc.path, strings.ReplaceAll(tc.src, "\n", "\r\n")), tc.name)
		if crlf.ByteFingerprint != base.ByteFingerprint {
			t.Errorf("%s: CRLF changed the value", tc.dialect)
		}
	}
	if lang.FingerprintBytes([]byte("a\r\nb\rc")) != lang.FingerprintBytes([]byte("a\nb\nc")) {
		t.Error("line endings are not normalized")
	}
	if lang.FingerprintBytes([]byte("a b")) == lang.FingerprintBytes([]byte("a  b")) {
		t.Error("spacing was normalized")
	}
}

func TestFingerprintBytesWithheld(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, tc := range []struct{ path, name, src string }{
		{"a.rs", "f", "pub fn f() {\n    let k = \"abc\";\n}\n"},
		{"A.java", "A.f", "class A {\n  void f() {\n    String u = \"https://a:b@example.test/\";\n  }\n}\n"},
		{"a.php", "f", "<?php\nfunction f() {\n  $k = 'abc';\n}\n"},
		{"a.rs", "f", "fn f() {\n    login(\"hunter2\");\n}\n"},
		{"a.rs", "f", "fn f() -> &'static str {\n    return \"hunter2\";\n}\n"},
		{"a.rs", "f", "fn f() {\n    login(r#\"hunter2\"#);\n}\n"},
		{"a.rs", "f", "fn f() {\n    login('h');\n}\n"},
		{"A.java", "A.f", "class A {\n  void f() {\n    login(\"hunter2\");\n  }\n}\n"},
		{"A.java", "A.f", "class A {\n  void f() {\n    login(\\u0022hunter2\\u0022);\n  }\n}\n"},
		{"a.php", "f", "<?php\nfunction f() {\n  login(\"hunter2\");\n}\n"},
		{"a.php", "f", "<?php\nfunction f() {\n  return [\"password\" => \"hunter2\"];\n}\n"},
		{"a.php", "f", "<?php\nfunction f() {\n  define(\"PASSWORD\",\"hunter2\");\n}\n"},
		{"a.php", "f", "<?php\nfunction f() {\n  return <<<EOT\nhunter2\nEOT;\n}\n"},
		{"a.php", "f", "<?php\nfunction f() {\n  ?>hunter2<?php\n}\n"},
		{"Jenkinsfile", "f", "def f() {\n  login('hunter2')\n}\n"},
		{"Jenkinsfile", "f", "def f() {\n  login(/hunter2/)\n}\n"},
		{"Jenkinsfile", "f", "def f() {\n  login($/hunter2/$)\n}\n"},
	} {
		got := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, tc.path, tc.src), tc.name)
		if got.ByteFingerprint != "" || got.FingerprintWithheld != "withheld-scalar" {
			t.Errorf("%s: got %+v", tc.path, got)
		}
	}
	// A lifetime and a comment are no literal.
	for _, tc := range []struct{ path, src string }{
		{"a.rs", "fn f<'a>(x: &'a u8) -> &'a u8 {\n    x // same\n}\n"},
		{"Jenkinsfile", "def f() {\n  // one\n  /* two */\n  return 1\n}\n"},
	} {
		if got := tsFingerprintSymbol(t, tsFingerprintRead(t, reader, tc.path, tc.src), "f"); got.ByteFingerprint == "" {
			t.Errorf("%q: got %+v", tc.src, got)
		}
	}
	// A dialect with a structural tier and a non-code dialect get no byte value.
	for _, tc := range []struct{ path, src string }{
		{"a.go", "package a\n\nfunc f() int { return 1 }\n"},
		{"main.tf", "variable \"f\" {\n  default = 1\n}\n"},
	} {
		for _, s := range tsFingerprintRead(t, reader, tc.path, tc.src) {
			if s.ByteFingerprint != "" {
				t.Errorf("%s: got %+v", tc.path, s)
			}
		}
	}
}
