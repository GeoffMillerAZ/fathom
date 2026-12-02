package extractor

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// factsFor runs the door read of the Go extractor and returns its facts by
// node name.
func factsFor(t *testing.T, src string) map[string]NodeFingerprint {
	t.Helper()
	nodes, lines, facts, why, err := NewGoExtractor().ExtractFingerprints("svc", "a.go", []byte(src))
	if err != nil || why != "" {
		t.Fatalf("extract: %v %q", err, why)
	}
	if len(facts) != len(nodes) || len(lines) != len(nodes) {
		t.Fatalf("sidecars %d facts, %d lines for %d nodes", len(facts), len(lines), len(nodes))
	}
	out := map[string]NodeFingerprint{}
	for i, n := range nodes {
		if _, dup := out[n.Name]; dup {
			t.Fatalf("duplicate node name %s in test source", n.Name)
		}
		out[n.Name] = facts[i]
	}
	return out
}

func TestGoFingerprintValueFormat(t *testing.T) {
	f := factsFor(t, "package p\n\nfunc F(a int) int { return a + 1 }\n")["F"]
	for _, v := range []string{f.Body, f.Signature} {
		if !strings.HasPrefix(v, "v1:sha256:") || len(v) != len("v1:sha256:")+64 || strings.ToLower(v) != v {
			t.Fatalf("value %q is not v1:sha256:<64 lowercase hex>", v)
		}
	}
	// The body stream is { return IDENT(a) + INT(1) } with the separator
	// before } dropped; recompute it by the note's encoding.
	want := encodeForTest([][2]string{{"{", ""}, {"return", "return"}, {"IDENT", "a"}, {"+", ""}, {"INT", "1"}, {"}", ""}})
	if f.Body != want {
		t.Fatalf("body %s, want %s", f.Body, want)
	}
	sig := encodeForTest([][2]string{{"func", "func"}, {"IDENT", "F"}, {"(", ""}, {"IDENT", "a"}, {"IDENT", "int"}, {")", ""}, {"IDENT", "int"}})
	if f.Signature != sig {
		t.Fatalf("signature %s, want %s", f.Signature, sig)
	}
	if f.Node == nil || f.Node.StartByte != len("package p\n\n") || f.Node.Line != 3 || f.Withheld != "" {
		t.Fatalf("node %+v withheld %q", f.Node, f.Withheld)
	}
}

func encodeForTest(toks [][2]string) string {
	var buf bytes.Buffer
	var n [binary.MaxVarintLen64]byte
	for _, tk := range toks {
		buf.Write(n[:binary.PutUvarint(n[:], uint64(len(tk[0])))])
		buf.WriteString(tk[0])
		buf.Write(n[:binary.PutUvarint(n[:], uint64(len(tk[1])))])
		buf.WriteString(tk[1])
	}
	sum := sha256.Sum256(buf.Bytes())
	return "v1:sha256:" + hex.EncodeToString(sum[:])
}

func TestGoFingerprintShapes(t *testing.T) {
	src := `package p

type T[K comparable] struct {
	A, B int
	Embedded
}

type Alias = map[string]int

func (t *T[K]) M() {}

func External(x int) int

var One = 1

var Typed int

var X, Y = 1, 2

const (
	C0 = iota
	C1
)
`
	f := factsFor(t, src)
	if f["T"].Body == "" || f["T"].Signature == "" {
		t.Errorf("type T: %+v", f["T"])
	}
	if f["Alias"].Body == "" || f["Alias"].Signature == "" {
		t.Errorf("alias: %+v", f["Alias"])
	}
	if f["T.M"].Body == "" || f["T.M"].Signature == "" {
		t.Errorf("method: %+v", f["T.M"])
	}
	if e := f["External"]; e.Body != "" || e.Signature == "" || e.Withheld != "" {
		t.Errorf("a func with no body has a signature and no body: %+v", e)
	}
	if o := f["One"]; o.Body == "" || o.Signature == "" {
		t.Errorf("var with value: %+v", o)
	}
	if ty := f["Typed"]; ty.Body != "" || ty.Signature == "" || ty.Withheld != "" {
		t.Errorf("var with no value: %+v", ty)
	}
	if c := f["C0"]; c.Body == "" || c.Signature == "" {
		t.Errorf("const with value: %+v", c)
	}
	for name, why := range map[string]string{
		"T.A": WithheldField, "T.B": WithheldField, "T.Embedded": WithheldField,
		"X": WithheldSharedSpec, "Y": WithheldSharedSpec, "C1": WithheldImplicitRepeat,
	} {
		g := f[name]
		if g.Body != "" || g.Signature != "" || g.Withheld != why {
			t.Errorf("%s: got %+v, want withheld %q", name, g, why)
		}
	}
	// The const's signature runs from its name to its first value, = included;
	// its body is the value.
	if want := encodeForTest([][2]string{{"IDENT", "C0"}, {"=", ""}}); f["C0"].Signature != want {
		t.Errorf("const signature %s, want %s", f["C0"].Signature, want)
	}
	if want := encodeForTest([][2]string{{"IDENT", "iota"}}); f["C0"].Body != want {
		t.Errorf("const body %s, want %s", f["C0"].Body, want)
	}
	// An alias signature runs from the name through =.
	if want := encodeForTest([][2]string{{"IDENT", "Alias"}, {"=", ""}}); f["Alias"].Signature != want {
		t.Errorf("alias signature %s, want %s", f["Alias"].Signature, want)
	}
	// A generic type's signature carries its type parameters.
	if want := encodeForTest([][2]string{{"IDENT", "T"}, {"[", ""}, {"IDENT", "K"}, {"IDENT", "comparable"}, {"]", ""}}); f["T"].Signature != want {
		t.Errorf("type signature %s, want %s", f["T"].Signature, want)
	}
}

