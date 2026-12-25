package lang_test

import (
	"context"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func pythonFingerprintSymbols(t *testing.T, reader *lang.Reader, path, src string) map[string]lang.Symbol {
	t.Helper()
	res, err := reader.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]lang.Symbol, len(res.Symbols))
	for _, s := range res.Symbols {
		out[s.Name] = s
	}
	return out
}

func TestPythonFingerprintsThroughTheDoor(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	inner := "async def f(x):\n    \"doc\"\n    return f\"{x = }\""
	src := "from __future__ import annotations\n\n@decorate(1)\n" + inner +
		" # tail\n\nclass C:\n    field: int = 1\n    def m(self):\n        return 2\n\nvalue: int = (1)\nx = y = 1\n"
	by := pythonFingerprintSymbols(t, reader, "source.py", src)
	for _, name := range []string{"f", "C", "C.m", "value"} {
		f := by[name]
		for _, value := range []string{f.BodyFingerprint, f.SignatureFingerprint, f.ContextFingerprint} {
			if !strings.HasPrefix(value, "v1:sha256:") || len(value) != len("v1:sha256:")+64 {
				t.Errorf("%s: missing fingerprint: %+v", name, f)
			}
		}
	}
	if f := by["f"]; f.Node == nil || src[f.Node.StartByte:f.Node.EndByte] != "@decorate(1)\n"+inner {
		t.Errorf("f must cover its decorator and def only: %+v", f.Node)
	}
	if f := by["value"]; f.Node == nil || src[f.Node.StartByte:f.Node.EndByte] != "value: int = (1)" {
		t.Errorf("assignment range: %+v", f.Node)
	}
	for _, name := range []string{"<module>", "field", "x", "y"} {
		s, ok := by[name]
		if !ok {
			continue // these shapes have no fingerprint when the incumbent emits them
		}
		if s.Node != nil || s.BodyFingerprint != "" || s.SignatureFingerprint != "" || s.ContextFingerprint != "" || s.FingerprintWithheld == "" {
			t.Errorf("%s: expected a withheld fact: %+v", name, s)
		}
	}
}

func TestPythonFingerprintRegionsAndContext(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	src := "from __future__ import annotations\n@a(1)\n@b\ndef f(x):\n    a = f\"{x = }\"  # type: str\n    return a\n"
	base := pythonFingerprintSymbols(t, reader, "source.py", src)["f"]
	cases := []struct {
		name, old, new           string
		signature, body, context bool
	}{
		{"layout", "    return a", "    return  a", false, false, false},
		{"type-comment", "# type: str", "# type: object", false, false, false},
		{"move", "@a(1)", "\n\n@a(1)", false, false, false},
		{"decorator-value", "@a(1)", "@a(2)", false, false, true},
		{"decorator-order", "@a(1)\n@b", "@b\n@a(1)", false, false, true},
		{"decorator-remove", "@a(1)\n", "", false, false, true},
		{"decorator-add", "@a(1)", "@other\n@a(1)", false, false, true},
		{"future", "import annotations", "import generator_stop", false, false, true},
		{"signature", "def f(x)", "def f(x, y=0)", true, false, false},
		{"f-string", "{x = }", "{x =}", false, true, false},
		{"docstring", "    a = f", "    \"doc\"\n    a = f", false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := pythonFingerprintSymbols(t, reader, "source.py", strings.Replace(src, tc.old, tc.new, 1))["f"]
			if base.Node == nil || s.Node == nil || s.SignatureFingerprint == "" || s.BodyFingerprint == "" || s.ContextFingerprint == "" {
				t.Fatalf("fingerprints absent: %+v", s)
			}
			if (base.SignatureFingerprint != s.SignatureFingerprint) != tc.signature ||
				(base.BodyFingerprint != s.BodyFingerprint) != tc.body ||
				(base.ContextFingerprint != s.ContextFingerprint) != tc.context {
				t.Errorf("unexpected regional comparison: base %+v, changed %+v", base, s)
			}
		})
	}
}

func TestPythonFingerprintEnclosingClassAndFuturePrefix(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	method := "    def f(self):\n        return self.__name, super()\n"
	a := pythonFingerprintSymbols(t, reader, "source.py", "class A:\n"+method)["A.f"]
	b := pythonFingerprintSymbols(t, reader, "source.py", "class B:\n"+method)["B.f"]
	if a.ContextFingerprint == "" || b.ContextFingerprint == "" ||
		a.ContextFingerprint == b.ContextFingerprint ||
		a.SignatureFingerprint != b.SignatureFingerprint || a.BodyFingerprint != b.BodyFingerprint {
		t.Fatalf("enclosing class must change only context: %+v / %+v", a, b)
	}
	def := "\ndef f():\n    return 1\n    # A comment in the suite after its final statement.\n"
	for _, c := range []struct {
		name, prefix string
		context      bool
	}{
		{"initial-future", "from __future__ import annotations\n", true},
		{"docstring-before", "(\"the doc\" \"string\")\nfrom __future__ import annotations\n", true},
		{"nonleading-future", "x = 1\nfrom __future__ import annotations\n", false},
		{"nested-future", "if True:\n    from __future__ import annotations\n", false},
		{"docstring-after-future", "from __future__ import annotations\n\"other\"\nfrom __future__ import division\n", false},
		{"nonstring-expression", "(\"f\")(\"decoy\")\nfrom __future__ import annotations\n", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			src := c.prefix + def
			f := pythonFingerprintSymbols(t, reader, "source.py", src)["f"]
			if f.Node == nil || src[f.Node.StartByte:f.Node.EndByte] != "def f():\n    return 1" ||
				f.BodyFingerprint == "" || f.SignatureFingerprint == "" || (f.ContextFingerprint != "") != c.context {
				t.Fatalf("unexpected span or context: %+v", f)
			}
		})
	}
}

