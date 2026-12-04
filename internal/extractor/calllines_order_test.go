package extractor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// HK-8: a node's call lines for one target are emitted in one stated order,
// ascending source line, duplicates kept, at the place each engine produces
// them. The slice holds ints, so a byte-offset tie-break among same-line calls
// cannot be seen; the tests pin ascending order with same-line repeats kept.

const callLinesOrderReads = 100

func distinctCallLineEncodings(t *testing.T, ex DoorExtractor, relPath string, src []byte, n int) (int, []CallLines) {
	t.Helper()
	seen := map[string]bool{}
	var last []CallLines
	for i := 0; i < n; i++ {
		_, out, _, err := ex.ExtractDoor("svc", relPath, src, DoorWant{CallLines: true})
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(out.CallLines)
		if err != nil {
			t.Fatal(err)
		}
		seen[string(b)] = true
		last = out.CallLines
	}
	return len(seen), last
}

func assertAscending(t *testing.T, what string, lines []CallLines) {
	t.Helper()
	for i, m := range lines {
		for target, ls := range m {
			if !slices.IsSorted(ls) {
				t.Errorf("%s: node %d target %q lines %v are not ascending", what, i, target, ls)
			}
		}
	}
}

func readDialectFile(t *testing.T, dialect, name string) []byte {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("dialects", dialect, "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestCallLinesStableOrderFixtures(t *testing.T) {
	cases := []struct{ dialect, file string }{
		{"cpp", "calls.cpp"},
		{"csharp", "members.cs"},
		{"html", "idrefs.html"},
	}
	for _, c := range cases {
		t.Run(c.file, func(t *testing.T) {
			e, err := NewTSExtractor(c.dialect)
			if err != nil {
				t.Fatal(err)
			}
			defer e.Close()
			n, last := distinctCallLineEncodings(t, e, c.file, readDialectFile(t, c.dialect, c.file), callLinesOrderReads)
			if n != 1 {
				t.Errorf("%s read %d times gave %d distinct call-line sequences, want 1", c.file, callLinesOrderReads, n)
			}
			assertAscending(t, c.file, last)
		})
	}
}

// One fixture per engine: tree-sitter tags (c), hosted injection (html with
// two scripts, vue), and the Go engine.
func TestCallLinesStableOrderTagsEngine(t *testing.T) {
	src := []byte("void g() {}\nvoid f() {\n  g(); g();\n  g();\n  g(); g(); g();\n}\n")
	e, err := NewTSExtractor("c")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	n, last := distinctCallLineEncodings(t, e, "a.c", src, callLinesOrderReads)
	if n != 1 {
		t.Errorf("tags engine: %d distinct sequences, want 1", n)
	}
	assertAscending(t, "c", last)
	var got []int
	for _, m := range last {
		if ls := m["g"]; len(ls) != 0 {
			got = ls
		}
	}
	if want := []int{3, 3, 4, 5, 5, 5}; !slices.Equal(got, want) {
		t.Errorf("g lines = %v, want %v (ascending, same-line calls repeat)", got, want)
	}
}

func TestCallLinesStableOrderHostedEngine(t *testing.T) {
	// Two injected scripts both call c at module level; the host module owns
	// the merged lines, which must come out ascending.
	src := []byte("<template>\n<div/>\n</template>\n<script>\nc();\nfunction a() { c(); }\nc();\n</script>\n<script setup>\nc();\n</script>\n")
	e, err := NewTSExtractor("vue")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	n, last := distinctCallLineEncodings(t, e, "a.vue", src, callLinesOrderReads)
	if n != 1 {
		t.Errorf("hosted engine: %d distinct sequences, want 1", n)
	}
	assertAscending(t, "vue", last)
	found := false
	for _, m := range last {
		if ls := m["c"]; len(ls) > 1 {
			found = true
			if want := []int{5, 7, 10}; !slices.Equal(ls, want) {
				t.Errorf("module c lines = %v, want %v", ls, want)
			}
		}
	}
	if !found {
		t.Error("no module-level call lines to c: the hosted merge was not exercised")
	}
}

func TestCallLinesStableOrderHostedMerge(t *testing.T) {
	// The template's component element <Foo/> is a call from the module symbol
	// (host line 6); the script before it calls Foo at module level (line 2).
	// The host's lines are in the owner before the script's are appended, so
	// only the sort after the merge puts line 2 first.
	src := []byte("<script>\nFoo();\n</script>\n\n<template>\n<Foo/>\n</template>\n")
	e, err := NewTSExtractor("vue")
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	n, last := distinctCallLineEncodings(t, e, "b.vue", src, callLinesOrderReads)
	if n != 1 {
		t.Errorf("hosted merge: %d distinct sequences, want 1", n)
	}
	found := false
	for _, m := range last {
		if ls := m["Foo"]; len(ls) > 1 {
			found = true
			if want := []int{2, 6}; !slices.Equal(ls, want) {
				t.Errorf("module Foo lines = %v, want %v (script line before template line)", ls, want)
			}
		}
	}
	if !found {
		t.Errorf("no merged host and script lines for Foo: the merge was not exercised (got %v)", last)
	}
}

func TestCallLinesStableOrderGoEngine(t *testing.T) {
	// A type-assertion base collapses to "()", so both calls share the target
	// "().M". The walk meets the outer, later call first.
	src := []byte("package p\n\ntype T struct{}\n\nfunc F(x interface{}) {\n\tx.(T).\n\t\tM().(T).\n\t\tM()\n}\n\nfunc (T) M() interface{} { return T{} }\n")
	g := NewGoExtractor()
	n, last := distinctCallLineEncodings(t, g, "a.go", src, callLinesOrderReads)
	if n != 1 {
		t.Errorf("go engine: %d distinct sequences, want 1", n)
	}
	assertAscending(t, "go", last)
	var got []int
	for _, m := range last {
		if ls := m["().M"]; len(ls) != 0 {
			got = ls
		}
	}
	if want := []int{7, 8}; !slices.Equal(got, want) {
		t.Errorf("().M lines = %v, want %v", got, want)
	}
}

// Every tags-dialect testdata file under dialects/ (not just doorCorpus), raw
// call lines read twice in one process are byte-identical and ascending.
func TestCallLinesStableOrderCorpusReadTwice(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("dialects", "*", "testdata", "*"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("corpus: %v %v", paths, err)
	}
	engines := map[string]*TSExtractor{}
	defer func() {
		for _, e := range engines {
			if e != nil {
				e.Close()
			}
		}
	}()
	read := 0
	for _, p := range paths {
		if strings.Contains(filepath.Base(p), ".golden.") {
			continue
		}
		dialect := filepath.Base(filepath.Dir(filepath.Dir(p)))
		e, ok := engines[dialect]
		if !ok {
			e, err = NewTSExtractor(dialect)
			if err != nil {
				engines[dialect] = nil
				continue
			}
			engines[dialect] = e
		}
		if e == nil {
			continue
		}
		src, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		_, a, _, errA := e.ExtractDoor("svc", filepath.Base(p), src, DoorWant{CallLines: true})
		_, b, _, errB := e.ExtractDoor("svc", filepath.Base(p), src, DoorWant{CallLines: true})
		if (errA == nil) != (errB == nil) {
			t.Errorf("%s: errors differ", p)
			continue
		}
		read++
		ea, _ := json.Marshal(a.CallLines)
		eb, _ := json.Marshal(b.CallLines)
		if string(ea) != string(eb) {
			t.Errorf("%s: raw call lines differ between two reads", p)
		}
		assertAscending(t, p, a.CallLines)
	}
	t.Logf("read %d of %d testdata files twice", read, len(paths))
}
