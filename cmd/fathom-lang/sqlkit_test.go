package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// E8: the kit's one table definition is held to rows.schema.json with no engine: every column names a field of
// its row kind with a matching type, and every field of the kind is a column or named as omitted.
func TestSQLKitMatchesRowsSchema(t *testing.T) {
	doc := loadSchemaDoc(t, "rows")
	kinds := map[string]bool{}
	for _, tb := range kitTables {
		def := ""
		for _, part := range strings.Split(string(tb.Kind), "_") {
			def += strings.ToUpper(part[:1]) + part[1:]
		}
		def += "Row"
		kinds[def] = true
		props, _ := defOf(t, doc, def)
		seen := map[string]bool{}
		for _, c := range tb.Cols {
			p, ok := props[c.Field].(map[string]any)
			if !ok {
				t.Errorf("%s.%s: %s has no field %q", tb.Name, c.Name, def, c.Field)
				continue
			}
			seen[c.Field] = true
			want := map[kitType]string{kitText: "string", kitInt: "integer", kitBool: "boolean"}[c.Type]
			got := fmt.Sprint(p["type"])
			if _, ok := p["enum"]; ok && p["type"] == nil {
				got = "string" // an enum of strings carries no type keyword
			}
			if !strings.Contains(got, want) {
				t.Errorf("%s.%s: %s.%s has type %s, want %s", tb.Name, c.Name, def, c.Field, got, want)
			}
		}
		for _, o := range tb.Omit {
			seen[o] = true
		}
		for f := range props {
			if !seen[f] {
				t.Errorf("%s: field %s.%s is neither a column nor omitted", tb.Name, def, f)
			}
		}
	}
	defs, _ := doc["$defs"].(map[string]any)
	for d := range defs {
		if d != "HeaderRow" && !kinds[d] {
			t.Errorf("rows schema $defs.%s has no kit table", d)
		}
	}
}

// The kit's text for each engine is pinned by a golden.
// Regenerate deliberately: go test ./cmd/fathom-lang -run TestSQLKitGolden -args -update-golden
func TestSQLKitGolden(t *testing.T) {
	for _, engine := range kitEngines {
		out, errw, code := runCmd(t, "rows", "-engine", engine)
		if code != 0 {
			t.Fatalf("rows -engine %s: exit %d: %s", engine, code, errw)
		}
		checkGolden(t, "rows-kit-"+engine+".sql", []byte(out))
	}
	if _, _, code := runCmd(t, "rows", "-engine", "postgres"); code != 2 {
		t.Errorf("rows -engine postgres: exit %d, want 2", code)
	}
	if _, _, code := runCmd(t, "rows", "x.go"); code != 2 {
		t.Errorf("rows with an argument: exit %d, want 2", code)
	}
}

