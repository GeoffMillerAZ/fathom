package lang_test

import (
	"strings"
	"testing"
)

const csharpFingerprintSource = `using System;

namespace Shop.Core
{
    [Serializable]
    public class Cart<T> : Base
    {
        private int count;

        public Cart(int start)
        {
            count = start;
        }

        // adds one
        public int Add(int step)
        {
            var label = $"n={count + step}";
            return count + step;
        }

        public string Name => "cart";

        public int Total { get; set; }

        public enum Mode { Off, On }
    }
}
`

func TestCSharpFingerprintRegionsAndContext(t *testing.T) {
	reader := newReader(t)
	read := func(src string) map[string][3]string {
		out := map[string][3]string{}
		for name, s := range pythonFingerprintSymbols(t, reader, "Cart.cs", src) {
			out[name] = [3]string{s.SignatureFingerprint, s.BodyFingerprint, s.ContextFingerprint}
		}
		return out
	}
	base := read(csharpFingerprintSource)
	for _, name := range []string{"Cart", "Cart.Cart", "Add", "Name", "Total", "Mode"} {
		if key := csharpKey(base, name); key == "" || !strings.HasPrefix(base[key][0], "v1:sha256:") {
			t.Fatalf("%s: no fingerprint in %v", name, base)
		}
	}
	add := csharpKey(base, "Add")
	for _, tc := range []struct {
		name, old, new           string
		signature, body, context bool
	}{
		{"layout", "return count + step;", "return  count+step ;", false, false, false},
		{"comment", "// adds one", "/* adds two */", false, false, false},
		{"region", "        // adds one", "        #region add\n        #endregion", false, false, false},
		{"operator", "return count + step;", "return count - step;", false, true, false},
		{"interpolation", `$"n={count + step}"`, `$"n={count+step}"`, false, true, false},
		{"parameter", "Add(int step)", "Add(long step)", true, false, false},
		{"modifier", "public int Add", "internal int Add", true, false, false},
		{"attribute", "        public int Add", "        [Obsolete]\n        public int Add", true, false, false},
		{"using", "using System;", "using System.Linq;", false, false, true},
		{"namespace", "namespace Shop.Core", "namespace Shop.Edge", false, false, true},
		{"owner", "Cart<T> : Base", "Cart<T> : Other", false, false, true},
		{"owner-attribute", "[Serializable]", "[Obsolete]", false, false, true},
		{"nullable", "using System;", "#nullable enable\nusing System;", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := read(strings.Replace(csharpFingerprintSource, tc.old, tc.new, 1))
			b, a := base[add], got[add]
			if a[0] == "" || a[1] == "" || a[2] == "" {
				t.Fatalf("fingerprints absent: %v", got)
			}
			if (b[0] != a[0]) != tc.signature || (b[1] != a[1]) != tc.body || (b[2] != a[2]) != tc.context {
				t.Fatalf("changed signature=%t body=%t context=%t", b[0] != a[0], b[1] != a[1], b[2] != a[2])
			}
		})
	}
}

// csharpKey finds a symbol whether the reader names it bare or Owner.name.
func csharpKey(symbols map[string][3]string, name string) string {
	if _, ok := symbols[name]; ok {
		return name
	}
	for key := range symbols {
		if strings.HasSuffix(key, "."+name) && !strings.Contains(name, ".") {
			return key
		}
	}
	return ""
}

func TestCSharpFingerprintIsWithheldWhereItCannotBeKnown(t *testing.T) {
	reader := newReader(t)
	method := "class C\n{\n    int F()\n    {\n        return 1;\n    }\n}\n"
	for name, src := range map[string]string{
		"conditional":      "#if NET8_0\nusing A;\n#endif\n" + method,
		"bom-conditional":  "\ufeff#if X\n" + method + "#endif\n",
		"nbsp-conditional": "\u00a0#if X\n" + method + "\u00a0#endif\n",
		"directive-inside": strings.Replace(method, "        return 1;", "#nullable disable\n        return 1;", 1),
		"syntax-error":     method + "class {\n",
		"lone-cr":          strings.Replace(method, "return 1;", "return 1; //x\r ;", 1),
		"line-separator":   strings.Replace(method, "return 1;", "return 1; //x\u2028", 1),
		"not-utf8":         method + "// \xff\n",
	} {
		s, ok := pythonFingerprintSymbols(t, reader, "C.cs", src)["F"]
		if !ok {
			s, ok = pythonFingerprintSymbols(t, reader, "C.cs", src)["C.F"]
		}
		if !ok && name != "syntax-error" || s.SignatureFingerprint != "" || s.BodyFingerprint != "" || s.ContextFingerprint != "" || ok && s.FingerprintWithheld != "no-exact-node" {
			t.Errorf("%s: want a withheld fact, got %+v", name, s)
		}
	}
	for name, s := range pythonFingerprintSymbols(t, reader, "F.cs", "class C\n{\n    int a, b;\n    enum E { X }\n}\n") {
		if (s.Kind == "CSharpField" || s.Kind == "CSharpEnumMember") && (s.FingerprintWithheld != "field" || s.BodyFingerprint != "") {
			t.Errorf("%s: a field or enum member carries no fingerprint, got %+v", name, s)
		}
	}
}

// A directive governs what follows it, so where it is written is context, and
// an indentation the compiler reads as white space hides none.
func TestCSharpFingerprintDirectivePosition(t *testing.T) {
	reader := newReader(t)
	const class = "class C\n{\n    string F(string s) { return s; }\n}\n"
	context := func(src string) string {
		symbols := pythonFingerprintSymbols(t, reader, "C.cs", src)
		s, ok := symbols["F"]
		if !ok {
			s, ok = symbols["C.F"]
		}
		if !ok || s.ContextFingerprint == "" {
			t.Fatalf("no context for %q: %v", src, symbols)
		}
		return s.ContextFingerprint
	}
	on, off := "#nullable enable\n", "#nullable disable\n"
	if context(on+class+off) == context(on+off+class) {
		t.Error("a directive moved before the member must change its context")
	}
	if context(on+class) != context(on+class+off) {
		t.Error("a directive after the member does not govern it")
	}
	if context("\u00a0"+on+class) == context(class) {
		t.Error("a directive indented with a no-break space was dropped")
	}
}
