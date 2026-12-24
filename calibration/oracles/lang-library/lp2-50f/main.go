// Command oracle grades the semver candidate of fathom-lang review against
// golang.org/x/exp/apidiff.
//
//	go run . -fathom BIN -work DIR   measures the pairs of pins.json
//	go run . -cases DIR              writes apidiff's verdict per test case
//
// A measured module pair is saved in DIR/results and is not measured again.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/token"
	"go/types"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/exp/apidiff"
	"golang.org/x/tools/go/packages"
)

// notCompared marks a package that did not type-check on one side.
const notCompared = "not-compared"

type surfaceName struct{ Name string }

type surfaceChange struct {
	Path, Answer string
	Reasons      []string
	Removed      []surfaceName
}

type pair struct {
	Package      string   `json:"package"`
	Old          string   `json:"old"`
	New          string   `json:"new"`
	Changed      bool     `json:"changed"`
	Incompatible bool     `json:"incompatible"`
	Answer       string   `json:"answer"`
	Reasons      []string `json:"reasons,omitempty"`
	Removed      int      `json:"removed"`
	Missed       []string `json:"missed,omitempty"`
}

func main() {
	fathom := flag.String("fathom", "", "fathom-lang binary")
	work := flag.String("work", "", "temporary folder")
	cases := flag.String("cases", "", "testdata/surface folder")
	flag.Parse()
	var err error
	if *cases != "" {
		err = gradeCases(*cases)
	} else {
		err = measure(*fathom, *work)
	}
	if err != nil {
		log.Fatal(err)
	}
}

func load(dir string) (map[string]*types.Package, map[string]bool, error) {
	cfg := &packages.Config{Dir: dir, Mode: packages.NeedName | packages.NeedTypes | packages.NeedImports | packages.NeedDeps,
		Env: append(os.Environ(), "GOFLAGS=-mod=mod -p=3", "GOWORK=off"), Fset: token.NewFileSet()}
	got, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, nil, err
	}
	out, broken := map[string]*types.Package{}, map[string]bool{}
	for _, p := range got {
		if p.Name == "main" || slices.Contains(strings.Split(p.PkgPath, "/"), "internal") {
			continue
		}
		if len(p.Errors) != 0 || p.Types == nil {
			broken[p.PkgPath] = true
			continue
		}
		out[p.PkgPath] = p.Types
	}
	return out, broken, nil
}

func incompatible(r apidiff.Report) bool {
	return slices.ContainsFunc(r.Changes, func(c apidiff.Change) bool { return !c.Compatible })
}

func gradeCases(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var out strings.Builder
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		var sides [2]map[string]*types.Package
		for i, side := range []string{"old", "new"} {
			tmp, err := os.MkdirTemp("", "case")
			if err != nil {
				return err
			}
			defer os.RemoveAll(tmp)
			if err := os.CopyFS(tmp, os.DirFS(filepath.Join(dir, e.Name(), side))); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte("module p\n\ngo 1.26\n"), 0o644); err != nil {
				return err
			}
			if sides[i], _, err = load(tmp); err != nil {
				return err
			}
		}
		verdict := "none"
		switch {
		case sides[0]["p"] == nil || sides[1]["p"] == nil:
			verdict = "not-compared"
		default:
			r := apidiff.Changes(sides[0]["p"], sides[1]["p"])
			if incompatible(r) {
				verdict = "incompatible"
			} else if len(r.Changes) != 0 {
				verdict = "compatible"
			}
		}
		fmt.Fprintf(&out, "%s %s\n", e.Name(), verdict)
	}
	return os.WriteFile(filepath.Join(dir, "apidiff.txt"), []byte(out.String()), 0o644)
}

// fetch copies one module version into dir, writable.
func fetch(work, module, version string) (string, error) {
	dir := filepath.Join(work, "src", strings.ReplaceAll(module, "/", "_")+"@"+version)
	// A load may rewrite go.mod, so each pair reads a fresh copy.
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	cmd := exec.Command("go", "mod", "download", "-json", module+"@"+version)
	cmd.Dir = work
	raw, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("download %s@%s: %w: %s", module, version, err, raw)
	}
	var got struct{ Dir string }
	if err := json.Unmarshal(raw, &got); err != nil {
		return "", err
	}
	if err := os.CopyFS(dir, os.DirFS(got.Dir)); err != nil {
		return "", err
	}
	if err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.Chmod(p, 0o755)
		}
		return os.Chmod(p, 0o644)
	}); err != nil {
		return "", err
	}
	return dir, nil
}

