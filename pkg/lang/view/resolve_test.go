package view_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func resolveRead(t *testing.T, rd *lang.Reader, name string, src []byte) lang.Result {
	t.Helper()
	r, err := rd.Extract(context.Background(), lang.File{Path: name, Src: src})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func resolveReader(t *testing.T) *lang.Reader {
	t.Helper()
	rd, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rd.Close() })
	return rd
}

func mustResolve(t *testing.T, address, expected string, r lang.Result) view.Resolution {
	t.Helper()
	got, err := view.ResolveAddress(address, expected, r)
	if err != nil {
		t.Fatalf("%s: %v", address, err)
	}
	if (got.Status == view.ResolveFound) != (got.Symbol != nil) || got.Candidates == nil || got.Address != address {
		t.Fatalf("%s: malformed resolution %+v", address, got)
	}
	return got
}

var resolveSources = map[string]struct{ path, src string }{
	"go":         {"a.go", "package p\n\nfunc F(a int) int { return a }\n\nfunc G() {}\n"},
	"python":     {"a.py", "def f(a):\n    return a\n\n\ndef g():\n    pass\n"},
	"typescript": {"a.ts", "export function f(a: number): number {\n  return a;\n}\n\nexport function g(): void {}\n"},
	"java":       {"A.java", "class A {\n  int f(int a) {\n    return a;\n  }\n\n  void g() {}\n}\n"},
	"rust":       {"a.rs", "fn f(a: i32) -> i32 {\n    a\n}\n\nfn g() {}\n"},
	"javascript": {"a.js", "export function f(a) {\n  return a;\n}\n\nexport function g() {}\n"},
}

func TestResolveAddressDialects(t *testing.T) {
	rd := resolveReader(t)
	proven := map[string]bool{}
	for _, d := range rd.CapabilityMatrix().Dialects {
		for _, c := range d.Capabilities {
			if c.Name == "fingerprint" {
				proven[d.ID] = c.State == "proven"
			}
		}
	}
	bogus := "v1:sha256:" + strings.Repeat("0", 64)
	for dialect, c := range resolveSources {
		r := resolveRead(t, rd, c.path, []byte(c.src))
		if r.Dialect != dialect || len(r.Symbols) < 2 {
			t.Fatalf("%s: dialect %q, %d symbols", dialect, r.Dialect, len(r.Symbols))
		}
		for i, address := range lang.SymbolAddresses(c.path, r.Symbols) {
			got := mustResolve(t, address, "", r)
			if got.Status != view.ResolveFound || got.Symbol.Line != r.Symbols[i].Line || got.Symbol.EndLine != r.Symbols[i].EndLine || got.Symbol.Address != address {
				t.Errorf("%s: %+v", address, got)
			}
			printed := proven[dialect] && r.Symbols[i].SignatureFingerprint != ""
			if (got.Symbol.Fingerprint != "") != printed {
				t.Errorf("%s: fingerprint %q, proven %v", address, got.Symbol.Fingerprint, proven[dialect])
			}
			got = mustResolve(t, address, bogus, r)
			want := view.ResolveStale
			if !printed {
				want = view.ResolveUnread
			}
			if proven[dialect] && (got.Status != want || got.Precondition != view.PreconditionRefused) ||
				!proven[dialect] && (got.Status != view.ResolveFound || got.Precondition != view.PreconditionNotApplied) {
				t.Errorf("%s with another fingerprint: %+v", address, got)
			}
			for name, spoil := range map[string]func(*lang.Result){
				"incomplete": func(r *lang.Result) { r.Incomplete = true },
				"syntax":     func(r *lang.Result) { r.SyntaxErrorCount = 1 },
				"skipped":    func(r *lang.Result) { r.Skipped = "too-large" },
				"dialect":    func(r *lang.Result) { r.Dialect = "ruby" },
				"no symbols": func(r *lang.Result) { r.Incomplete, r.Symbols = true, nil },
			} {
				bad := r
				spoil(&bad)
				if got := mustResolve(t, address, "", bad); got.Status != view.ResolveUnread || got.Reason == "" {
					t.Errorf("%s, %s: %+v", address, name, got)
				}
			}
		}
		if got := mustResolve(t, c.path+"#absent", "", r); got.Status != view.ResolveNotFound {
			t.Errorf("%s: absent key: %+v", dialect, got)
		}
	}
}

