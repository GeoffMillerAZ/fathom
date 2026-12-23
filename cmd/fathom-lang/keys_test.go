package main

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
)

func TestKeysPrintsTheCatalogWithItsDigest(t *testing.T) {
	first, stderr, code := runCmd(t, "keys")
	if code != 0 {
		t.Fatalf("keys exit %d: %s", code, stderr)
	}
	if second, _, _ := runCmd(t, "keys"); second != first {
		t.Fatal("keys is not byte-stable")
	}
	if err := validator(t, "keys")([]byte(first)); err != nil {
		t.Fatal(err)
	}
	var got coverage.FactCatalog
	if err := json.Unmarshal([]byte(first), &got); err != nil {
		t.Fatal(err)
	}
	want, err := coverage.LoadFactCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if got.Digest != want.Digest || len(got.Keys) != len(want.Keys) {
		t.Fatalf("keys printed %s with %d keys, want %s with %d", got.Digest, len(got.Keys), want.Digest, len(want.Keys))
	}
	if _, _, code := runCmd(t, "keys", "extra"); code != 2 {
		t.Errorf("keys with a PATH exit %d, want 2", code)
	}
	if out, _, code := runCmd(t, "keys", "-h"); code != 0 || !strings.Contains(out, "fathom-lang keys") {
		t.Errorf("keys -h exit %d: %s", code, out)
	}
}

// keyCorpus is the committed fixture trees the gate reads.
func keyCorpus(t *testing.T) []string {
	t.Helper()
	packs, err := filepath.Glob(filepath.Join("..", "..", "internal", "extractor", "dialects", "*", "testdata"))
	if err != nil || len(packs) == 0 {
		t.Fatalf("no dialect fixtures: %v", err)
	}
	return append(packs, "testdata", filepath.Join("..", "..", "pkg", "lang", "testdata"))
}

type emittedKey struct{ surface, dialect, key, path string }

