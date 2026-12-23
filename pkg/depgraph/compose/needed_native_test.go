package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// The LP2-66a harness. The fixture part always runs, against a committed
// listing that the pinned compiler wrote with
// calibration/oracles/lang-library/lp2-66a/list.cjs. The corpus part is
// opt-in: FATHOM_LP266A names a directory that holds subjects/primary/NAME,
// the checkouts calibration/oracles/deps-tsjs/prepare.py makes, and
// ts/package/lib/typescript.js, the pinned compiler.

type neededNative struct {
	Source []string `json:"source"`
	Config []string `json:"config"`
}

func neededTree(t *testing.T, root string) (func(string) (Needed, error), []string) {
	t.Helper()
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	repo, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repo.Close() })
	limits := Limits{Entries: 1 << 18, Files: 1 << 17, Bytes: 1 << 30, FileBytes: 4 << 20}
	tree, b, err := Load(context.Background(), repo, LoadOptions{ReadOptions: ReadOptions{Kinds: NeededKinds(), Limits: limits, Reader: reader}})
	if err != nil {
		t.Fatal(err)
	}
	return func(target string) (Needed, error) { return ComputeNeeded(repo.FS(), tree, b, target) }, tree.Inventory
}

// neededDiff is the files the set lacks and the files it adds.
func neededDiff(got Needed, native neededNative, target string) (missing, extra []string) {
	want := map[string]bool{}
	for _, p := range slices.Concat(native.Source, native.Config) {
		want[p] = true
	}
	delete(want, target)
	for _, f := range got.Files {
		if !want[f.Path] {
			extra = append(extra, f.Path)
		}
		delete(want, f.Path)
	}
	for p := range want {
		missing = append(missing, p)
	}
	slices.Sort(missing)
	return missing, extra
}

type neededCount struct {
	Targets    int `json:"targets"`
	Complete   int `json:"complete"`
	WithSource int `json:"complete_with_source"`
	Equal      int `json:"equal"`
	Differ     int `json:"differ"`
	NoListing  int `json:"no_listing"`
}

func (c *neededCount) add(o neededCount) {
	c.Targets += o.Targets
	c.Complete += o.Complete
	c.WithSource += o.WithSource
	c.Equal += o.Equal
	c.Differ += o.Differ
	c.NoListing += o.NoListing
}

func TestNeededFilesAgreeWithCompilerListing(t *testing.T) {
	t.Run("fixture", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join("testdata", "needed", "listing.json"))
		if err != nil {
			t.Fatal(err)
		}
		var listing map[string]neededNative
		if err := json.Unmarshal(raw, &listing); err != nil || len(listing) == 0 {
			t.Fatalf("listing: %d targets, %v", len(listing), err)
		}
		compute, _ := neededTree(t, filepath.Join("testdata", "needed", "tree"))
		for target, native := range listing {
			got, err := compute(target)
			if err != nil {
				t.Fatal(err)
			}
			missing, extra := neededDiff(got, native, target)
			if got.Set != NeededComplete || len(missing)+len(extra) > 0 {
				t.Errorf("%s: set %s missing %q extra %q stoppers %+v", target, got.Set, missing, extra, got.Stoppers)
			}
		}
	})
	t.Run("corpus", neededCorpus)
}

func neededCorpus(t *testing.T) {
	work := os.Getenv("FATHOM_LP266A")
	if work == "" {
		t.Skip("FATHOM_LP266A not set")
	}
	oracle := filepath.Join("..", "..", "..", "calibration", "oracles")
	raw, err := os.ReadFile(filepath.Join(oracle, "deps-tsjs", "pins.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pins struct {
		Subjects []struct {
			Name     string
			Prefixes []string
			Suffixes []string
		}
	}
	if err := json.Unmarshal(raw, &pins); err != nil {
		t.Fatal(err)
	}
	byLanguage := map[string]*neededCount{"typescript": {}, "javascript": {}}
	subjects := 0
	for _, subject := range pins.Subjects {
		root := filepath.Join(work, "subjects", "primary", subject.Name)
		compute, inventory := neededTree(t, root)
		results := map[string]Needed{}
		complete := []string{}
		counts := map[string]*neededCount{"typescript": {}, "javascript": {}}
		language := func(p string) string {
			if strings.Contains(path.Ext(p), "t") {
				return "typescript"
			}
			return "javascript"
		}
		for _, p := range inventory {
			if !slices.ContainsFunc(subject.Prefixes, func(x string) bool { return strings.HasPrefix(p, x) }) ||
				!slices.Contains(subject.Suffixes, path.Ext(p)) {
				continue
			}
			got, err := compute(p)
			if err != nil {
				t.Fatal(err)
			}
			counts[language(p)].Targets++
			if got.Set == NeededComplete {
				complete, results[p] = append(complete, p), got
			}
		}
		targets := filepath.Join(t.TempDir(), "targets.json")
		data, err := json.Marshal(complete)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(targets, data, 0o600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("node", filepath.Join(oracle, "lang-library", "lp2-66a", "list.cjs"),
			filepath.Join(work, "ts", "package", "lib", "typescript.js"), root, targets)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: the compiler listing failed: %v: %s", subject.Name, err, stderr.String())
		}
		var listing map[string]*neededNative
		if err := json.Unmarshal(out, &listing); err != nil {
			t.Fatal(err)
		}
		for _, p := range complete {
			c, native := counts[language(p)], listing[p]
			if native == nil {
				c.NoListing++
				t.Errorf("%s %s: complete with no compiler listing", subject.Name, p)
				continue
			}
			c.Complete++
			if len(native.Source) > 0 {
				c.WithSource++
			}
			missing, extra := neededDiff(results[p], *native, p)
			if len(missing)+len(extra) == 0 {
				c.Equal++
				continue
			}
			c.Differ++
			t.Errorf("%s %s: missing %q extra %q", subject.Name, p, missing, extra)
		}
		used := false
		for name, c := range counts {
			if c.Targets > 0 {
				t.Logf("%s %s %+v", subject.Name, name, *c)
				byLanguage[name].add(*c)
				used = used || c.Complete > 0
			}
		}
		if used {
			subjects++
		}
	}
	var all neededCount
	for name, c := range byLanguage {
		t.Logf("total %s %+v", name, *c)
		all.add(*c)
		if c.Complete < 30 || c.WithSource < 10 {
			t.Errorf("%s: %d complete targets, %d with a source file, want 30 and 10", name, c.Complete, c.WithSource)
		}
	}
	t.Logf("total %+v from %d subjects", all, subjects)
	if all.Complete < 100 || all.WithSource < 50 || subjects < 2 {
		t.Errorf("%d complete targets, %d with a source file, from %d subjects", all.Complete, all.WithSource, subjects)
	}
}
