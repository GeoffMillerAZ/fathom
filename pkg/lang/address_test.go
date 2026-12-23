package lang_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestFormatSymbolAddress(t *testing.T) {
	for _, c := range []struct{ path, key, dis, want string }{
		{"a.go", "p.F", "", "a.go#p.F"},
		{"a#%.go", "k#%", "", "a%23%25.go#k%23%25"},
		{"a.go", "main.init", "0123456789ab.2", "a.go#main.init~0123456789ab.2"},
		{"a.cpp", "Foo::~Foo", "", "a.cpp#Foo::~Foo"},
		// A key that ends like a disambiguator cannot pass for one.
		{"a.yml", "job~1", "", "a.yml#job%7E1"},
		{"a.yml", "job~0123456789ab.2", "", "a.yml#job%7E0123456789ab.2"},
	} {
		if got := lang.FormatSymbolAddress(c.path, c.key, c.dis); got != c.want {
			t.Errorf("FormatSymbolAddress(%q, %q, %q) = %q, want %q", c.path, c.key, c.dis, got, c.want)
		}
	}
}

func addressCorpus(t *testing.T, path, src string) map[string]string {
	t.Helper()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	res, err := r.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	got := lang.SymbolAddresses(path, res.Symbols)
	if len(got) != len(res.Symbols) {
		t.Fatalf("%d addresses for %d symbols", len(got), len(res.Symbols))
	}
	// marker is the declaration's first source line, which names it apart
	// from its twins.
	lines := strings.Split(src, "\n")
	out := map[string]string{}
	for i, s := range res.Symbols {
		out[strings.Join(strings.Fields(lines[s.Line-1]), "")] = got[i]
	}
	if len(slices.Compact(slices.Sorted(slices.Values(got)))) != len(got) {
		t.Fatalf("addresses are not distinct: %q", got)
	}
	return out
}

func TestSymbolAddressUnderMutation(t *testing.T) {
	const base = "package main\n\nfunc init() { a() }\n\nfunc init() { b() }\n\nfunc a() {}\n\nfunc b() {}\n"
	want := addressCorpus(t, "main.go", base)
	first, second := want["funcinit(){a()}"], want["funcinit(){b()}"]
	if !strings.HasPrefix(first, "main.go#main.init~") || !strings.HasSuffix(first, ".1") || !strings.HasSuffix(second, ".2") {
		t.Fatalf("init addresses %q, %q", first, second)
	}
	if a := want["funca(){}"]; !strings.HasPrefix(a, "main.go#main.a~") || strings.Contains(a, ".1") {
		t.Fatalf("a unique key reads its fingerprint and no ordinal: %q", a)
	}
	same := func(name, src string) {
		got := addressCorpus(t, "main.go", src)
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s: %q was %q, now %q", name, k, v, got[k])
			}
		}
	}
	same("formatting", "package main\n\n// c\nfunc init() {   a()   }\n\n\nfunc init() {\tb() }\n\nfunc a() {}\n\nfunc b() {}\n")
	same("unrelated edit", "package main\n\nfunc init() { a() }\n\nfunc init() { b() }\n\nfunc a() {}\n\nfunc b() {}\n\nfunc c(int) { a() }\n")
	// A duplicate in another file is not in this file's symbols.
	addressCorpus(t, "other.go", "package main\n\nfunc init() {}\n\nfunc a() {}\n")
	same("other file", base)

	// A twin of a unique key with another signature changes no address.
	same("twin with another signature", base+"\nfunc a(int) {}\n")

	// A duplicate in the same file renumbers only its own name.
	got := addressCorpus(t, "main.go", "package main\n\nfunc init() { z() }\n"+strings.TrimPrefix(base, "package main\n"))
	for k, v := range want {
		renumbered := strings.Contains(v, "main.init")
		if (got[k] != v) != renumbered {
			t.Errorf("same file duplicate: %q was %q, now %q", k, v, got[k])
		}
	}
}

func TestSymbolAddressBySignature(t *testing.T) {
	syms := []lang.Symbol{
		{Key: "k", Line: 1, SignatureFingerprint: "v1:sha256:" + strings.Repeat("a", 64)},
		{Key: "k", Line: 2, SignatureFingerprint: "v1:sha256:" + strings.Repeat("b", 64)},
		{Key: "k", Line: 4},
		{Key: "k", Line: 3},
		{Key: "", Line: 5},
		{Key: "one", Line: 6},
		{Key: "printed", Line: 7, SignatureFingerprint: "v1:sha256:" + strings.Repeat("c", 64)},
	}
	want := []string{"f#k~aaaaaaaaaaaa", "f#k~bbbbbbbbbbbb", "f#k~2", "f#k~1", "", "f#one", "f#printed~cccccccccccc"}
	if got := lang.SymbolAddresses("f", syms); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
