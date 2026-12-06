package lang_test

import (
	"encoding/json"
	"regexp"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type contextFact struct {
	context string
	symbol  lang.Symbol
}

func goContextFacts(t *testing.T, r *lang.Reader, src string) map[string]contextFact {
	t.Helper()
	rs, err := r.Extract(t.Context(), lang.File{Path: "p.go", Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	if rs.Dialect != "go" || rs.Incomplete {
		t.Fatalf("could not read Go test document: %+v", rs.Notes)
	}
	out := make(map[string]contextFact)
	for _, s := range rs.Symbols {
		raw, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var wire struct {
			Context string `json:"context"`
		}
		if err := json.Unmarshal(raw, &wire); err != nil {
			t.Fatal(err)
		}
		out[s.Name] = contextFact{wire.Context, s}
	}
	return out
}

func requireContextChange(t *testing.T, a, b contextFact, changed bool) {
	t.Helper()
	value := regexp.MustCompile(`^v1:sha256:[a-f0-9]{64}$`)
	if !value.MatchString(a.context) || !value.MatchString(b.context) {
		t.Fatalf("missing contextual values for %q and %q", a.symbol.Name, b.symbol.Name)
	}
	if (a.context != b.context) != changed {
		t.Errorf("%s context change = %t, want %t", a.symbol.Name, a.context != b.context, changed)
	}
	if a.symbol.SignatureFingerprint != b.symbol.SignatureFingerprint ||
		a.symbol.BodyFingerprint != b.symbol.BodyFingerprint {
		t.Errorf("%s old signature or body value changed", a.symbol.Name)
	}
}

func TestGoFingerprintContextConstAndKind(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	base := goContextFacts(t, r, "package p\nconst (\n A = iota\n B\n C = 7\n)\n")
	inserted := goContextFacts(t, r, "package p\nconst (\n Z = 0\n A = iota\n B\n C = 7\n)\n")
	for _, name := range []string{"A", "B", "C"} {
		requireContextChange(t, base[name], inserted[name], true)
	}
	expr := goContextFacts(t, r, "package p\nconst (\n A = iota + 1\n B\n C = 7\n)\n")
	requireContextChange(t, base["B"], expr["B"], true)
	requireContextChange(t, base["C"], expr["C"], false)
	typed := goContextFacts(t, r, "package p\nconst (\n A int = iota\n B\n)\n")
	requireContextChange(t, base["B"], typed["B"], true)
	if x := base["B"].symbol; x.FingerprintWithheld != "implicit-repeat" || x.Node != nil {
		t.Errorf("implicit repeat changed the original exact-node contract: %+v", x)
	}
	a := goContextFacts(t, r, "package p\nvar X = 1\n")
	b := goContextFacts(t, r, "package p\nconst X = 1\n")
	requireContextChange(t, a["X"], b["X"], true)
}

func TestGoFingerprintContextDirectives(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	t.Run("embed and ordinary comments", func(t *testing.T) {
		input := func(pattern, text string) map[string]contextFact {
			return goContextFacts(t, r, "package p\nimport _ \"embed\"\n// "+text+
				"\n//go:embed "+pattern+"\nvar X string\nvar Y int\n")
		}
		a, b := input("a.txt", "first"), input("b.txt", "first")
		requireContextChange(t, a["X"], b["X"], true)
		requireContextChange(t, a["Y"], b["Y"], false)
		requireContextChange(t, a["X"], input("a.txt", "second")["X"], false)
	})

	t.Run("linkname names its declaration", func(t *testing.T) {
		input := func(target string) map[string]contextFact {
			return goContextFacts(t, r, "package p\nimport _ \"unsafe\"\n//go:linkname X "+target+
				"\nfunc Y() {}\nfunc X() {}\n")
		}
		a, b := input("other.a"), input("other.b")
		requireContextChange(t, a["X"], b["X"], true)
		requireContextChange(t, a["Y"], b["Y"], false)
		inline := goContextFacts(t, r, "package p\nfunc X() {} //go:linkname X other.a\n")
		plain := goContextFacts(t, r, "package p\nfunc X() {}\n")
		requireContextChange(t, inline["X"], plain["X"], false)
	})

	t.Run("file build constraints", func(t *testing.T) {
		input := func(tag string) map[string]contextFact {
			return goContextFacts(t, r, "//go:build "+tag+"\n\npackage p\nfunc X() {}\n")
		}
		requireContextChange(t, input("linux")["X"], input("darwin")["X"], true)
		legacy := func(tag string) map[string]contextFact {
			return goContextFacts(t, r, "// +build "+tag+"\n\npackage p\nfunc X() {}\n")
		}
		requireContextChange(t, legacy("linux")["X"], legacy("darwin")["X"], true)
		ignored := func(tag string) map[string]contextFact {
			return goContextFacts(t, r, "// +build "+tag+"\npackage p\nfunc X() {}\n")
		}
		requireContextChange(t, ignored("linux")["X"], ignored("darwin")["X"], false)
	})

	t.Run("cgo attached preamble", func(t *testing.T) {
		input := func(decl string) map[string]contextFact {
			return goContextFacts(t, r, "package p\n/*"+decl+"*/\nimport \"C\"\nfunc X() {}\n")
		}
		requireContextChange(t, input("int x;")["X"], input("long x;")["X"], true)
	})

	t.Run("ordinary and line comments", func(t *testing.T) {
		a := goContextFacts(t, r, "package p\nfunc X() {}\n")
		b := goContextFacts(t, r, "package p\n\n//line generated.go:400\n// ordinary\nfunc X() {}\n")
		requireContextChange(t, a["X"], b["X"], false)
	})
}

func TestGoFingerprintContextWithheldShapes(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	facts := goContextFacts(t, r, "package p\nconst (\n A, B = 1, 2\n C\n)\n")
	for _, name := range []string{"A", "B", "C"} {
		if got := facts[name]; got.context != "" || got.symbol.FingerprintWithheld == "" {
			t.Errorf("%s lacks an independently identifiable effective expression: %+v", name, got)
		}
	}

	res, err := r.Extract(t.Context(), lang.File{Path: "a.jsx", Src: []byte("function answer() { return 42 }\n")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Symbols) == 0 {
		t.Fatal("JSX control emitted no symbols")
	}
	for _, s := range res.Symbols {
		if s.FingerprintWithheld != "no-exact-node" {
			t.Errorf("JSX control emitted unexpected evidence: %+v", s)
		}
		wire, err := json.Marshal(s)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(wire, &fields); err != nil {
			t.Fatal(err)
		}
		if _, exists := fields["context"]; exists {
			t.Error("JSX control emitted a context field")
		}
	}
}
