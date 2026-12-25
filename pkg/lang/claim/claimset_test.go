package claim

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	_ "modernc.org/sqlite"
)

func TestEvaluateClaimSetTruthTable(t *testing.T) {
	const y, n, u = Yes, No, Unknown
	for a, want := range map[Answer]Answer{y: n, n: y, u: u} {
		if got := not(a); got != want {
			t.Errorf("not %s = %s", a, got)
		}
	}
	for _, c := range []struct{ a, b, all, any Answer }{
		{y, y, y, y}, {y, n, n, y}, {y, u, u, y},
		{n, y, n, y}, {n, n, n, n}, {n, u, n, u},
		{u, y, u, y}, {u, n, n, u}, {u, u, u, u},
	} {
		if got := all([]Answer{c.a, c.b}); got != c.all {
			t.Errorf("all %s %s = %s", c.a, c.b, got)
		}
		if got := anyOf([]Answer{c.a, c.b}); got != c.any {
			t.Errorf("any %s %s = %s", c.a, c.b, got)
		}
	}
	if all(nil) != Yes || anyOf(nil) != No {
		t.Error("all over an empty set must hold and any must not")
	}
}

func TestEvaluateClaimSetRefuses(t *testing.T) {
	leaf := `{"kind":"imports","subject":"a","target":"b"}`
	for name, body := range map[string]string{
		"requirement":   `{"kind":"requirement","subject":"a"}`,
		"control":       `{"not":{"kind":"control"}}`,
		"policy":        `{"kind":"policy"}`,
		"unknown kind":  `{"kind":"calls","subject":"a"}`,
		"two forms":     `{"all":[` + leaf + `],"not":` + leaf + `}`,
		"empty all":     `{"all":[]}`,
		"empty any":     `{"any":[]}`,
		"nothing":       `{}`,
		"null":          `{"not":null}`,
		"unknown field": `{"kind":"imports","subject":"a","target":"b","why":"x"}`,
		"no set":        `{"forall":{"set":"gone","claim":{"kind":"imports","target":"b"}}}`,
		"nested forall": `{"forall":{"set":"s","claim":{"forall":{"set":"s","claim":{"kind":"imports","target":"b"}}}}}`,
		"no subject":    `{"kind":"imports","target":"b"}`,
		"too deep":      strings.Repeat(`{"not":`, maxClaimDepth) + leaf + strings.Repeat(`}`, maxClaimDepth),
		"too many":      `{"all":[` + strings.Repeat(leaf+",", maxClaimLeaves) + leaf + `]}`,
	} {
		_, err := ParseClaimSet([]byte(`{"schema_version":1,"sets":{"s":{"under":"d"}},"claim":` + body + `}`))
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
		if met := name == "requirement" || name == "control" || name == "policy"; err != nil && met != strings.Contains(err.Error(), "is met") {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, doc := range []string{
		`{"schema_version":2,"claim":` + leaf + `}`,
		`{"schema_version":1,"claim":` + leaf + `,"claim":` + leaf + `}`,
		`{"schema_version":1,"claim":` + leaf + `} {}`,
		`{"schema_version":1,"sets":{"s":{"under":"../d"}},"claim":` + leaf + `}`,
	} {
		if _, err := ParseClaimSet([]byte(doc)); err == nil {
			t.Errorf("accepted %s", doc)
		}
	}
}

func TestEvaluateClaimSetIncompleteAndEmpty(t *testing.T) {
	set, err := ParseClaimSet([]byte(`{"schema_version":1,"sets":{"s":{"under":"d"}},"claim":{"forall":{"set":"s","claim":{"kind":"imports","target":"t"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	record := []coverage.Record{{Scope: coverage.ScopeFile, Family: FamilyImports, State: coverage.Vouched}}
	has := File{Path: "d/a", Arcs: []Arc{{To: "t", Line: 1}}, Coverage: record}
	lacks := File{Path: "d/b", Coverage: record}
	for _, c := range []struct {
		members Members
		want    Answer
		decided []int
		empty   bool
	}{
		{Members{Files: []string{"d/a"}, Whole: true}, Yes, []int{1}, false},
		{Members{Files: []string{"d/a"}}, Unknown, []int{}, false},
		{Members{Files: []string{"d/b", "d/a"}}, No, []int{2}, false},
		{Members{Whole: true}, Yes, []int{}, true},
		{Members{}, Unknown, []int{}, false},
	} {
		got, err := EvaluateClaimSet(set, map[string]Members{"s": c.members}, []File{has, lacks})
		if err != nil {
			t.Fatal(err)
		}
		if got.Answer != c.want || !slices.Equal(got.DecidedBy, c.decided) || got.Sets[0].Empty != c.empty {
			t.Errorf("%+v: %s %v %+v", c.members, got.Answer, got.DecidedBy, got.Sets)
		}
	}
}

// claimDoc is a generated document with its SQL form. A leaf of the SQL form is written {n}, in document order.
type claimDoc struct {
	rng    *rand.Rand
	truth  map[string]Answer // "file target"
	sets   map[string]Members
	leaves []Answer
	used   map[string]bool // connectives, "incomplete" and "empty"
}

func (d *claimDoc) leaf(file, member string) (any, string) {
	target := fmt.Sprintf("t%d", d.rng.IntN(3))
	written := map[string]any{"kind": "imports", "target": target}
	if file != "" {
		written["subject"] = file
		member = file
	}
	d.leaves = append(d.leaves, d.truth[member+" "+target])
	return written, fmt.Sprintf("{%d}", len(d.leaves)-1)
}

// node writes a claim of at most depth levels. A leaf under forall is expanded once per member, so forall builds
// its body once and replays the draws for each member.
func (d *claimDoc) node(depth int, root bool, member string) (any, string) {
	if depth == 1 || !root && d.rng.IntN(3) == 0 {
		file := ""
		if member == "" {
			file = fmt.Sprintf("f%d", d.rng.IntN(8))
		}
		return d.leaf(file, member)
	}
	switch pick := d.rng.IntN(4); {
	case pick == 0:
		d.used["not"] = true
		inner, expr := d.node(depth-1, false, member)
		return map[string]any{"not": inner}, "(NOT " + expr + ")"
	case pick == 3 && member == "":
		d.used["forall"] = true
		name := []string{"a", "b", "c", "d"}[d.rng.IntN(4)]
		members := d.sets[name]
		var written any
		var exprs []string
		seed1, seed2 := d.rng.Uint64(), d.rng.Uint64()
		outer := d.rng
		for _, m := range members.Files {
			d.rng = rand.New(rand.NewPCG(seed1, seed2))
			var expr string
			written, expr = d.node(depth-1, false, m)
			exprs = append(exprs, expr)
		}
		if len(members.Files) == 0 {
			// The body is written and none of its leaves exists.
			d.rng = rand.New(rand.NewPCG(seed1, seed2))
			before, used := len(d.leaves), d.used
			d.used = map[string]bool{}
			written, _ = d.node(depth-1, false, "f0")
			d.leaves, d.used = d.leaves[:before], used
		}
		d.rng = outer
		if !members.Whole {
			d.used["incomplete"] = true
			exprs = append(exprs, "NULL")
		}
		if len(exprs) == 0 {
			d.used["empty"] = true
			exprs = []string{"1"} // HZ-14: all over an empty set holds. SQLite has no row for it.
		}
		return map[string]any{"forall": map[string]any{"set": name, "claim": written}}, "(" + strings.Join(exprs, " AND ") + ")"
	default:
		word, op := "all", " AND "
		if pick == 2 {
			word, op = "any", " OR "
		}
		d.used[word] = true
		var written []any
		var exprs []string
		for range 1 + d.rng.IntN(3) {
			w, e := d.node(depth-1, false, member)
			written, exprs = append(written, w), append(exprs, e)
		}
		return map[string]any{word: written}, "(" + strings.Join(exprs, op) + ")"
	}
}

// sqlite evaluates the SQL form with the leaves outside keep read as unknown.
func sqlite(t *testing.T, db *sql.DB, expr string, leaves []Answer, keep []int) Answer {
	t.Helper()
	pairs := make([]string, 0, 2*len(leaves))
	for i, a := range leaves {
		value := "NULL"
		if keep == nil || slices.Contains(keep, i+1) {
			value = map[Answer]string{Yes: "1", No: "0", Unknown: "NULL"}[a]
		}
		pairs = append(pairs, fmt.Sprintf("{%d}", i), value)
	}
	var got sql.NullBool
	if err := db.QueryRow("SELECT " + strings.NewReplacer(pairs...).Replace(expr)).Scan(&got); err != nil {
		t.Fatal(err)
	}
	switch {
	case !got.Valid:
		return Unknown
	case got.Bool:
		return Yes
	}
	return No
}

func TestClaimSetsAgreeWithSQLite(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rng := rand.New(rand.NewPCG(51, 3))
	answers, used, depths := map[Answer]int{}, map[string]int{}, map[int]int{}
	counted, empties := 0, 0
	record := []coverage.Record{{Scope: coverage.ScopeFile, Family: FamilyImports, State: coverage.Vouched}}
	for counted < 10000 {
		d := &claimDoc{rng: rng, truth: map[string]Answer{}, used: map[string]bool{}}
		// Each document draws how often a leaf is yes, so that all three answers stay common.
		bias := 2 + rng.IntN(7)
		var files []File
		for i := range 8 {
			f := File{Path: fmt.Sprintf("f%d", i), Coverage: record}
			for j := range 3 {
				target := fmt.Sprintf("t%d", j)
				a := []Answer{No, Unknown}[rng.IntN(2)]
				if rng.IntN(10) < bias {
					a = Yes
					f.Arcs = append(f.Arcs, Arc{To: target, Line: 1})
				} else if a == Unknown {
					f.Arcs = append(f.Arcs, Arc{To: target, Implied: true})
				}
				d.truth[f.Path+" "+target] = a
			}
			files = append(files, f)
		}
		d.sets = map[string]Members{}
		specs := map[string]any{}
		for _, name := range []string{"a", "b", "c", "d"} {
			m := Members{Whole: rng.IntN(3) > 0}
			size := rng.IntN(4)
			if size == 0 && rng.IntN(3) > 0 {
				size = 1
			}
			for _, i := range rng.Perm(8)[:size] {
				m.Files = append(m.Files, fmt.Sprintf("f%d", i))
			}
			slices.Sort(m.Files)
			d.sets[name], specs[name] = m, map[string]any{"under": name}
		}
		depth := 2 + rng.IntN(4)
		written, expr := d.node(depth, true, "")
		doc, err := json.Marshal(map[string]any{"schema_version": 1, "sets": specs, "claim": written})
		if err != nil {
			t.Fatal(err)
		}
		set, err := ParseClaimSet(doc)
		if err != nil {
			t.Fatalf("%v: %s", err, doc)
		}
		got, err := EvaluateClaimSet(set, d.sets, files)
		if err != nil {
			t.Fatalf("%v: %s", err, doc)
		}
		var leaves []Answer
		for _, l := range got.Leaves {
			leaves = append(leaves, l.Answer)
		}
		if !slices.Equal(leaves, d.leaves) {
			t.Fatalf("leaves %v, want %v: %s", leaves, d.leaves, doc)
		}
		want := sqlite(t, db, expr, d.leaves, nil)
		if got.Answer != want {
			t.Fatalf("answer %s, SQLite says %s: %s", got.Answer, want, doc)
		}
		kept := append([]int{}, got.DecidedBy...)
		if a := sqlite(t, db, expr, d.leaves, kept); a != want {
			t.Fatalf("deciding leaves %v give %s, want %s: %s", kept, a, want, doc)
		}
		for i := range kept {
			fewer := slices.Delete(slices.Clone(kept), i, i+1)
			if sqlite(t, db, expr, d.leaves, fewer) == want {
				t.Fatalf("deciding leaves %v are not minimal: %s", kept, doc)
			}
		}
		if d.used["empty"] {
			empties++
			continue
		}
		counted++
		answers[want]++
		depths[depth]++
		for k := range d.used {
			used[k]++
		}
	}
	t.Logf("documents %d, with an empty set %d more, answers %v, used %v, depths %v", counted, empties, answers, used, depths)
	for _, a := range []Answer{Yes, No, Unknown} {
		if answers[a] < 2000 {
			t.Errorf("%d documents answer %s", answers[a], a)
		}
	}
	for _, k := range []string{"all", "any", "not", "forall", "incomplete"} {
		if used[k] < 1000 {
			t.Errorf("%d documents have %s", used[k], k)
		}
	}
}