func TestGoFingerprintNormalization(t *testing.T) {
	base := "package p\n\nfunc F() int {\n\tx := 0x10\n\treturn x\n}\n"
	cases := []struct {
		name  string
		src   string
		equal bool
	}{
		{"reindent", "package p\n\nfunc F() int {\n    x  :=   0x10\n        return x\n}\n", true},
		{"block comment", "package p\n\nfunc F() int {\n\tx := /* c */ 0x10\n\treturn /* d */ x\n}\n", true},
		{"line comment", "package p\n\nfunc F() int {\n\tx := 0x10 // c\n\treturn x\n}\n", true},
		{"explicit semicolons", "package p\n\nfunc F() int { x := 0x10; return x }\n", true},
		{"literal spelling", "package p\n\nfunc F() int {\n\tx := 16\n\treturn x\n}\n", false},
		{"local rename", "package p\n\nfunc F() int {\n\ty := 0x10\n\treturn y\n}\n", false},
	}
	want := factsFor(t, base)["F"].Body
	for _, c := range cases {
		got := factsFor(t, c.src)["F"].Body
		if (got == want) != c.equal {
			t.Errorf("%s: equal=%v, want %v", c.name, got == want, c.equal)
		}
	}
}

// B4: two declarations on one line; editing one keeps the other's values.
func TestGoFingerprintTwoDeclarationsOnOneLine(t *testing.T) {
	a := factsFor(t, "package p\n\nfunc A() int { return 1 }; func B() int { return 2 }\n")
	b := factsFor(t, "package p\n\nfunc A() int { return 1 }; func B() int { return 3 }\n")
	if a["A"].Body != b["A"].Body || a["A"].Signature != b["A"].Signature {
		t.Fatalf("A changed: %+v vs %+v", a["A"], b["A"])
	}
	if a["B"].Body == b["B"].Body {
		t.Fatalf("edited body B kept its value")
	}
	if a["B"].Signature != b["B"].Signature {
		t.Fatalf("B's signature changed with its body")
	}
}

// B5: //line directives move reported lines, never values or node offsets.
func TestGoFingerprintIgnoresLineDirectives(t *testing.T) {
	plain := "package p\n\nfunc F() int {\n\treturn 1\n}\n"
	lined := "package p\n\n//line other.go:900\nfunc F() int {\n\treturn 1\n}\n"
	a, b := factsFor(t, plain)["F"], factsFor(t, lined)["F"]
	if a.Body != b.Body || a.Signature != b.Signature {
		t.Fatalf("values moved under //line")
	}
	if b.Node == nil || b.Node.Line != 4 {
		t.Fatalf("node line %+v, want raw line 4", b.Node)
	}
}

// B1: the encoding is prefix-free and deterministic.
func TestGoFingerprintEncodingIsPrefixFree(t *testing.T) {
	// Unprefixed concatenation would make these pairs collide.
	pairs := 0
	for i := 1; pairs < 200; i++ {
		s := strings.Repeat("a", i)
		a := encodeTokens([]goToken{{"IDENT", s}, {"IDENT", "b"}})
		b := encodeTokens([]goToken{{"IDENT", s + "b"}})
		c := encodeTokens([]goToken{{"IDENT" + s, ""}})
		d := encodeTokens([]goToken{{"IDENT", ""}, {s, ""}})
		if a == b || c == d {
			t.Fatalf("collision at %d", i)
		}
		pairs += 2
	}
	rng := rand.New(rand.NewSource(54))
	seen := map[string]string{}
	for i := 0; i < 2000; i++ {
		var toks []goToken
		for j := rng.Intn(6); j >= 0; j-- {
			toks = append(toks, goToken{fmt.Sprint("K", rng.Intn(3)), fmt.Sprint(rng.Intn(5))})
		}
		key := fmt.Sprint(toks)
		v := encodeTokens(toks)
		if prev, ok := seen[v]; ok && prev != key {
			t.Fatalf("collision between %s and %s", prev, key)
		}
		seen[v] = key
	}
}
