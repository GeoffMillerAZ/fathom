package view_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const callTableRow = `{"id":"a","family":"x.a","dialect":"go","module":"flag","member":"String","form":"key","key_arg":0,"key_form":"dotted"}`

func TestParseCallTablesRefuses(t *testing.T) {
	with := func(old, new string) string { return "[" + strings.Replace(callTableRow, old, new, 1) + "]" }
	second := func(old, new string) string {
		return "[" + callTableRow + "," + strings.Replace(callTableRow, old, new, 1) + "]"
	}
	for name, c := range map[string]struct{ table, want string }{
		"too large":       {"[" + callTableRow + strings.Repeat(" ", view.MaxCallTableBytes) + "]", "bytes"},
		"not an array":    {callTableRow, "not a JSON array"},
		"trailing data":   {with("", "") + "[]", "after the array"},
		"no rows":         {"[]", "rows"},
		"too many rows":   {"[" + strings.Repeat(callTableRow+",", 256) + callTableRow + "]", "rows"},
		"not an object":   {"[1]", "row 0: not an object"},
		"unknown field":   {with(`"id"`, `"zzsecret":1,"id"`), "row 0: unknown field"},
		"other case":      {with(`"id"`, `"ID"`), "row 0: unknown field"},
		"duplicate field": {with(`"id"`, `"id":"b","id"`), "row 0: duplicate field"},
		"null field":      {with(`"key_arg":0`, `"key_arg":null`), "row 0: null field"},
		"wrong type":      {with(`"key_arg":0`, `"key_arg":"0"`), "row 0: a field has the wrong type"},
		"bad id":          {with(`"id":"a"`, `"id":"a b"`), "row 0: the id"},
		"duplicate id":    {second("", ""), "row 1: the id repeats"},
		"built-in family": {with(`"x.a"`, `"env"`), "row 0: the family"},
		"dialect":         {with(`"go"`, `"ruby"`), "row 0: unknown dialect"},
		"form":            {with(`"form":"key"`, `"form":"prefix"`), "row 0: unknown form"},
		"member":          {with(`"String"`, `"a.String"`), "row 0: the member"},
		"module":          {with(`"flag"`, `"a b"`), "row 0: the module"},
		"whole with key":  {with(`"form":"key"`, `"form":"whole"`), "row 0: a whole row"},
		"no key_arg":      {with(`"key_arg":0,`, ``), "row 0: a key row"},
		"key_arg range":   {with(`"key_arg":0`, `"key_arg":-1`), "row 0: key_arg"},
		"key_name":        {with(`"key_arg":0`, `"key_arg":0,"key_name":"name"`), "row 0: key_name"},
		"key_form":        {with(`"dotted"`, `"any"`), "row 0: key_form"},
		"family forms":    {second(`"id":"a","family":"x.a","dialect":"go","module":"flag","member":"String","form":"key","key_arg":0,"key_form":"dotted"`, `"id":"b","family":"x.a","dialect":"go","module":"flag","member":"Int","form":"key","key_arg":0,"key_form":"path"`), "row 1: the key_form differs"},
	} {
		_, err := view.ParseCallTables([]byte(c.table))
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "zzsecret") {
			t.Errorf("%s: got %v", name, err)
		}
	}
	if _, err := view.ParseCallTables([]byte("[" + callTableRow + "]\n")); err != nil {
		t.Fatal(err)
	}
}

