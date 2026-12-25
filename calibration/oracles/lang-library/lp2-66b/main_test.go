package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const reading = "../../../../docs/bench/readings/library-platform/lp2-66b-isolated-build.md"

func TestGradeIsolatedBuild(t *testing.T) {
	t.Run("listing and diagnostics", func(t *testing.T) {
		listing := "/c/b.ts\n/f/packages/w/a.ts\n/f/node_modules/x/i.d.ts\n/c/a.ts\nerror TS1: text\n"
		if got := treeFiles(listing, "/c", "/f"); !slices.Equal(got, []string{"a.ts", "b.ts", "leak:packages/w/a.ts"}) {
			t.Errorf("tree files %q", got)
		}
		output := "a.ts(3,4): error TS2307: Cannot find 'x'.\n  more\n../f/node_modules/x/i.d.ts(1,1): error TS2: y\nerror TS6053: z\n"
		want := []string{"TS2 node_modules/x/i.d.ts:1", "TS2307 a.ts:3", "TS6053"}
		if got := diagnostics(output, "/c", "/f"); !slices.Equal(got, want) {
			t.Errorf("diagnostics %q", got)
		}
		if got := minus([]string{"a", "a", "b"}, []string{"a"}); !slices.Equal(got, []string{"a", "b"}) {
			t.Errorf("minus %q", got)
		}
	})
	t.Run("copy", func(t *testing.T) {
		full, root := t.TempDir(), t.TempDir()
		full, err := filepath.EvalSymlinks(full)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{"tsconfig.json", "w/a.ts", "node_modules/@s/p/i.js"} {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(full, f)), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(full, f), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink("../../w", filepath.Join(full, "node_modules/@s/w")); err != nil {
			t.Fatal(err)
		}
		if err := copyFiles(full, root, []string{"tsconfig.json", "w/a.ts"}); err != nil {
			t.Fatal(err)
		}
		if err := link(full, root); err != nil {
			t.Fatal(err)
		}
		if to, err := os.Readlink(filepath.Join(root, "node_modules/@s/p")); err != nil || to != filepath.Join(full, "node_modules/@s/p") {
			t.Errorf("an installed package is not linked: %v", err)
		}
		if to, err := os.Readlink(filepath.Join(root, "node_modules/@s/w")); err != nil || to != filepath.Join(root, "w") {
			t.Errorf("a workspace link does not point into the copy: %v", err)
		}
		file, err := wrapper(full, root, "w/a.ts", "tsconfig.lp266b-0.json")
		if err != nil {
			t.Fatal(err)
		}
		var config struct {
			Extends string
			Files   []string
		}
		if err := readJSON(file, &config); err != nil || config.Extends != "./tsconfig.json" || !slices.Equal(config.Files, []string{"./w/a.ts"}) {
			t.Errorf("wrapper %+v %v", config, err)
		}
	})
	t.Run("sample", func(t *testing.T) {
		name := func(s string) string { return s }
		a := sample([]string{"a", "b", "c"}, 2, name)
		if b := sample([]string{"c", "b", "a"}, 2, name); len(a) != 2 || !slices.Equal(a, b) {
			t.Errorf("sample depends on the input order: %q %q", a, b)
		}
	})
	t.Run("rounds", func(t *testing.T) {
		p := pins{Subjects: []subject{{Name: "a"}, {Name: "b", Round: 2}}}
		if got := current(p); len(got) != 1 || got[0].Name != "b" {
			t.Errorf("current round %+v", got)
		}
		if got := current(pins{Subjects: p.Subjects[:1]}); len(got) != 1 {
			t.Errorf("first round %+v", got)
		}
		kept, err := earlier(p, []result{{Subject: "a", Digest: "x"}, {Subject: "b"}})
		if err != nil || len(kept) != 1 || kept[0].Digest != "x" {
			t.Errorf("earlier %+v %v", kept, err)
		}
		if _, err := earlier(p, nil); err == nil {
			t.Error("a missing earlier result passed")
		}
	})
	t.Run("bar", func(t *testing.T) {
		pass := func() []result {
			one := func() *tally {
				return &tally{Built: 30, WithSource: 30, SameFiles: 30, SameDiagnostics: 30, Detected: 29}
			}
			return []result{{Counts: map[string]*tally{"typescript": one()}}, {Counts: map[string]*tally{"javascript": one()}}}
		}
		if v, causes := verdict(pass()); v != "PASS" {
			t.Fatalf("%s %q", v, causes)
		}
		for name, edit := range map[string]func(*tally){
			"few targets":     func(c *tally) { c.WithSource, c.Detected = 19, 19 },
			"other files":     func(c *tally) { c.SameFiles-- },
			"other diagnosis": func(c *tally) { c.SameDiagnostics-- },
			"unread":          func(c *tally) { c.Errors++ },
			"weak control":    func(c *tally) { c.Detected = 25 },
		} {
			r := pass()
			edit(r[0].Counts["typescript"])
			if v, _ := verdict(r); v != "FAIL" {
				t.Errorf("%s passed", name)
			}
		}
		one := pass()
		one[0].Counts["javascript"] = one[1].Counts["javascript"]
		if v, _ := verdict(one[:1]); v != "FAIL" {
			t.Error("one subject passed")
		}
	})
	t.Run("reading", func(t *testing.T) {
		var results []result
		if err := readJSON("results.json", &results); err != nil {
			t.Fatal(err)
		}
		var p pins
		if err := readJSON("pins.json", &p); err != nil {
			t.Fatal(err)
		}
		if len(results) != len(p.Subjects) {
			t.Fatalf("%d results for %d pinned subjects", len(results), len(p.Subjects))
		}
		for i, r := range results {
			if r.Subject != p.Subjects[i].Name {
				t.Errorf("result %d is not of the pinned subject", i)
			}
			if r.Gate.Diagnostics > 0 && len(r.Counts) > 0 {
				t.Errorf("%s does not compile and is counted", r.Subject)
			}
		}
		raw, err := os.ReadFile(reading)
		if err != nil {
			t.Fatal(err)
		}
		v, _ := verdict(results)
		if first, _, _ := strings.Cut(string(raw), "\n"); first != "LP2-66b verdict: "+v {
			t.Errorf("the reading starts %q, the counts read %s", first, v)
		}
	})
}
