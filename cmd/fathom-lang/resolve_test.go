package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var _ = registerVerbTest(verbTest{
	Name:   "resolve",
	Recipe: "resolve",
	Cases: map[string]recipeCase{"resolve": {0, "resolve", "json", func(t *testing.T, out, _ string) {
		var d resolveReport
		cookbookDecode(t, "resolve", out, &d)
		// ver/ver.go declares Version on lines 5 to 7.
		if d.Status != view.ResolveFound || d.Symbol == nil || d.Symbol.Line != 5 || d.Symbol.EndLine != 7 {
			t.Errorf("resolve recipe: %s", out)
		}
	}}},
	Schemas: map[string][]verbShape{"resolve": {
		{"Symbol", jsonTags(view.ResolvedSymbol{})},
		{"SourceRange", jsonTags(lang.SourceRange{})},
	}},
	Goldens: []verbGolden{{"resolve", []string{"resolve", "-root", goldenSrc, "fingerprint.py#fingerprint.<module>"}}},
})

// runResolve runs the verb over one file body, checks the document against its schema and the exit against the status.
func runResolve(t *testing.T, root, name, src string, args ...string) resolveReport {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, name), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	out, errw, code := runCmd(t, append([]string{"resolve", "-in-process", "-root", root}, args...)...)
	if err := validator(t, "resolve")([]byte(out)); err != nil {
		t.Fatalf("%v: %v\n%s%s", args, err, out, errw)
	}
	var d resolveReport
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatal(err)
	}
	if (code == 0) != (d.Status == view.ResolveFound) || code > 1 {
		t.Errorf("%v: exit %d with status %s", args, code, d.Status)
	}
	return d
}

// The mutations are those of TestSymbolAddressUnderMutation. The oracle is the text of the span's first line.
func TestResolveMutationCorpus(t *testing.T) {
	const base = "package main\n\nfunc init() { a() }\n\nfunc init() { b() }\n\nfunc a() {}\n\nfunc b() {}\n"
	root := t.TempDir()
	compact := func(line string) string { return strings.Join(strings.Fields(line), "") }
	type asked struct{ address, expect, text string }
	var symbols []asked
	for _, key := range []string{"main.init", "main.a", "main.b"} {
		d := runResolve(t, root, "main.go", base, "main.go#"+key)
		if d.Symbol != nil {
			d.Candidates = []view.ResolvedSymbol{*d.Symbol}
		}
		for _, c := range d.Candidates {
			symbols = append(symbols, asked{c.Address, c.Fingerprint, compact(strings.Split(base, "\n")[c.Line-1])})
		}
	}
	if len(symbols) != 4 {
		t.Fatalf("%d symbols", len(symbols))
	}
	for name, src := range map[string]string{
		"none":                        base,
		"formatting":                  "package main\n\n// c\nfunc init() {   a()   }\n\n\nfunc init() {\tb() }\n\nfunc a() {}\n\nfunc b() {}\n",
		"unrelated edit":              base + "\nfunc c(int) { a() }\n",
		"twin with another signature": base + "\nfunc a(int) {}\n",
		"twin above":                  "package main\n\nfunc init() { z() }\n" + strings.TrimPrefix(base, "package main\n"),
		"first twin removed":          strings.Replace(base, "func init() { a() }\n", "", 1),
	} {
		for _, s := range symbols {
			gone := name == "first twin removed" && s.text == "funcinit(){a()}"
			d := runResolve(t, root, "main.go", src, "-expect", s.expect, s.address)
			switch {
			case gone:
				if d.Status != view.ResolveStale {
					t.Errorf("%s: %s reads %s", name, s.address, d.Status)
				}
			case d.Status != view.ResolveFound || d.Precondition != view.PreconditionHeld:
				t.Errorf("%s: %s reads %s %s", name, s.address, d.Status, d.Reason)
			case compact(strings.Split(src, "\n")[d.Symbol.Line-1]) != s.text:
				t.Errorf("%s: %s: wrong span at line %d", name, s.address, d.Symbol.Line)
			}
			// Without a fingerprint a twin is refused and never guessed.
			d = runResolve(t, root, "main.go", src, s.address)
			if twin := strings.Contains(s.address, "main.init"); twin != (d.Status == view.ResolveAmbiguous) || !twin && d.Status != view.ResolveFound {
				t.Errorf("%s: %s without a fingerprint reads %s", name, s.address, d.Status)
			}
		}
	}
	edited := strings.NewReplacer("{ a() }", "{ a(); a() }", "{ b() }", "{ b(); b() }", "{}", "{ return }").Replace(base)
	for _, s := range symbols {
		if d := runResolve(t, root, "main.go", edited, "-expect", s.expect, s.address); d.Status != view.ResolveStale || d.Precondition != view.PreconditionRefused {
			t.Errorf("an edited %s reads %s", s.address, d.Status)
		}
	}
}

func TestResolveRefusals(t *testing.T) {
	root := t.TempDir()
	for _, c := range []struct {
		name, src, address string
		status             view.ResolveStatus
	}{
		{"a.go", "package p\n\nfunc F() {}\n", "a.go#p.G", view.ResolveNotFound},
		{"a.go", "package p\n\nfunc F() {}\n", "gone.go#p.F", view.ResolveNotFound},
		{"a.go", "package p\n\nfunc F() {}\n\nfunc {\n", "a.go#p.F", view.ResolveUnread},
		{"a.go", "package p\n\nfunc F() {}\n\nfunc {\n", "a.go#p.G", view.ResolveUnread},
		{"a.rb", "def f\nend\n", "a.rb#f", view.ResolveUnread},
		{"A.java", "class A {\n  void f(int a) {}\n  void f(long a) {}\n}\n", "A.java#A.A.f", view.ResolveAmbiguous},
	} {
		if d := runResolve(t, root, c.name, c.src, c.address); d.Status != c.status || d.Symbol != nil {
			t.Errorf("%s in %q: %s %s", c.address, c.src, d.Status, d.Reason)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "d.go"), 0o700); err != nil {
		t.Fatal(err)
	}
	if d := runResolve(t, root, "a.go", "package p\n", "d.go#p.F"); d.Status != view.ResolveUnread {
		t.Errorf("a folder reads %s", d.Status)
	}
	outside := filepath.Join(t.TempDir(), "o.go")
	if err := os.WriteFile(outside, []byte("package p\n\nfunc F() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.go")); err != nil {
		t.Fatal(err)
	}
	if d := runResolve(t, root, "a.go", "package p\n", "link.go#p.F"); d.Status != view.ResolveUnread {
		t.Errorf("a link out of the root reads %s", d.Status)
	}
	for _, args := range [][]string{{}, {"a.go"}, {"a.go#p.F", "a.go#p.G"}, {"../a.go#p.F"}, {"-expect", "abc", "a.go#p.F"}, {"-deadline", "0s", "a.go#p.F"}} {
		if out, _, code := runCmd(t, append([]string{"resolve", "-root", root}, args...)...); code != 2 || out != "" {
			t.Errorf("%v: exit %d: %s", args, code, out)
		}
	}
}

// The supervised read answers as the one in this process does.
func TestResolveSupervised(t *testing.T) {
	args := []string{"-root", goldenSrc, "a.go#a.F"}
	in, _, inCode := runCmd(t, append([]string{"resolve", "-in-process"}, args...)...)
	out, errw, code := runCmd(t, append([]string{"resolve"}, args...)...)
	if out != in || code != inCode || out == "" {
		t.Errorf("exit %d and %d: %s\n%s%s", code, inCode, in, out, errw)
	}
}