func TestPythonFingerprintFStringInteriorIsAuthored(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	src := "def f(x):\n    return f'''{x # first\n    }'''\n"
	a := pythonFingerprintSymbols(t, reader, "source.py", src)["f"]
	b := pythonFingerprintSymbols(t, reader, "source.py", strings.Replace(src, "# first", "# second", 1))["f"]
	if a.BodyFingerprint == "" || b.BodyFingerprint == "" || a.BodyFingerprint == b.BodyFingerprint ||
		a.SignatureFingerprint != b.SignatureFingerprint || a.ContextFingerprint != b.ContextFingerprint {
		t.Fatalf("an f-string interior comment must change only body: %+v / %+v", a, b)
	}
}

func TestPythonFingerprintPhysicalLineEndings(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	for _, tc := range []struct {
		name                                string
		before, afterHeader, afterStatement string
	}{
		{"LF", "\n", "\n", "\n"},
		{"CRLF", "\r\n", "\r\n", "\r\n"},
		{"bare CR", "\r", "\r", "\r"},
		{"mixed", "\r", "\r\n", "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := "x = 0" + tc.before
			const statement = "    return 'café'"
			inner := "def f():" + tc.afterHeader + statement
			src := prefix + inner + tc.afterStatement + "# after"
			f := pythonFingerprintSymbols(t, reader, "endings.py", src)["f"]
			if f.Node == nil {
				t.Fatal("Python fingerprint has no node")
			}
			want := lang.SourceRange{
				StartByte: len(prefix), EndByte: len(prefix) + len(inner),
				Line: 2, Col: 1, EndLine: 3, EndCol: uint64(len(statement) + 1),
			}
			if *f.Node != want {
				t.Errorf("node range = %+v, want %+v", *f.Node, want)
			}
		})
	}
}

func TestPythonFingerprintExplicitContinuation(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	const sentinel = "def sentinel():\n    return 0"
	const prefix = sentinel + "\n"
	const after = "\n\n" + sentinel + "\n"
	const continuation = "\\\n    "

	for _, tc := range []struct {
		name, continued, joined, target string
	}{
		{"string", "value = " + continuation + "'text'" + after, "value = 'text'" + after, "value"},
		{"number", "value = " + continuation + "42" + after, "value = 42" + after, "value"},
		{"name", "value = " + continuation + "other" + after, "value = other" + after, "value"},
		{"f-string", "value = " + continuation + "f'{other}'" + after, "value = f'{other}'" + after, "value"},
		{"bytes", "value = " + continuation + "b'text'" + after, "value = b'text'" + after, "value"},
		{"parentheses", "value = (" + continuation + "'text')" + after, "value = ('text')" + after, "value"},
		{"crlf", strings.ReplaceAll("value = "+continuation+"'text'"+after, "\n", "\r\n"), strings.ReplaceAll("value = 'text'"+after, "\n", "\r\n"), "value"},
		{"decorator", "@decorate(" + continuation + "'text')\n" + prefix, "@decorate('text')\n" + prefix, "sentinel"},
		{"last-line", prefix + "value = " + continuation + "'text'", prefix + "value = 'text'", "value"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := pythonFingerprintSymbols(t, reader, "source.py", tc.continued)
			joined := pythonFingerprintSymbols(t, reader, "source.py", tc.joined)
			for _, name := range []string{"sentinel", tc.target} {
				got, want := before[name], joined[name]
				if got.Node == nil || got.FingerprintWithheld != "" || got.SignatureFingerprint == "" ||
					got.BodyFingerprint == "" || got.ContextFingerprint == "" {
					t.Fatalf("%s lost its exact fact: %+v", name, got)
				}
				if got.SignatureFingerprint != want.SignatureFingerprint ||
					got.BodyFingerprint != want.BodyFingerprint || got.ContextFingerprint != want.ContextFingerprint {
					t.Errorf("%s continuation changed its regions: %+v / %+v", name, got, want)
				}
			}
			f := before["sentinel"]
			span := strings.ReplaceAll(tc.continued[f.Node.StartByte:f.Node.EndByte], "\r\n", "\n")
			want := sentinel
			if tc.name == "decorator" { // the node starts at the decorator
				want = strings.ReplaceAll(tc.continued, "\r\n", "\n")[:len(span)-len(sentinel)] + sentinel
			}
			if span != want || !strings.HasSuffix(span, sentinel) {
				t.Errorf("sentinel span = %q, want %q", span, want)
			}
		})
	}
}

func TestPythonFingerprintBackslashInsideStringOrComment(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()

	const plain = "def f():\n    return 'text'\n"
	base := pythonFingerprintSymbols(t, reader, "source.py", plain)["f"]
	comment := pythonFingerprintSymbols(t, reader, "source.py", "def f():\n    # comment \\\n    return 'text'\n")["f"]
	literal := pythonFingerprintSymbols(t, reader, "source.py", "def f():\n    return 'te\\\nxt'\n")["f"]
	if base.Node == nil || comment.Node == nil || literal.Node == nil ||
		base.BodyFingerprint == "" || literal.BodyFingerprint == "" ||
		base.BodyFingerprint != comment.BodyFingerprint || base.BodyFingerprint == literal.BodyFingerprint ||
		base.SignatureFingerprint != comment.SignatureFingerprint || base.SignatureFingerprint != literal.SignatureFingerprint ||
		base.ContextFingerprint != comment.ContextFingerprint || base.ContextFingerprint != literal.ContextFingerprint {
		t.Fatalf("backslash handling changed a comment or lost the authored string bytes: %+v / %+v / %+v", base, comment, literal)
	}
}