func TestResolveAddressRefusals(t *testing.T) {
	print := func(c string) string { return "v1:sha256:" + strings.Repeat(c, 64) }
	sym := func(line int, sig, body string) lang.Symbol {
		s := lang.Symbol{Key: "k", Line: line, EndLine: line}
		if sig != "" {
			s.SignatureFingerprint = print(sig)
		}
		if body != "" {
			s.BodyFingerprint = print(body)
		}
		return s
	}
	a12, b12 := "f#k~"+strings.Repeat("a", 12), "f#k~"+strings.Repeat("b", 12)
	noSpan := sym(1, "a", "1")
	noSpan.EndLine = 0
	for _, c := range []struct {
		name, dialect, address, expected string
		syms                             []lang.Symbol
		status                           view.ResolveStatus
		line                             int
	}{
		{"unique", "go", a12, "", []lang.Symbol{sym(3, "a", "1")}, view.ResolveFound, 3},
		{"bare unique key", "go", "f#k", "", []lang.Symbol{sym(3, "a", "1")}, view.ResolveFound, 3},
		{"bare key of twins", "go", "f#k", "", []lang.Symbol{sym(1, "a", "1"), sym(2, "b", "1")}, view.ResolveAmbiguous, 0},
		{"bare key of mixed twins", "go", "f#k", "", []lang.Symbol{sym(1, "a", "1"), sym(2, "", "")}, view.ResolveAmbiguous, 0},
		{"bare key of mixed twins, unproven", "typescript", "f#k", "", []lang.Symbol{sym(1, "a", "1"), sym(2, "", "")}, view.ResolveAmbiguous, 0},
		{"bare key of mixed twins, one may be equal", "go", "f#k", print("1"), []lang.Symbol{sym(1, "a", "1"), sym(2, "", "")}, view.ResolveAmbiguous, 0},
		{"bare key picked by body", "go", "f#k", print("2"), []lang.Symbol{sym(1, "a", "1"), sym(2, "b", "2")}, view.ResolveFound, 2},
		{"bare key, no twin has the body", "go", "f#k", print("3"), []lang.Symbol{sym(1, "a", "1"), sym(2, "b", "2")}, view.ResolveStale, 0},
		{"other signature", "go", b12, "", []lang.Symbol{sym(1, "a", "1")}, view.ResolveStale, 0},
		{"other signature, unproven", "typescript", b12, "", []lang.Symbol{sym(1, "a", "1")}, view.ResolveNotFound, 0},
		{"signature unknown", "go", b12, "", []lang.Symbol{sym(1, "", "")}, view.ResolveUnread, 0},
		{"signature unknown, unproven", "typescript", b12, "", []lang.Symbol{sym(1, "", "")}, view.ResolveUnread, 0},
		{"twin by signature", "go", b12, "", []lang.Symbol{sym(1, "a", "1"), sym(2, "b", "1")}, view.ResolveFound, 2},
		{"ordinal", "go", a12 + ".1", "", []lang.Symbol{sym(1, "a", "1"), sym(2, "a", "2")}, view.ResolveAmbiguous, 0},
		{"ordinal of one", "go", a12 + ".1", "", []lang.Symbol{sym(1, "a", "1")}, view.ResolveAmbiguous, 0},
		{"new twin", "go", a12, "", []lang.Symbol{sym(1, "a", "1"), sym(2, "a", "2")}, view.ResolveAmbiguous, 0},
		{"ordinal picked by body", "go", a12 + ".1", print("2"), []lang.Symbol{sym(1, "a", "1"), sym(2, "a", "2")}, view.ResolveFound, 2},
		{"equal twins", "go", a12 + ".1", print("1"), []lang.Symbol{sym(1, "a", "1"), sym(2, "a", "1")}, view.ResolveAmbiguous, 0},
		{"no twin has the body", "go", a12 + ".1", print("3"), []lang.Symbol{sym(1, "a", "1"), sym(2, "a", "2")}, view.ResolveStale, 0},
		{"no body", "go", a12, print("a"), []lang.Symbol{sym(1, "a", "")}, view.ResolveFound, 1},
		{"expected, none known", "go", "f#k", print("1"), []lang.Symbol{sym(1, "", "")}, view.ResolveUnread, 0},
		{"plain ordinal", "java", "f#k~2", "", []lang.Symbol{sym(1, "", ""), sym(2, "", "")}, view.ResolveAmbiguous, 0},
		{"span unknown", "go", a12, "", []lang.Symbol{noSpan}, view.ResolveUnread, 0},
	} {
		got := mustResolve(t, c.address, c.expected, lang.Result{Dialect: c.dialect, Symbols: c.syms})
		if got.Status != c.status || c.line != 0 && got.Symbol.Line != c.line {
			t.Errorf("%s: %+v", c.name, got)
		}
		if got.Status == view.ResolveAmbiguous && len(got.Candidates) == 0 {
			t.Errorf("%s: ambiguous with no candidate", c.name)
		}
		slices.Reverse(c.syms)
		if again := mustResolve(t, c.address, c.expected, lang.Result{Dialect: c.dialect, Symbols: c.syms}); again.Status != got.Status {
			t.Errorf("%s: input order changes the status to %s", c.name, again.Status)
		}
	}
	for _, bad := range []string{"", "a.go", "#k", "a.go#", "a#b#c", "a%2.go#k", "a.go#k%7Ex"} {
		if _, err := view.ResolveAddress(bad, "", lang.Result{Dialect: "go"}); err == nil {
			t.Errorf("address %q is accepted", bad)
		}
	}
	if _, err := view.ResolveAddress("a.go#k", "abc", lang.Result{Dialect: "go"}); err == nil {
		t.Error("a malformed fingerprint is accepted")
	}
	for _, c := range []struct{ path, key string }{{"a#%.go", "k#%"}, {"a%23.go", "job~1"}, {"a.go", "Foo::~Foo"}} {
		if got, err := view.AddressPath(lang.FormatSymbolAddress(c.path, c.key, "")); err != nil || got != c.path {
			t.Errorf("AddressPath of %q: %q, %v", c.path, got, err)
		}
	}
}