func measure(fathom, work string) error {
	raw, err := os.ReadFile("pins.json")
	if err != nil {
		return err
	}
	var pins map[string][]string
	if err := json.Unmarshal(raw, &pins); err != nil {
		return err
	}
	results := filepath.Join(work, "results")
	for _, d := range []string{results, filepath.Join(work, "src")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return err
		}
	}
	var all []pair
	for _, module := range slices.Sorted(func(yield func(string) bool) {
		for m := range pins {
			if !yield(m) {
				return
			}
		}
	}) {
		versions := pins[module]
		for i := 1; i < len(versions); i++ {
			saved := filepath.Join(results, strings.ReplaceAll(module, "/", "_")+"@"+versions[i]+".json")
			var got []pair
			if raw, err := os.ReadFile(saved); err == nil {
				if err := json.Unmarshal(raw, &got); err != nil {
					return err
				}
			} else {
				if got, err = modulePair(fathom, work, module, versions[i-1], versions[i]); err != nil {
					log.Printf("%s %s: %v", module, versions[i], err)
					continue
				}
				raw, err := json.Marshal(got)
				if err != nil {
					return err
				}
				if err := os.WriteFile(saved, raw, 0o644); err != nil {
					return err
				}
				log.Printf("%s %s: %d packages", module, versions[i], len(got))
			}
			all = append(all, got...)
		}
	}
	var kept strings.Builder
	for _, p := range all {
		if p.Changed || p.Answer == "major" || p.Answer == "minor" || p.Answer == notCompared {
			raw, err := json.Marshal(p)
			if err != nil {
				return err
			}
			kept.Write(append(raw, '\n'))
		}
	}
	if err := os.WriteFile(filepath.Join(work, "pairs.jsonl"), []byte(kept.String()), 0o644); err != nil {
		return err
	}
	report(all)
	return nil
}

func modulePair(fathom, work, module, oldVersion, newVersion string) ([]pair, error) {
	var dirs [2]string
	var sides [2]map[string]*types.Package
	broken := map[string]bool{}
	for i, v := range []string{oldVersion, newVersion} {
		var err error
		if dirs[i], err = fetch(work, module, v); err != nil {
			return nil, err
		}
	}
	// review runs first: loading may rewrite go.mod.
	cmd := exec.Command(fathom, "review", dirs[0], dirs[1])
	cmd.Env = append(os.Environ(), "GOMAXPROCS=3")
	raw, runErr := cmd.Output()
	var review struct {
		Hazards struct{ Semver []surfaceChange }
	}
	if err := json.Unmarshal(raw, &review); err != nil {
		return nil, fmt.Errorf("review: %v: %w", runErr, err)
	}
	for i := range dirs {
		got, bad, err := load(dirs[i])
		if err != nil {
			return nil, err
		}
		sides[i] = got
		for p := range bad {
			broken[p] = true
		}
	}
	answers := map[string]surfaceChange{}
	for _, c := range review.Hazards.Semver {
		p := module
		if c.Path != "." {
			p += "/" + c.Path
		}
		answers[p] = c
	}
	names := map[string]bool{}
	for _, side := range sides {
		for p := range side {
			names[p] = true
		}
	}
	out := []pair{}
	for name := range broken {
		out = append(out, pair{Package: name, Old: oldVersion, New: newVersion, Answer: notCompared})
	}
	for name := range names {
		if broken[name] {
			continue
		}
		got := pair{Package: name, Old: oldVersion, New: newVersion, Answer: "none"}
		c, read := answers[name]
		if read {
			got.Answer, got.Reasons = c.Answer, c.Reasons
		}
		before, after := sides[0][name], sides[1][name]
		switch {
		case before == nil:
			got.Changed = true
		case after == nil:
			got.Changed, got.Incompatible = true, true
		default:
			r := apidiff.Changes(before, after)
			got.Changed, got.Incompatible = len(r.Changes) != 0, incompatible(r)
		}
		if before != nil {
			for _, n := range before.Scope().Names() {
				if !token.IsExported(n) || after != nil && after.Scope().Lookup(n) != nil {
					continue
				}
				got.Removed++
				if !slices.ContainsFunc(c.Removed, func(s surfaceName) bool { return s.Name == n }) {
					got.Missed = append(got.Missed, n)
				}
			}
		}
		out = append(out, got)
	}
	slices.SortFunc(out, func(a, b pair) int { return strings.Compare(a.Package, b.Package) })
	return out, nil
}

func report(all []pair) {
	var changed, incompat, compat, removed, names, missed, definite, major, minor, wrong int
	answers, reasons := map[string]int{}, map[string]int{}
	skipped := 0
	for _, p := range all {
		if p.Answer == notCompared {
			skipped++
			continue
		}
		isMajor, isMinor := p.Answer == "major", p.Answer == "minor"
		// Every major and minor is graded, also on a pair apidiff reads unchanged.
		if isMajor {
			major++
		}
		if isMinor {
			minor++
		}
		if isMajor && !p.Incompatible || isMinor && p.Incompatible {
			wrong++
			fmt.Printf("WRONG %s %s %s\n", p.Package, p.New, p.Answer)
		}
		names += p.Removed
		missed += len(p.Missed)
		if len(p.Missed) != 0 {
			fmt.Printf("MISSED %s %s %s %v\n", p.Package, p.New, p.Answer, p.Missed)
		}
		if !p.Changed {
			continue
		}
		changed++
		if p.Incompatible {
			incompat++
		} else {
			compat++
		}
		if p.Removed > 0 {
			removed++
		}
		answers[p.Answer]++
		if isMajor || isMinor {
			definite++
		}
		for _, r := range p.Reasons {
			reasons[r]++
		}
	}
	fmt.Printf("compared %d\nnot compared %d\nchanged %d\nincompatible %d\ncompatible %d\nwith removed name %d\n", len(all)-skipped, skipped, changed, incompat, compat, removed)
	fmt.Printf("major %d minor %d wrong %d\nremoved names %d missed %d\n", major, minor, wrong, names, missed)
	fmt.Printf("definite %d of %d\nanswers %v\nreasons %v\n", definite, changed, answers, reasons)
}