func readTables(t *testing.T, table []byte, fsys fstest.MapFS) view.CallKeyResult {
	t.Helper()
	parsed, err := view.ParseCallTables(table)
	if err != nil {
		t.Fatal(err)
	}
	got, err := view.ReadCallKeysWithTables(context.Background(), fsys, parsed, view.TreeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestReadCallKeysWithTables(t *testing.T) {
	// Each is a well formed dotted key, so only its credential shape withholds it.
	tokens := []string{"gh" + "p_" + strings.Repeat("aB3", 12), "a." + "q7Rk2mZp9XvT4bNc8LsW1yHd", "sk-" + strings.Repeat("aBcD", 6)}
	src := "package p\nimport \"flag\"\nfunc f() {\n flag.String()\n"
	for _, token := range tokens {
		src += " flag.String(\"" + token + "\")\n"
	}
	got := readTables(t, []byte("["+callTableRow+"]"), fstest.MapFS{
		"a.go":       {Data: []byte(src + "}\n")},
		"unbound.go": {Data: []byte("package p\nfunc f() { flag.String(\"a\") }\n")},
		"os.py":      {Data: []byte("import os\nos.environ\n")},
	})
	var classes []string
	for _, s := range got.Sites {
		classes = append(classes, s.Class+":"+s.Key)
	}
	want := []string{"unresolved:", "withheld:", "withheld:", "withheld:", "unresolved:"}
	if !reflect.DeepEqual(classes, want) {
		t.Fatalf("got %q", classes)
	}
	if got.Measured == nil || *got.Measured || !strings.HasPrefix(got.TableDigest, "sha256:") || got.LookedFor[0].Family != "x.a" {
		t.Fatalf("got %+v", got)
	}
	if env := readEnv(t, fstest.MapFS{}); env.Measured != nil || env.TableDigest != "" {
		t.Fatalf("built-in %+v", env)
	}
}

func TestReadCallKeysWholeAndVersionedModule(t *testing.T) {
	table := `[{"id":"all","family":"x.a","dialect":"go","module":"example.com/flags/v2","member":"All","form":"whole","key_form":"identifier"}]`
	got := readTables(t, []byte(table), fstest.MapFS{
		"a.go": {Data: []byte("package p\nimport \"example.com/flags/v2\"\nfunc f() { flags.All() }\n")},
	})
	if len(got.Sites) != 1 || got.Sites[0].Class != view.CallKeyWhole {
		t.Fatalf("got %+v", got.Sites)
	}
}

// The record comes from the oracles of calibration/oracles/lang-library/lp2-54d over the fixtures.
func TestCallerTablesAgreeWithNativeRecord(t *testing.T) {
	type site struct {
		Path, Row, Class, Key string
		Start, End            int
	}
	data, err := os.ReadFile("testdata/callkeys-tables-native.json")
	if err != nil {
		t.Fatal(err)
	}
	var record []site
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	table, err := os.ReadFile("testdata/callkeys-tables/tables.json")
	if err != nil {
		t.Fatal(err)
	}
	paths, err := filepath.Glob("testdata/callkeys-tables/*.*")
	if err != nil {
		t.Fatal(err)
	}
	tree := fstest.MapFS{}
	for _, p := range paths {
		if filepath.Ext(p) == ".json" {
			continue
		}
		src, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		tree[filepath.Base(p)] = &fstest.MapFile{Data: src}
	}
	var want, got []site
	omitted := map[site]bool{}
	for _, s := range record {
		switch {
		case s.Class == "omitted":
			omitted[site{Path: s.Path, Start: s.Start}] = true
			continue
		case s.Class == "literal" && strings.Contains(s.Key, " "):
			s.Class, s.Key = view.CallKeyWithheld, ""
		}
		want = append(want, s)
	}
	for _, s := range readTables(t, table, tree).Sites {
		if omitted[site{Path: s.Path, Start: s.Range.StartByte}] {
			if s.Class != view.CallKeyUnresolved {
				t.Errorf("a call without its key argument is %s", s.Class)
			}
			continue
		}
		got = append(got, site{s.Path, s.Row, s.Class, s.Key, s.Range.StartByte, s.Range.EndByte})
	}
	order := func(a, b site) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		return a.Start - b.Start
	}
	slices.SortFunc(want, order)
	slices.SortFunc(got, order)
	if len(omitted) != 2 || len(want) < 25 || !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

// A generated secret may hold the separators of a path or dotted key, which cut it into short parts.
func TestReadCallKeysWithTablesWithholdsBase64Keys(t *testing.T) {
	for form, secrets := range map[string][]string{
		"path": {"wJalr" + "XUtnFEMI/K7MDENG/bPx" + "RfiCY", "q7Rk2mZp+9XvT4bNc/8LsW1yHd"},
		// base64url, which a dotted key can carry.
		"dotted": {"q7Rk2mZp-9XvT4bNc_8LsW1yHd", "a.q7Rk2mZp-9XvT4bNc_8LsW1yHd"},
	} {
		src := "package p\nimport \"flag\"\nfunc f() {\n flag.String(\"src/app/index.go\")\n"
		for _, secret := range secrets {
			src += " flag.String(\"" + secret + "\")\n"
		}
		if form == "dotted" {
			src = strings.Replace(src, "src/app/index.go", "src.app.index-go", 1)
		}
		row := strings.Replace(callTableRow, `"dotted"`, `"`+form+`"`, 1)
		got := readTables(t, []byte("["+row+"]"), fstest.MapFS{"a.go": {Data: []byte(src + "}\n")}})
		var classes []string
		for _, s := range got.Sites {
			classes = append(classes, s.Class)
		}
		want := []string{view.CallKeyLiteral, view.CallKeyWithheld, view.CallKeyWithheld}
		if !reflect.DeepEqual(classes, want) {
			t.Fatalf("%s: got %q", form, classes)
		}
	}
}
