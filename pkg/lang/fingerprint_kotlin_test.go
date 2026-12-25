package lang_test

import (
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const kotlinFingerprintBase = `package p

import a.b.C

class Box(val size: Int = 1) {
    fun f(a: Int, s: String): String {
        val x = a
        - 1
        return "v ${x} w" + 'z' // note
    }

    val label: String
        get() = "label"

    abstract fun g(x: List<Int>?)
}
`

func TestKotlinFingerprintNeverEqualAcrossTokenChange(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) map[string]lang.Symbol {
		return pythonFingerprintSymbols(t, reader, "Box.kt", src)
	}
	base := read(kotlinFingerprintBase)
	for _, name := range []string{"Box", "Box.f", "label", "size", "Box.g"} {
		s := base[name]
		if !strings.HasPrefix(s.SignatureFingerprint, "v1:sha256:") || !strings.HasPrefix(s.ContextFingerprint, "v1:sha256:") {
			t.Fatalf("%s: missing fingerprint: %+v", name, s)
		}
	}
	cases := []struct {
		name, of, old, new       string
		body, signature, context bool
	}{
		{"spaces", "Box.f", "val x = a", "val x  =  a", false, false, false},
		{"comment", "Box.f", "// note", "/* other */", false, false, false},
		{"string", "Box.f", `"v ${x} w"`, `"v ${x}  w"`, true, false, false},
		{"template", "Box.f", "${x}", "$x", true, false, false},
		{"char", "Box.f", "'z'", "'w'", true, false, false},
		{"newline", "Box.f", "a\n        - 1", "a - 1", true, false, false},
		{"glued", "Box.g", "List<Int>?", "List<Int> ?", false, true, false},
		{"getter", "label", `get() = "label"`, `get() = "other"`, true, false, false},
		{"default", "size", "= 1", "= 2", false, true, true},
		{"modifier", "Box.f", "fun f", "private fun f", false, true, false},
		{"import", "Box.f", "a.b.C", "a.b.D", false, false, true},
		{"owner", "Box.f", "class Box", "open class Box", false, false, true},
	}
	for _, tc := range cases {
		changed := strings.Replace(kotlinFingerprintBase, tc.old, tc.new, 1)
		if changed == kotlinFingerprintBase {
			t.Fatalf("%s: no edit", tc.name)
		}
		a, b := base[tc.of], read(changed)[tc.of]
		if b.SignatureFingerprint == "" {
			t.Errorf("%s: no value: %+v", tc.name, b)
			continue
		}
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

func TestKotlinFingerprintsWithheld(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for name, tc := range map[string]struct{ src, of, reason string }{
		"parse-error": {"fun f() {}\nval = = (\n", "f", "no-exact-node"},
	} {
		s := pythonFingerprintSymbols(t, reader, "C.kt", tc.src)[tc.of]
		if s.BodyFingerprint != "" || s.SignatureFingerprint != "" || s.ContextFingerprint != "" || s.FingerprintWithheld != tc.reason {
			t.Errorf("%s: want %s and no value: %+v", name, tc.reason, s)
		}
	}
}
