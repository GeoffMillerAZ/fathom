package view_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// joinTree is one generated tree: Go files whose top-level functions sit one per block, one call per line, and
// optionally a skipped (binary) or unreadable file.
type joinTree struct {
	files                                     map[string]string
	unreadable                                string
	dupKeys, crossFile, ambiguous, skipOrRead bool
}

func genJoinTree(rng *rand.Rand) joinTree {
	t := joinTree{files: map[string]string{}}
	nfiles := 1 + rng.Intn(3)
	names := []string{"a", "b", "c", "init", "d"}
	defs := make([][]string, nfiles)
	for f := range defs {
		n := 2 + rng.Intn(4)
		for k := 0; k < n; k++ {
			defs[f] = append(defs[f], names[rng.Intn(len(names))])
		}
	}
	for f := range defs {
		var b strings.Builder
		b.WriteString("package p\n")
		count := map[string]int{}
		for _, d := range defs[f] {
			count[d]++
		}
		for _, c := range count {
			if c > 1 {
				t.dupKeys = true
			}
		}
		for _, d := range defs[f] {
			fmt.Fprintf(&b, "\nfunc %s() {\n", d)
			for c := rng.Intn(4); c > 0; c-- {
				switch rng.Intn(4) {
				case 0: // a same-file name, ambiguous when the file defines it twice
					callee := defs[f][rng.Intn(len(defs[f]))]
					if count[callee] > 1 && callee != "init" {
						t.ambiguous = true
					}
					fmt.Fprintf(&b, "\t%s()\n", callee)
				case 1: // a name another file defines
					if nfiles > 1 {
						o := (f + 1 + rng.Intn(nfiles-1)) % nfiles
						callee := defs[o][rng.Intn(len(defs[o]))]
						if count[callee] == 0 {
							t.crossFile = true
						}
						fmt.Fprintf(&b, "\t%s()\n", callee)
					}
				case 2:
					b.WriteString("\tq.H()\n")
				default:
					fmt.Fprintf(&b, "\tx%d()\n", rng.Intn(3))
				}
			}
			b.WriteString("}\n")
		}
		t.files[fmt.Sprintf("f%d.go", f)] = b.String()
	}
	switch rng.Intn(3) {
	case 0:
		t.files["blob.bin"] = "\x00\x01\x02"
		t.skipOrRead = true
	case 1:
		t.unreadable = "gone.go"
		t.skipOrRead = true
	}
	return t
}

// B1: on generated trees with repeated keys, cross-file calls, ambiguous names and skipped or unread files, every
// exported to_i and from_i equals the E2 rule applied to the exported rows themselves, after the sort: to_i is the
// one symbol whose key or name is to when to_key is set, else null; a code reference's from_i is the symbol whose
// key is from and whose span holds the reference's line (functions here never nest, so one does).
func TestRowsJoinRuleGenerated(t *testing.T) {
	trees := 10000
	if testing.Short() {
		trees = 1000
	}
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	rng := rand.New(rand.NewSource(49))
	var dup, cross, amb, skip, refs, bound int
	for n := 0; n < trees; n++ {
		tree := genJoinTree(rng)
		if tree.dupKeys {
			dup++
		}
		if tree.crossFile {
			cross++
		}
		if tree.ambiguous {
			amb++
		}
		if tree.skipOrRead {
			skip++
		}
		var rows []view.Row
		for _, path := range sortedKeys(tree.files) {
			res, err := r.Extract(context.Background(), lang.File{Path: path, Src: []byte(tree.files[path])})
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, view.Rows(path, "", res)...)
		}
		if tree.unreadable != "" {
			rows = append(rows, view.Rows(tree.unreadable, "open gone.go: no such file", lang.Result{})...)
		}
		// Rebuild what the rows say, from their JSON lines, then apply the rule.
		type sym struct {
			Key, Name     string
			Line, EndLine int
		}
		syms := map[string][]sym{}
		type ref struct {
			path, from, to, toKey, strategy string
			line                            int
			toI, fromI                      *int
		}
		var rs []ref
		for _, row := range rows {
			b, err := row.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			var m struct {
				Row      string `json:"row"`
				Path     string `json:"path"`
				Key      string `json:"key"`
				Name     string `json:"name"`
				Line     int    `json:"line"`
				EndLine  int    `json:"end_line"`
				From     string `json:"from"`
				To       string `json:"to"`
				ToKey    string `json:"to_key"`
				Strategy string `json:"strategy"`
				ToI      *int   `json:"to_i"`
				FromI    *int   `json:"from_i"`
			}
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
			switch m.Row {
			case "symbol":
				syms[m.Path] = append(syms[m.Path], sym{m.Key, m.Name, m.Line, m.EndLine})
			case "reference":
				rs = append(rs, ref{m.Path, m.From, m.To, m.ToKey, m.Strategy, m.Line, m.ToI, m.FromI})
			}
		}
		for _, x := range rs {
			refs++
			ss := syms[x.path]
			want := -1
			if x.toKey != "" {
				for i, s := range ss {
					if s.Key == x.to || s.Name == x.to {
						if want >= 0 {
							t.Fatalf("tree %d %s: to %q names two symbols but to_key is %q", n, x.path, x.to, x.toKey)
						}
						want = i
					}
				}
				bound++
			}
			if got := deref(x.toI); got != want {
				t.Fatalf("tree %d %s: reference %s->%s to_i = %d, want %d\n%v", n, x.path, x.from, x.to, got, want, tree.files[x.path])
			}
			wantFrom := -1
			for i, s := range ss {
				if s.Key == x.from && x.line >= s.Line && x.line <= s.EndLine {
					wantFrom = i
				}
			}
			if got := deref(x.fromI); got != wantFrom || got < 0 {
				t.Fatalf("tree %d %s: reference %s->%s at line %d from_i = %d, want %d\n%v", n, x.path, x.from, x.to, x.line, got, wantFrom, tree.files[x.path])
			}
		}
	}
	min := trees / 10
	if dup < min || cross < min || amb < min || skip < min {
		t.Errorf("categories dup=%d cross=%d ambiguous=%d skipped-or-unread=%d, want each at least %d", dup, cross, amb, skip, min)
	}
	t.Logf("B1: %d trees, %d references (%d bound), 0 mismatches; dup=%d cross=%d ambiguous=%d skipped-or-unread=%d", trees, refs, bound, dup, cross, amb, skip)
}

func deref(p *int) int {
	if p == nil {
		return -1
	}
	return *p
}

func sortedKeys(m map[string]string) []string {
	var ks []string
	for k := range m {
		ks = append(ks, k)
	}
	for i := range ks {
		for j := i + 1; j < len(ks); j++ {
			if ks[j] < ks[i] {
				ks[i], ks[j] = ks[j], ks[i]
			}
		}
	}
	return ks
}
