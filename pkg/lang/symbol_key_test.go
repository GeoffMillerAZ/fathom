package lang_test

import (
	"context"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// A10: Key is not the symbol's identity within its file. Go allows several
// init functions in one file, and both read with Key "main.init", so a
// reference's From names both of them; only the reference line tells the
// callers apart. The doc comment on Symbol.Key must not claim identity.
func TestSymbolKeyIsNotUniqueForTwoGoInits(t *testing.T) {
	const src = "package main\n\nfunc init() { setupA() }\n\nfunc init() { setupB() }\n\nfunc setupA() {}\nfunc setupB() {}\n"
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	res, err := r.Extract(context.Background(), lang.File{Path: "main.go", Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	var inits []int
	for _, s := range res.Symbols {
		if s.Key == "main.init" {
			inits = append(inits, s.Line)
		}
	}
	if len(inits) != 2 || inits[0] != 3 || inits[1] != 5 {
		t.Fatalf("init symbols with Key main.init at lines %v, want [3 5]", inits)
	}
	from := map[int]string{}
	for _, ref := range res.References {
		if ref.ToKey == "main.setupA" || ref.ToKey == "main.setupB" {
			from[ref.Line] = ref.From
		}
	}
	if from[3] != "main.init" || from[5] != "main.init" {
		t.Fatalf("reference From by line = %v, want main.init at lines 3 and 5", from)
	}
}