// openKit loads JSON Lines into an in-memory SQLite database through the kit: each line one row of rows_raw, then
// the kit's views.
func openKit(t *testing.T, jsonl string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`CREATE TABLE rows_raw (line TEXT NOT NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSuffix(jsonl, "\n"), "\n") {
		if _, err := db.Exec(`INSERT INTO rows_raw (line) VALUES (?)`, line); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(kitSchema("sqlite")); err != nil {
		t.Fatal(err)
	}
	return db
}

// queryRows runs q and prints each row as its columns joined by "|", NULL as "-".
func queryRows(t *testing.T, db *sql.DB, q string, args ...any) []string {
	t.Helper()
	rs, err := db.Query(q, args...)
	if err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	defer rs.Close()
	cols, _ := rs.Columns()
	var out []string
	for rs.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			switch v := v.(type) {
			case nil:
				parts[i] = "-"
			case []byte:
				parts[i] = string(v)
			default:
				parts[i] = fmt.Sprint(v)
			}
		}
		out = append(out, strings.Join(parts, "|"))
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// kitTree writes the B2 fixture: a.go has two init functions (one key), a callee with two sites from one caller,
// and a call into another package; b.go calls a.helper, which has no symbol in b.go.
func kitTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"a.go": "package a\n\nfunc init() {\n\thelper()\n}\n\nfunc init() {\n\thelper()\n\tother()\n}\n\nfunc helper() {}\n\nfunc other() {\n\thelper()\n\thelper()\n}\n\nfunc Big() {\n\thelper()\n\tfmt.Println()\n\tother()\n}\n",
		"b.go": "package a\n\nfunc B1() { helper() }\n\nfunc B2() {\n\thelper()\n\tB1()\n}\n",
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// B2: each query view answers the fixture as labelled by hand. The labels were written before the first run; the
// first run disagreed on one, a label error: Go writes a callee with no definition in the calling file bare
// (helper), not in the Key form (a.helper), so b.go's calls match "helper".
// a.go symbols by position: 0 init@3-5, 1 init@7-10, 2 helper@12, 3 other@14-17, 4 Big@19-23.
// a.go references by position (sorted on from, to): 0 Big->a.helper, 1 Big->a.other, 2 Big->fmt.Println,
// 3 init@3->a.helper, 4 init@7->a.helper, 5 init@7->a.other, 6 other->a.helper (two sites).
// b.go symbols: 0 B1@3, 1 B2@5-8; references: 0 B1->a.helper, 1 B2->a.B1, 2 B2->a.helper.
func TestSQLKitQueriesLabelled(t *testing.T) {
	root := kitTree(t)
	jsonl, errw, code := runCmd(t, "extract", "-rows", "-root", root, "a.go", "b.go")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	db := openKit(t, jsonl)
	check := func(name string, got, want []string) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, want)
		}
	}
	// Q8: a text match on to, as each file writes it.
	check("Q8 a.helper", queryRows(t, db, `SELECT path, reference_i, from_i, from_key, lower_bound FROM q8_name_match WHERE "match" = ? ORDER BY path, reference_i`, "a.helper"), []string{
		"a.go|0|4|a.Big|0", "a.go|3|0|a.init|0", "a.go|4|1|a.init|0", "a.go|6|3|a.other|0",
	})
	check("Q8 helper", queryRows(t, db, `SELECT path, reference_i, from_i, from_key, lower_bound FROM q8_name_match WHERE "match" = ? ORDER BY path, reference_i`, "helper"), []string{
		"b.go|0|0|a.B1|0", "b.go|2|1|a.B2|0",
	})
	for _, name := range []string{"a.init", "a.Big", "fmt", "a.B3", "Println"} {
		check("Q8 "+name, queryRows(t, db, `SELECT path FROM q8_name_match WHERE "match" = ?`, name), nil)
	}
	// Q9: same-file fan-in, references and sites.
	check("Q9", queryRows(t, db, `SELECT path, i, "references", sites, lower_bound FROM q9_same_file_fan_in ORDER BY path, i`), []string{
		"a.go|0|0|0|0", "a.go|1|0|0|0", "a.go|2|4|5|0", "a.go|3|2|2|0", "a.go|4|0|0|0",
		"b.go|0|1|1|0", "b.go|1|0|0|0",
	})
	// Q10: fan-out per caller; two init functions are two callers.
	check("Q10", queryRows(t, db, `SELECT path, i, bound, unbound, lower_bound FROM q10_same_file_fan_out ORDER BY path, i`), []string{
		"a.go|0|1|0|0", "a.go|1|2|0|0", "a.go|2|0|0|0", "a.go|3|1|0|0", "a.go|4|2|1|0",
		"b.go|0|0|1|0", "b.go|1|1|1|0",
	})
	// Q11: every Go span is known.
	check("Q11", queryRows(t, db, `SELECT path, i, span, lower_bound FROM q11_symbol_span ORDER BY span DESC, path, i`), []string{
		"a.go|4|5|0", "a.go|1|4|0", "a.go|3|4|0", "b.go|1|4|0", "a.go|0|3|0", "a.go|2|1|0", "b.go|0|1|0",
	})
	check("Q11 unknown", queryRows(t, db, `SELECT path FROM q11_unknown_span`), nil)
	check("Q12", queryRows(t, db, `SELECT reason FROM q12_unresolved_by_reason`), nil)
	check("Q13", queryRows(t, db, `SELECT path FROM q13_file_status`), nil)
}

// B2 lower bounds: one unread file and one skipped file in the export make every whole-export answer a lower
// bound, and the files' own answers too; a reference that names a symbol without binding makes its fan-in a lower bound.
func TestSQLKitLowerBounds(t *testing.T) {
	root := kitTree(t)
	if err := os.WriteFile(filepath.Join(root, "blob.bin"), []byte{0, 1, 2, 0}, 0o644); err != nil {
		t.Fatal(err)
	}
	// c.go: two functions named dup, so a call to a.dup binds neither (E6f).
	if err := os.WriteFile(filepath.Join(root, "c.go"), []byte("package a\n\nfunc dup() {}\n\nfunc dup() {}\n\nfunc C() { dup() }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	jsonl, _, code := runCmd(t, "extract", "-rows", "-root", root, "a.go", "b.go", "blob.bin", "c.go", "gone.go")
	if code != 1 {
		t.Fatalf("exit %d, want 1 (gone.go cannot be read)", code)
	}
	db := openKit(t, jsonl)
	if got := queryRows(t, db, `SELECT DISTINCT lower_bound FROM q8_name_match WHERE "match" = 'a.helper'`); !reflect.DeepEqual(got, []string{"1"}) {
		t.Errorf("Q8 lower_bound = %q, want 1", got)
	}
	if got := queryRows(t, db, `SELECT DISTINCT lower_bound FROM q12_unresolved_by_reason`); len(got) > 1 || (len(got) == 1 && got[0] != "1") {
		t.Errorf("Q12 lower_bound = %q, want 1", got)
	}
	if got := queryRows(t, db, `SELECT DISTINCT lower_bound FROM q11_symbol_span`); !reflect.DeepEqual(got, []string{"1"}) {
		t.Errorf("Q11 lower_bound = %q, want 1", got)
	}
	if got := queryRows(t, db, `SELECT name, "references", lower_bound FROM q9_same_file_fan_in WHERE path = 'c.go' ORDER BY i`); !reflect.DeepEqual(got, []string{"dup|0|1", "dup|0|1", "C|0|0"}) {
		t.Errorf("Q9 c.go = %q, want both dup lower bounds with no reference bound", got)
	}
	if got := queryRows(t, db, `SELECT DISTINCT lower_bound FROM q9_same_file_fan_in WHERE path = 'a.go'`); !reflect.DeepEqual(got, []string{"0"}) {
		t.Errorf("Q9 a.go lower_bound = %q, want 0: its scope is its own file", got)
	}
	if got := queryRows(t, db, `SELECT path, reader_failed, skipped, unread, lower_bound FROM q13_file_status ORDER BY path`); !reflect.DeepEqual(got, []string{"blob.bin|0|binary|0|0", "gone.go|0||1|0"}) {
		t.Errorf("Q13 = %q", got)
	}
}

// E4: a zero line or end line loads as NULL.
func TestSQLKitZeroIsNull(t *testing.T) {
	line := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	jsonl := strings.Join([]string{
		`{"row":"header","rows_version":2,"schema_version":1}`,
		`{"row":"file","path":"x","error":"","dialect":"d","language":"l","skipped":"","level":"L1","incomplete":false,"has_result":true,"null_arrays":[]}`,
		line(map[string]any{"row": "symbol", "path": "x", "i": 0, "key": "k", "name": "k", "package": "", "kind": "K", "canonical": "", "line": 0, "end_line": 0, "signature": "", "tier": "verified"}),
		line(map[string]any{"row": "reference", "path": "x", "i": 0, "from": "k", "to": "k", "to_key": "k", "edge": "e", "raw": "", "strategy": "", "line": 0, "to_i": 0, "from_i": nil}),
		`{"row":"site","path":"x","i":0,"reference_i":0,"line":null}`,
	}, "\n")
	db := openKit(t, jsonl)
	if got := queryRows(t, db, `SELECT s.line, s.end_line, r.line, r.to_i, r.from_i, x.line FROM rows_symbol s, rows_reference r, rows_site x`); !reflect.DeepEqual(got, []string{"-|-|-|0|-|-"}) {
		t.Errorf("zeros and nulls = %q, want -|-|-|0|-|-", got)
	}
	if got := queryRows(t, db, `SELECT path, unknown_span FROM q11_unknown_span`); !reflect.DeepEqual(got, []string{"x|1"}) {
		t.Errorf("unknown spans = %q", got)
	}
}

// B3, SQLite half, opt-in: FATHOM_LX49_ROWS names an extract -rows file from a pinned corpus subject. Each query
// view's answer equals the same answer computed in Go from the rows, and holds at least 5 rows, so an empty answer
// cannot pass. The DuckDB half is a separate opt-in run.
func TestSQLKitCorpusSQLite(t *testing.T) {
	path := os.Getenv("FATHOM_LX49_ROWS")
	if path == "" {
		t.Skip("opt-in: set FATHOM_LX49_ROWS to an extract -rows file of a pinned corpus subject")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Keep the header only once, as one export.
	var lines []string
	for i, l := range strings.Split(strings.TrimSuffix(string(b), "\n"), "\n") {
		if i > 0 && strings.HasPrefix(l, `{"row":"header"`) {
			continue
		}
		lines = append(lines, l)
	}
	db := openKit(t, strings.Join(lines, "\n"))
	type sym struct {
		path          string
		i             int
		key, name     string
		line, endLine int
	}
	type ref struct {
		path, to   string
		toI, fromI *int
		sites      int
	}
	var syms []sym
	refs := map[[2]interface{}]*ref{}
	var refList []*ref
	stopped := map[string]bool{}
	reasons := map[string]int{}
	anyStopped := false
	for _, l := range lines {
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatal(err)
		}
		var kind, p string
		json.Unmarshal(m["row"], &kind)
		json.Unmarshal(m["path"], &p)
		num := func(k string) *int {
			var v *int
			json.Unmarshal(m[k], &v)
			return v
		}
		str := func(k string) string { var s string; json.Unmarshal(m[k], &s); return s }
		switch kind {
		case "file":
			var inc, has bool
			json.Unmarshal(m["incomplete"], &inc)
			json.Unmarshal(m["has_result"], &has)
			if inc || str("skipped") != "" || !has {
				stopped[p], anyStopped = true, true
			}
		case "symbol":
			syms = append(syms, sym{p, *num("i"), str("key"), str("name"), *num("line"), *num("end_line")})
		case "reference":
			r := &ref{path: p, to: str("to"), toI: num("to_i"), fromI: num("from_i")}
			refs[[2]interface{}{p, *num("i")}] = r
			refList = append(refList, r)
		case "site":
			refs[[2]interface{}{p, *num("reference_i")}].sites++
		case "unresolved":
			reasons[str("reason")]++
		}
	}
	lb := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	byFile := map[string][]*ref{}
	for _, r := range refList {
		byFile[r.path] = append(byFile[r.path], r)
	}
	var want9, want10, want11 []string
	unknownSpan := false
	for _, s := range syms {
		if !(s.line > 0 && s.endLine >= s.line) {
			unknownSpan = true
		}
	}
	for _, s := range syms {
		var in, sites, bound, unbound int
		lower9, lower10 := stopped[s.path], stopped[s.path]
		for _, r := range byFile[s.path] {
			if r.toI != nil && *r.toI == s.i {
				in++
				sites += r.sites
			}
			if r.toI == nil && (r.to == s.key || r.to == s.name) {
				lower9 = true
			}
			if r.fromI != nil && *r.fromI == s.i {
				if r.toI != nil {
					bound++
				} else {
					unbound++
				}
			}
		}
		for _, r := range byFile[s.path] {
			if r.fromI == nil {
				lower10 = true // a reference whose source is unknown may be this symbol's
			}
		}
		want9 = append(want9, fmt.Sprintf("%s|%d|%d|%d|%d", s.path, s.i, in, sites, lb(lower9)))
		want10 = append(want10, fmt.Sprintf("%s|%d|%d|%d|%d", s.path, s.i, bound, unbound, lb(lower10)))
		if s.line > 0 && s.endLine >= s.line {
			want11 = append(want11, fmt.Sprintf("%s|%d|%d|%d", s.path, s.i, s.endLine-s.line+1, lb(anyStopped || unknownSpan)))
		}
	}
	_ = reasons
	sortStrings := func(xs []string) []string {
		for i := range xs {
			for j := i + 1; j < len(xs); j++ {
				if xs[j] < xs[i] {
					xs[i], xs[j] = xs[j], xs[i]
				}
			}
		}
		return xs
	}
	cmp := func(name string, got, want []string) {
		t.Helper()
		got, want = sortStrings(got), sortStrings(want)
		if len(want) < 5 {
			t.Errorf("%s: expected answer has %d rows, want at least 5", name, len(want))
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: SQLite answer differs from the Go answer (%d vs %d rows)", name, len(got), len(want))
			return
		}
		t.Logf("B3 sqlite %s: %d rows equal", name, len(got))
	}
	cmp("Q9", queryRows(t, db, `SELECT path || '|' || i || '|' || "references" || '|' || sites || '|' || lower_bound FROM q9_same_file_fan_in`), want9)
	cmp("Q10", queryRows(t, db, `SELECT path || '|' || i || '|' || bound || '|' || unbound || '|' || lower_bound FROM q10_same_file_fan_out`), want10)
	cmp("Q11", queryRows(t, db, `SELECT path || '|' || i || '|' || span || '|' || lower_bound FROM q11_symbol_span`), want11)
	// Q8 on the most referenced target text.
	count := map[string]int{}
	for _, r := range refList {
		count[r.to]++
	}
	top := ""
	for k, v := range count {
		if v > count[top] || (v == count[top] && k < top) {
			top = k
		}
	}
	var want8 []string
	for _, r := range refList {
		if r.to == top {
			want8 = append(want8, fmt.Sprintf("%s|%d", r.path, lb(anyStopped)))
		}
	}
	cmp("Q8", queryRows(t, db, `SELECT path || '|' || lower_bound FROM q8_name_match WHERE "match" = ?`, top), want8)
}

// Round 2, item 1: an unknown span (a line and end line of 0, loaded as NULL) makes every Q11 answer a lower bound.
func TestSQLKitQ11UnknownSpanLowerBound(t *testing.T) {
	line := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	sym := func(i, from, to int) string {
		return line(map[string]any{"row": "symbol", "path": "x", "i": i, "key": fmt.Sprint("k", i), "name": "k", "package": "", "kind": "K", "canonical": "", "line": from, "end_line": to, "signature": "", "tier": "verified"})
	}
	jsonl := strings.Join([]string{
		`{"row":"header","rows_version":2,"schema_version":1}`,
		`{"row":"file","path":"x","error":"","dialect":"d","language":"l","skipped":"","level":"L1","incomplete":false,"has_result":true,"null_arrays":[]}`,
		sym(0, 0, 0), sym(1, 1, 3),
	}, "\n")
	db := openKit(t, jsonl)
	if got := queryRows(t, db, `SELECT path, i, span, lower_bound FROM q11_symbol_span`); !reflect.DeepEqual(got, []string{"x|1|3|1"}) {
		t.Errorf("Q11 = %q, want x|1|3|1: the 0-line symbol's span is unknown", got)
	}
}

// Round 2, item 2: a file given twice exports identical rows twice; the per-kind views read each line once, so the
// answers equal the single-file answers and no identity repeats. A repeated identity whose lines differ is listed
// in rows_identity_duplicates.
func TestSQLKitDuplicateIdentity(t *testing.T) {
	root := kitTree(t)
	once, errw, code := runCmd(t, "extract", "-rows", "-root", root, "a.go")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	twice, errw, code := runCmd(t, "extract", "-rows", "-root", root, "a.go", "./a.go")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errw)
	}
	const q9 = `SELECT path, i, "references", sites, lower_bound FROM q9_same_file_fan_in ORDER BY path, i`
	want := queryRows(t, openKit(t, once), q9)
	db := openKit(t, twice)
	if got := queryRows(t, db, q9); !reflect.DeepEqual(got, want) {
		t.Errorf("Q9 with a.go given twice:\n got %q\nwant %q", got, want)
	}
	if got := queryRows(t, db, `SELECT path FROM rows_identity_duplicates`); got != nil {
		t.Errorf("identity duplicates = %q, want none", got)
	}
	if _, err := db.Exec(`INSERT INTO rows_raw (line) VALUES (?)`, `{"row":"symbol","path":"a.go","i":2,"key":"a.x","name":"x","package":"a","kind":"function","canonical":"","line":1,"end_line":1,"signature":"","tier":"verified"}`); err != nil {
		t.Fatal(err)
	}
	if got := queryRows(t, db, `SELECT path, "row", i, copies FROM rows_identity_duplicates`); !reflect.DeepEqual(got, []string{"a.go|symbol|2|2"}) {
		t.Errorf("identity duplicates = %q, want a.go|symbol|2|2", got)
	}
}

// Round 2, item 2: the SQLite load replaces rows_raw, so running the kit twice into one database does not append.
func TestSQLKitSQLiteLoadReplaces(t *testing.T) {
	load := kitLoad("sqlite", "rows.jsonl")
	if !strings.Contains(load, "DROP TABLE IF EXISTS rows_raw;") || strings.Contains(load, "IF NOT EXISTS") {
		t.Errorf("sqlite load does not replace rows_raw:\n%s", load)
	}
	if !strings.Contains(kitScript("sqlite", "rows.jsonl"), "rows_identity_duplicates") {
		t.Error("kit header does not name rows_identity_duplicates")
	}
}
