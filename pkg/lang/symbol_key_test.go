package lang_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// A10: Key is not the symbol's identity within its file. Go allows several
// init functions in one file, and both read with Key "main.init", so a
// reference's From names both of them; the reference line usually tells the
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

// A10 round 2: two init functions on one line give two references with the
// same From and the same line, so the reference line only usually tells the
// callers apart. The doc comment must not promise that it always does.
func TestSymbolKeyDocDoesNotPromiseTheLineSeparatesCallers(t *testing.T) {
	const src = "package main\n\nfunc init() { setupA() }; func init() { setupB() }\n\nfunc setupA() {}\nfunc setupB() {}\n"
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	res, err := r.Extract(context.Background(), lang.File{Path: "main.go", Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	var lines []int
	for _, ref := range res.References {
		if ref.From == "main.init" {
			lines = append(lines, ref.Line)
		}
	}
	if len(lines) != 2 || lines[0] != 3 || lines[1] != 3 {
		t.Fatalf("main.init references at lines %v, want [3 3]", lines)
	}
	doc, err := os.ReadFile("types.go")
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(strings.ReplaceAll(string(doc), "//", "")), " ")
	if strings.Contains(text, "only the reference line tells") ||
		!strings.Contains(text, "the reference line usually tells apart, and nothing in a reference guarantees it") {
		t.Fatal("Symbol.Key doc claims the reference line always separates callers that share a Key")
	}
}
