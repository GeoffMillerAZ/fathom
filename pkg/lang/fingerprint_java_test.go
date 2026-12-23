package lang_test

import (
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const javaFingerprintBase = `package p;

/** Doc. */
public class C {
  private static final int LIMIT = 10, OTHER = 2;
  int[] sizes = {1, 2};
  java.util.List<java.util.List<String>> names;

  public C() { this.sizes = null; }

  @Override
  public String toString() {
    // note
    String s = """
        a  b
        """;
    return s + "x  y" + 'z' + (1 >>> 2) + 0x1e+2;
  }

  abstract static class In {
    abstract void run(int a);
  }
}
`

func TestJavaFingerprintsThroughTheDoor(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) map[string]lang.Symbol {
		return pythonFingerprintSymbols(t, reader, "C.java", src)
	}
	base := read(javaFingerprintBase)
	for _, name := range []string{"C", "C.C", "C.toString", "sizes", "C.In"} {
		s := base[name]
		for _, v := range []string{s.BodyFingerprint, s.SignatureFingerprint, s.ContextFingerprint} {
			if !strings.HasPrefix(v, "v1:sha256:") {
				t.Errorf("%s: missing fingerprint: %+v", name, s)
			}
		}
	}
	for _, name := range []string{"LIMIT", "OTHER"} {
		if s := base[name]; s.BodyFingerprint != "" || s.FingerprintWithheld != "shared-spec" {
			t.Errorf("%s: want shared-spec: %+v", name, s)
		}
	}
	if s := base["C.In.run"]; s.SignatureFingerprint == "" || s.BodyFingerprint != "" {
		t.Errorf("abstract method: signature and no body: %+v", s)
	}
	if s := base["names"]; s.SignatureFingerprint == "" || s.BodyFingerprint != "" {
		t.Errorf("uninitialized field: signature and no body: %+v", s)
	}

	const m = "C.toString"
	cases := []struct {
		name, old, new           string
		body, signature, context bool
	}{
		{"spaces", "return s + ", "return   s\n\t+ ", false, false, false},
		{"comment", "// note", "/* other */", false, false, false},
		{"javadoc", "/** Doc. */", "/** Else. */", false, false, false},
		{"crlf-code", "// note\n", "// note\r\n", false, false, false},
		{"string", `"x  y"`, `"x y"`, true, false, false},
		{"text-block", "a  b", "a b", true, false, false},
		{"char", "'z'", "'w'", true, false, false},
		{"operator", "1 >>> 2", "1 >> 2", true, false, false},
		{"hex-sum", "0x1e+2", "0x1e+3", true, false, false},
		{"annotation", "@Override\n  ", "", false, true, false},
		{"modifier", "public String toString", "protected String toString", false, true, false},
		{"owner", "public class C", "final class C", false, false, true},
		{"deprecated", "@Override", "/** @deprecated */\n  @Override", false, false, true},
	}
	for _, tc := range cases {
		changed := strings.Replace(javaFingerprintBase, tc.old, tc.new, 1)
		if changed == javaFingerprintBase {
			t.Fatalf("%s: no edit", tc.name)
		}
		a, b := base[m], read(changed)[m]
		if got := a.BodyFingerprint != b.BodyFingerprint; got != tc.body {
			t.Errorf("%s: body changed %v", tc.name, got)
		}
		if got := a.SignatureFingerprint != b.SignatureFingerprint; got != tc.signature {
			t.Errorf("%s: signature changed %v", tc.name, got)
		}
		if got := a.ContextFingerprint != b.ContextFingerprint; got != tc.context {
			t.Errorf("%s: context changed %v", tc.name, got)
		}
	}
}

// A file javac would read differently from the authored bytes, or one the
// grammar cannot parse, carries no value.
func TestJavaFingerprintsWithheld(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	const method = "class C { int f() { return 1; } %s }\n"
	for name, extra := range map[string]string{
		"escape-in-code":        `int \u0061;`,
		"escape-ends-comment":   "// \\u000a int hidden;\n",
		"escape-ends-string":    `String s = "\u0022;` + "\";",
		"escape-closes-comment": `/* \u002a/ */`,
		"parse-error":           `int = ;`,
		"unterminated":          `String s = "`,
	} {
		src := strings.Replace(method, "%s", extra, 1)
		s := pythonFingerprintSymbols(t, reader, "C.java", src)["C.f"]
		if s.BodyFingerprint != "" || s.SignatureFingerprint != "" || s.ContextFingerprint != "" {
			t.Errorf("%s: want no value: %+v", name, s)
		}
	}
	// An escape that only spells a character inside a literal or a comment
	// does not change the tokens.
	src := strings.Replace(method, "%s", `String s = "\u00e9"; // \u00e9`+"\n", 1)
	if s := pythonFingerprintSymbols(t, reader, "C.java", src)["C.f"]; s.BodyFingerprint == "" {
		t.Errorf("benign escape withheld the file: %+v", s)
	}
}