// resolveTally counts one formatting-only comparison. Same is found at the same address with the same text, Twins
// is refused as ambiguous because the twins have equal fingerprints or none.
type resolveTally struct {
	Files, Unread, Symbols, Same, Twins, Moved, Wrong, Other int
	StaleAsked, StaleRefused                                 int
}

// squeeze is the text of lines first to last with its white space taken out.
func squeeze(src []byte, first, last int) string {
	lines := bytes.Split(src, []byte("\n"))
	return string(bytes.Join(bytes.Fields(bytes.Join(lines[first-1:min(last, len(lines))], []byte("\n"))), nil))
}

// resolveAcross asks for every symbol of before in after. The oracle for the span is the text, which a change of
// white space alone keeps.
func resolveAcross(t *testing.T, rd *lang.Reader, name string, before, after []byte, sum *resolveTally) {
	t.Helper()
	sum.Files++
	old, now := resolveRead(t, rd, name, before), resolveRead(t, rd, name, after)
	if old.Incomplete || now.Incomplete || old.Skipped != "" || now.Skipped != "" || old.SyntaxErrorCount > 0 || now.SyntaxErrorCount > 0 {
		sum.Unread++
		return
	}
	for i, address := range lang.SymbolAddresses(name, old.Symbols) {
		s := old.Symbols[i]
		if address == "" {
			continue
		}
		sum.Symbols++
		expected := s.BodyFingerprint
		if expected == "" {
			expected = s.SignatureFingerprint
		}
		got := mustResolve(t, address, expected, now)
		if got.Status == view.ResolveUnread && got.Reason == "fingerprint-unknown" {
			got = mustResolve(t, address, "", now)
		}
		switch {
		case got.Status == view.ResolveAmbiguous && slices.ContainsFunc(got.Candidates, func(c view.ResolvedSymbol) bool { return c.Address == address }):
			sum.Twins++
		case got.Status != view.ResolveFound:
			sum.Other++
			t.Logf("%s: %s %s", address, got.Status, got.Reason)
		case squeeze(after, got.Symbol.Line, got.Symbol.EndLine) != squeeze(before, s.Line, s.EndLine):
			sum.Wrong++
			t.Logf("%s: wrong span %d-%d", address, got.Symbol.Line, got.Symbol.EndLine)
		case got.Symbol.Address != address:
			sum.Moved++
		default:
			sum.Same++
		}
		if got.Precondition == view.PreconditionHeld {
			sum.StaleAsked++
			if r := mustResolve(t, address, "v1:sha256:"+strings.Repeat("0", 64), now); r.Status == view.ResolveStale && r.Symbol == nil {
				sum.StaleRefused++
			}
		}
	}
}