// emittedKeys runs extract, facts and resources over one tree. extract is read
// too because facts admits only part of what the readers write.
func emittedKeys(t *testing.T, root string) []emittedKey {
	t.Helper()
	var paths []string
	err := fs.WalkDir(os.DirFS(root), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			paths = append(paths, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var keys []emittedKey
	decode := func(into any, args ...string) {
		out, stderr, code := runCmd(t, args...)
		// A fixture that cannot be read exits 1 and still prints its document.
		if code == 2 || json.Unmarshal([]byte(out), into) != nil {
			t.Fatalf("%s over %s exit %d: %s", args[0], root, code, stderr)
		}
	}
	var extracted struct {
		Files []fileResult `json:"files"`
	}
	decode(&extracted, append([]string{"extract", "-root", root, "-walk", "-in-process"}, paths...)...)
	for _, file := range extracted.Files {
		if file.Result == nil {
			continue
		}
		for _, f := range file.Result.Facts {
			keys = append(keys, emittedKey{coverage.SurfaceFact, file.Result.Dialect, f.Key, file.Path})
		}
	}
	var facts factsReport
	decode(&facts, "facts", "-root", root)
	for _, file := range facts.Files {
		for _, f := range file.Facts {
			keys = append(keys, emittedKey{coverage.SurfaceFact, file.Dialect, f.Key, file.Path})
		}
	}
	var resources struct {
		Files []resourceResult `json:"files"`
	}
	decode(&resources, append([]string{"resources", "-root", root, "-in-process"}, paths...)...)
	for _, file := range append(resources.Files, facts.Resources...) {
		if file.Result == nil {
			continue
		}
		for _, r := range file.Result.Resources {
			dialect := r.Tool
			if dialect == "pulumi" {
				dialect = "pulumi-yaml"
			}
			for _, a := range r.Attrs {
				if a.Path != "" {
					keys = append(keys, emittedKey{coverage.SurfaceResourceAttribute, dialect, a.Path, file.Path})
				}
			}
		}
	}
	return keys
}

// The k8s readers for these write at ingest only, so no door output carries them.
func ingestOnlyKey(template string) bool {
	return template == "replicas" || strings.HasPrefix(template, "containers") || strings.HasPrefix(template, "initContainers")
}

func TestKeysCatalogCoversEveryEmittedKey(t *testing.T) {
	catalog, err := coverage.LoadFactCatalog()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var missing []string
	var lock sync.Mutex
	// The group returns only when every parallel tree has been read.
	t.Run("trees", func(t *testing.T) {
		for _, root := range keyCorpus(t) {
			t.Run(filepath.ToSlash(root), func(t *testing.T) {
				t.Parallel()
				keys := emittedKeys(t, root)
				lock.Lock()
				defer lock.Unlock()
				for _, k := range keys {
					entry, ok := catalog.Lookup(k.surface, k.dialect, k.key)
					if !ok {
						missing = append(missing, k.surface+" "+k.dialect+" "+k.key+" ("+filepath.ToSlash(filepath.Join(root, k.path))+")")
						continue
					}
					seen[entry.Surface+" "+entry.Template] = true
				}
			})
		}
	})
	slices.Sort(missing)
	for _, m := range slices.Compact(missing) {
		t.Errorf("missing from the fact-key catalog: %s", m)
	}
	// The other direction: a template no fixture reaches is unproven.
	for _, entry := range catalog.Keys {
		if !seen[entry.Surface+" "+entry.Template] && !ingestOnlyKey(entry.Template) {
			t.Errorf("no fixture reaches the catalog template %s", entry.Template)
		}
	}
}

func TestKeysCatalogListsEveryPackDeclaration(t *testing.T) {
	catalog, err := coverage.LoadFactCatalog()
	if err != nil {
		t.Fatal(err)
	}
	packs, err := filepath.Glob(filepath.Join("..", "..", "internal", "extractor", "dialects", "*", "doc.json"))
	if err != nil || len(packs) == 0 {
		t.Fatalf("no packs: %v", err)
	}
	for _, pack := range packs {
		var spec struct {
			Facts []struct {
				Key string `json:"key"`
				Map bool   `json:"map"`
			} `json:"facts"`
		}
		data, err := os.ReadFile(pack)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &spec); err != nil {
			t.Fatal(err)
		}
		dialect := filepath.Base(filepath.Dir(pack))
		for _, f := range spec.Facts {
			key := f.Key
			if f.Map {
				key += ".entry"
			}
			if _, ok := catalog.Lookup(coverage.SurfaceFact, dialect, key); !ok {
				t.Errorf("missing from the fact-key catalog: %s %s", dialect, key)
			}
		}
	}
}

func TestKeysCheckValidatesAStoredFactsOutput(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	bad := write("bad.json", `{"schema_version":1,"files":[{"path":"Dockerfile","dialect":"dockerfile",`+
		`"facts":[{"entity":"e","key":"docker.stage.index","value":"sentinel","line":4}]}]}`)
	out, stderr, code := runCmd(t, "keys", "-check", bad)
	if code != 1 || !strings.Contains(out, `"reason":"outside-range"`) || strings.Contains(out+stderr, "sentinel") {
		t.Fatalf("exit %d: %s%s", code, out, stderr)
	}
	if again, _, _ := runCmd(t, "keys", "-check", bad); again != out {
		t.Fatal("keys -check is not byte-stable")
	}
	for _, path := range []string{"", filepath.Join(dir, "none"), write("other.json", `{"sentinel":1}`)} {
		if out, stderr, code := runCmd(t, "keys", "-check", path); code != 2 || out != "" || strings.Contains(stderr, "sentinel") {
			t.Errorf("%q: exit %d: %s%s", path, code, out, stderr)
		}
	}
}

// The gate: no fixture output holds a value outside its domain. extract is held
// too, since facts admits only part of what the readers write.
func TestKeysCheckPassesEveryCorpusOutput(t *testing.T) {
	for _, root := range keyCorpus(t) {
		t.Run(filepath.ToSlash(root), func(t *testing.T) {
			t.Parallel()
			facts, stderr, code := runCmd(t, "facts", "-root", root, "-values")
			if code == 2 {
				t.Fatalf("facts: %s", stderr)
			}
			stored := filepath.Join(t.TempDir(), "facts.json")
			if err := os.WriteFile(stored, []byte(facts), 0o600); err != nil {
				t.Fatal(err)
			}
			if out, stderr, code := runCmd(t, "keys", "-check", stored); code != 0 {
				t.Errorf("facts exit %d: %s%s", code, out, stderr)
			} else if err := validator(t, "keys")([]byte(out)); err != nil {
				t.Errorf("schema: %v", err)
			}
			var paths []string
			if err := fs.WalkDir(os.DirFS(root), ".", func(p string, d fs.DirEntry, err error) error {
				if err == nil && d.Type().IsRegular() {
					paths = append(paths, p)
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
			extracted, stderr, code := runCmd(t, append([]string{"extract", "-root", root, "-walk", "-in-process"}, paths...)...)
			var report struct {
				Files []fileResult `json:"files"`
			}
			if code == 2 || json.Unmarshal([]byte(extracted), &report) != nil {
				t.Fatalf("extract exit %d: %s", code, stderr)
			}
			// The same files in the shape of a stored facts output.
			var files []factsFile
			for _, file := range report.Files {
				if file.Result != nil {
					files = append(files, factsFile{Path: file.Path, Dialect: file.Result.Dialect, Facts: file.Result.Facts})
				}
			}
			data, err := json.Marshal(factsReport{SchemaVersion: 1, Files: files})
			if err != nil {
				t.Fatal(err)
			}
			got, err := coverage.ValidateFacts(data)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range got.Violations {
				t.Errorf("%s:%d %s %s %s", v.Path, v.Line, v.Dialect, v.Key, v.Reason)
			}
		})
	}
}
