package lang_test

import (
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// checkJoins holds the E2 rules on one Result: one entry per element, every position in range, a reference's
// to position is the one symbol its ToKey names and -1 without a ToKey, and a from or entity position names a
// symbol whose Key is the element's From or Entity.
func checkJoins(t *testing.T, res lang.Result) {
	t.Helper()
	j := res.Joins
	if j == nil {
		t.Fatal("Joins is nil")
	}
	if len(j.ReferenceTo) != len(res.References) || len(j.ReferenceFrom) != len(res.References) ||
		len(j.UnresolvedFrom) != len(res.Unresolved) || len(j.FactEntity) != len(res.Facts) {
		t.Fatalf("Joins lengths %d/%d/%d/%d, want %d/%d/%d/%d", len(j.ReferenceTo), len(j.ReferenceFrom),
			len(j.UnresolvedFrom), len(j.FactEntity), len(res.References), len(res.References), len(res.Unresolved), len(res.Facts))
	}
	sym := func(what string, i, p int, key string) {
		t.Helper()
		if p < -1 || p >= len(res.Symbols) {
			t.Fatalf("%s %d: position %d out of range", what, i, p)
		}
		if p >= 0 && res.Symbols[p].Key != key {
			t.Errorf("%s %d: position %d is %q, want key %q", what, i, p, res.Symbols[p].Key, key)
		}
	}
	for i, r := range res.References {
		if (r.ToKey == "") != (j.ReferenceTo[i] == -1) {
			t.Errorf("reference %d %+v: to position %d with to_key %q", i, r, j.ReferenceTo[i], r.ToKey)
		}
		sym("reference to", i, j.ReferenceTo[i], r.ToKey)
		sym("reference from", i, j.ReferenceFrom[i], r.From)
	}
	for i, u := range res.Unresolved {
		sym("unresolved from", i, j.UnresolvedFrom[i], u.From)
	}
	for i, f := range res.Facts {
		sym("fact entity", i, j.FactEntity[i], f.Entity)
	}
}

// TestJoinsSameKeySymbols is B5: two symbols that share a Key are two symbols with distinct positions, a call from
// each joins its own caller, and no reference's to position binds to either.
func TestJoinsSameKeySymbols(t *testing.T) {
	r := newReader(t)
	cases := []struct {
		path, src, key string
	}{
		{"inits.go", "package x\n\nfunc init() {\n\ta()\n}\n\nfunc init() {\n\tb()\n}\n\nfunc a() {}\n\nfunc b() { init() }\n", "x.init"},
		{"same.go", "package y\n\nfunc init() { c() }\n\nfunc init() { c() }\n\nfunc c() {}\n", "y.init"},
		{"over.py", "from typing import overload\n\n@overload\ndef f(a: int) -> int: ...\n@overload\ndef f(a: str) -> str: ...\ndef f(a):\n    return g(a)\n\ndef g(a):\n    return f(a)\n", "over.f"},
		{"over.ts", "export function h(a: string): string;\nexport function h(a: number): number;\nexport function h(a: any): any { return k(a); }\nfunction k(a: any) { return h(a); }\n", "over.h"},
		{"twice.py", "def p(): q()\ndef p(): q()\ndef q(): return p()\n", "twice.p"},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			res := extract(t, r, c.path, c.src)
			checkJoins(t, res)
			var same []int
			for i, s := range res.Symbols {
				if s.Key == c.key {
					same = append(same, i)
				}
			}
			if len(same) < 2 {
				t.Fatalf("symbols with key %q at %v, want at least two: %+v", c.key, same, res.Symbols)
			}
			callers := map[int]bool{}
			for i, ref := range res.References {
				for _, p := range same {
					if res.Joins.ReferenceTo[i] == p {
						t.Errorf("reference %+v binds to same-key symbol %d", ref, p)
					}
				}
				if ref.From == c.key {
					p := res.Joins.ReferenceFrom[i]
					if p < 0 {
						t.Errorf("code reference %+v has no from position", ref)
						continue
					}
					s := res.Symbols[p]
					if ref.Line != 0 && (ref.Line < s.Line || ref.Line > s.EndLine) {
						t.Errorf("reference %+v at line %d joins caller %d spanning %d-%d", ref, ref.Line, p, s.Line, s.EndLine)
					}
					callers[p] = true
				}
			}
			if c.path != "over.py" && c.path != "over.ts" && len(callers) < 2 {
				t.Errorf("calls from same-key symbols join callers %v, want two distinct", callers)
			}
		})
	}
}

// TestJoinsBindOneTarget: a same-file call binds the position of its one target, and a call to a name two
// symbols share binds none.
func TestJoinsBindOneTarget(t *testing.T) {
	r := newReader(t)
	res := extract(t, r, "bind.go", "package z\n\nfunc b() {}\n\nfunc a() {\n\tb()\n\tfmt.Println()\n}\n")
	checkJoins(t, res)
	found := false
	for i, ref := range res.References {
		if ref.ToKey == "z.b" {
			found = true
			if p := res.Joins.ReferenceTo[i]; p < 0 || res.Symbols[p].Name != "b" {
				t.Errorf("call to b binds %d", p)
			}
		}
	}
	if !found {
		t.Fatalf("no reference binds z.b: %+v", res.References)
	}
}
