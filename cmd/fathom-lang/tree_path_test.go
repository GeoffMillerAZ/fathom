package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// LX-63: tracked names outside the written-operand grammar are literal data
// in every output form the binary writes. There is no DOT output on main.
var literalTreeNames = []string{
	"[...slug]", "(group)", "{a,b}", "#hash", "日本語", "two words",
	"won't", `say "hi"`, "a,b", `back\slash`,
}

func literalTreeRoot(t *testing.T) (string, []string) {
	t.Helper()
	root := t.TempDir()
	var pages []string
	for _, name := range literalTreeNames {
		dir := filepath.Join(root, "app", name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for file, src := range map[string]string{"page.ts": "import { u } from \"./util\";\n", "util.ts": "export const u = 1;\n"} {
			if err := os.WriteFile(filepath.Join(dir, file), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		pages = append(pages, "app/"+name+"/page.ts")
	}
	slices.Sort(pages)
	return root, pages
}

func TestTreePathDepsJSONRoundTrip(t *testing.T) {
	root, pages := literalTreeRoot(t)
	var out bytes.Buffer
	if err := cmdDeps(t.Context(), append([]string{"-root", root, "--"}, pages...), &out); err != nil {
		t.Fatalf("deps refused literal names: %v", err)
	}
	var doc struct {
		Files []struct {
			Path  string `json:"path"`
			Edges []struct {
				From, To, Resolution string
			} `json:"edges"`
		} `json:"files"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Files) != len(pages) {
		t.Fatalf("%d files for %d pages", len(doc.Files), len(pages))
	}
	for i, f := range doc.Files {
		want := strings.TrimSuffix(pages[i], "page.ts") + "util.ts"
		if f.Path != pages[i] || !slices.ContainsFunc(f.Edges, func(e struct{ From, To, Resolution string }) bool {
			return e.From == pages[i] && e.To == want && e.Resolution == "file"
		}) {
			t.Errorf("file %d does not round-trip %q -> %q: %+v", i, pages[i], want, f)
		}
	}

	out.Reset()
	if err := cmdDeps(t.Context(), append([]string{"-root", root, "-export", "--"}, pages...), &out); err != nil {
		t.Fatalf("deps -export: %v", err)
	}
	var pairs []dependencyPair
	if err := json.Unmarshal(out.Bytes(), &pairs); err != nil {
		t.Fatal(err)
	}
	for _, page := range pages {
		want := dependencyPair{
			From: dependencyUnit{"repo", page},
			To:   dependencyUnit{"repo", strings.TrimSuffix(page, "page.ts") + "util.ts"},
		}
		if !slices.Contains(pairs, want) {
			t.Errorf("export lacks %+v", want)
		}
	}
}

func TestTreePathRowsRoundTrip(t *testing.T) {
	root, pages := literalTreeRoot(t)
	var out, errw bytes.Buffer
	args := append([]string{"extract", "-in-process", "-rows", "-root", root, "--"}, pages...)
	if code := run(t.Context(), args, strings.NewReader(""), &out, &errw); code != 0 {
		t.Fatalf("extract -rows exit %d: %s", code, errw.String())
	}
	seen := map[string]bool{}
	scanner := bufio.NewScanner(&out)
	scanner.Buffer(nil, 1<<20)
	for scanner.Scan() {
		var row map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			t.Fatal(err)
		}
		if p, ok := row["path"].(string); ok {
			seen[p] = true
		}
	}
	for _, page := range pages {
		if !seen[page] {
			t.Errorf("rows lack literal path %q", page)
		}
	}
}

func TestTreePathPathFilterInventory(t *testing.T) {
	for _, name := range literalTreeNames {
		p := "app/" + name + "/page.ts"
		if !validPathFilterTreePath(p) {
			t.Errorf("tree path %q refused", p)
		}
	}
	for _, p := range []string{".git/config", "a/.git/x", "a\x00b", "a\x7fb", "a\u0080b", "a\u0085b", "a\u009fb", "a/../b", "."} {
		if validPathFilterTreePath(p) {
			t.Errorf("tree path %q admitted", p)
		}
	}
	// Map entries are written operands and keep their grammar.
	if validPathFilterPath("app/[...slug]/page.ts") {
		t.Error("map-entry grammar widened")
	}
}