func (s resolveTally) check(t *testing.T) {
	t.Helper()
	if s.Symbols == 0 || s.Moved+s.Wrong+s.Other != 0 || s.StaleAsked != s.StaleRefused {
		t.Errorf("tally %+v", s)
	}
}

// The recorded pairs are files of this repository before and after a commit that changed white space only.
func TestResolveAddressOnFormattingOnlyHistory(t *testing.T) {
	rd := resolveReader(t)
	dir := filepath.Join("testdata", "resolve-history")
	raw, err := os.ReadFile(filepath.Join(dir, "record.json"))
	if err != nil {
		t.Fatal(err)
	}
	var record []struct{ Commit, Path string }
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatal(err)
	}
	var sum resolveTally
	for _, f := range record {
		base := strings.TrimSuffix(path.Base(f.Path), path.Ext(f.Path))
		var pair [2][]byte
		for i, side := range []string{"old", "new"} {
			if pair[i], err = os.ReadFile(filepath.Join(dir, base+"."+side+".txt")); err != nil {
				t.Fatal(err)
			}
		}
		if bytes.Equal(pair[0], pair[1]) || !bytes.Equal(bytes.Join(bytes.Fields(pair[0]), nil), bytes.Join(bytes.Fields(pair[1]), nil)) {
			t.Fatalf("%s is no change of white space alone", f.Path)
		}
		resolveAcross(t, rd, f.Path, pair[0], pair[1], &sum)
	}
	t.Logf("%+v", sum)
	sum.check(t)
	if sum.Files != 4 || sum.Unread != 0 || sum.Twins != 0 {
		t.Errorf("a recorded symbol did not resolve: %+v", sum)
	}
}

// JSX has no exact-node fingerprint, so a JSX symbol is found by its key and an expected fingerprint is unread.
func TestResolveAddressJSXHasNoFingerprint(t *testing.T) {
	r := resolveRead(t, resolveReader(t), "a.jsx", []byte("export function A() {\n  return <b>x</b>;\n}\n"))
	got := mustResolve(t, "a.jsx#a.A", "", r)
	if got.Status != view.ResolveFound || got.Symbol.Line != 1 || got.Symbol.Fingerprint != "" {
		t.Fatalf("bare: %+v", got)
	}
	got = mustResolve(t, "a.jsx#a.A", "v1:sha256:"+strings.Repeat("0", 64), r)
	if got.Status != view.ResolveUnread || got.Reason != "fingerprint-unknown" || got.Precondition != view.PreconditionRefused {
		t.Fatalf("expected: %+v", got)
	}
}

// The expected fingerprint refuses a JavaScript symbol after a change of its body. As for Go and Python it covers
// the body, so it still holds when the lines around the symbol move.
func TestResolveAddressJavaScriptStale(t *testing.T) {
	rd := resolveReader(t)
	for _, name := range []string{"a.js", "a.mjs", "a.cjs"} {
		resolveScriptStale(t, rd, name)
	}
}

func resolveScriptStale(t *testing.T, rd *lang.Reader, name string) {
	t.Helper()
	read := func(src string) lang.Result { return resolveRead(t, rd, name, []byte(src)) }
	address := name + "#a.f"
	was := read("export function f(a) {\n  return a;\n}\n")
	print := mustResolve(t, address, "", was).Symbol.Fingerprint
	if got := mustResolve(t, address, print, read("\n// moved\nexport function f(a) {\n  return a;\n}\n")); got.Precondition != view.PreconditionHeld {
		t.Fatalf("moved: %+v", got)
	}
	for _, src := range []string{
		"export function f(a) {\n  return a + 1;\n}\n",
		"export function f(a) {\n  return (a);\n}\n",
	} {
		if got := mustResolve(t, address, print, read(src)); got.Status != view.ResolveStale || got.Precondition != view.PreconditionRefused {
			t.Errorf("%q: %+v", src, got)
		}
	}
}
