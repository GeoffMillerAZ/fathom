package compose

import (
	"context"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// Twins of one key are separate nodes, seeded by address and not by key.
func TestSymbolAddressNodeIDs(t *testing.T) {
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	src := "def f():\n    pass\n\n\ndef f():\n    pass\n"
	res, err := r.Extract(context.Background(), lang.File{Path: "a.py", Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	b := BuildGraph(Tree{Inventory: []string{"a.py"}, Results: []view.FileResult{{Path: "a.py", Result: res}}},
		Kinds{Order: true}, lang.CapabilityMatrix{})
	ids := map[string]bool{}
	for _, addr := range lang.SymbolAddresses("a.py", res.Symbols) {
		id, err := b.Seed(strings.Replace(addr, "%23", "#", -1))
		if err != nil || id != "s:"+addr || b.Unread(id) {
			t.Errorf("Seed(%q) = %q, %v", addr, id, err)
		}
		ids[id] = true
	}
	if len(ids) != 3 {
		t.Errorf("ids %v, want the module and two twins", ids)
	}
	one, err := r.Extract(context.Background(), lang.File{Path: "b.py", Src: []byte("def g():\n    pass\n")})
	if err != nil {
		t.Fatal(err)
	}
	u := BuildGraph(Tree{Inventory: []string{"b.py"}, Results: []view.FileResult{{Path: "b.py", Result: one}}},
		Kinds{Order: true}, lang.CapabilityMatrix{})
	if id, err := u.Seed("b.py#b.g"); err != nil || !strings.HasPrefix(id, "s:b.py#b.g~") || u.Unread(id) {
		t.Errorf("a key declared once is seeded by name: %q, %v", id, err)
	}
	if _, err := b.Seed("a.py#a.f"); err == nil {
		t.Error("a shared key names no single symbol")
	}
}
