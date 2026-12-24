package deps_test

// TestCUEDepsNative compares the closure of one file's edges with the files the
// cue binary reads for its package: a file is a native edge when a reference to
// nothing added to it makes cue eval of the package directory fail.
//
// It is opt-in. FATHOM_CUE_MODULES lists module roots (colon separated, scratch
// copies only: files are rewritten and restored). FATHOM_CUE_OUT is a JSON
// Lines file holding one finished case per line, so a second run goes on from
// there. Sample rule: package directories sorted, every k-th, at most 15 a
// module.

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const cueNativeSample = 15

type cueCase struct {
	Module   string   `json:"module"`
	Dir      string   `json:"dir"`
	Seed     string   `json:"seed"`
	Skipped  string   `json:"skipped,omitempty"`
	Native   int      `json:"native"`
	Sources  int      `json:"sources"` // native edges other than the module file
	Found    int      `json:"found"`
	Wrong    []string `json:"wrong,omitempty"`
	Missing  []string `json:"missing,omitempty"`
	Unknowns []string `json:"unknowns,omitempty"`
}

var cuePackageClause = regexp.MustCompile(`(?m)^package ([A-Za-z][A-Za-z0-9_]*)`)

func TestCUEDepsNative(t *testing.T) {
	modules, outName := os.Getenv("FATHOM_CUE_MODULES"), os.Getenv("FATHOM_CUE_OUT")
	if modules == "" || outName == "" {
		t.Skip("opt-in: set FATHOM_CUE_MODULES and FATHOM_CUE_OUT")
	}
	done := map[string]cueCase{}
	if f, err := os.Open(outName); err == nil {
		for s := bufio.NewScanner(f); s.Scan(); {
			var c cueCase
			if json.Unmarshal(s.Bytes(), &c) == nil {
				done[c.Module+" "+c.Dir] = c
			}
		}
		f.Close()
	}
	out, err := os.OpenFile(outName, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	var native, found, wrong, cases int
	for _, root := range strings.Split(modules, ":") {
		name := filepath.Base(root)
		var files []string
		packages := map[string]map[string]string{} // dir -> package -> first file
		if err := fs.WalkDir(os.DirFS(root), ".", func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.IsDir() && p != "." {
				if _, stat := os.Stat(filepath.Join(root, p, "cue.mod")); stat == nil {
					return fs.SkipDir // another module
				}
			}
			if err != nil || !d.Type().IsRegular() || path.Ext(p) != ".cue" {
				return err
			}
			files = append(files, p)
			base := path.Base(p)
			if strings.Contains("/"+p, "/cue.mod/") || strings.Contains("/"+p, "/testdata/") || strings.Contains("/"+p, "/_") ||
				strings.HasPrefix(base, ".") || strings.HasSuffix(p, "_test.cue") || strings.HasSuffix(p, "_tool.cue") {
				return nil
			}
			src, err := os.ReadFile(filepath.Join(root, p))
			if m := cuePackageClause.FindSubmatch(src); m != nil {
				dir := path.Dir(p)
				if packages[dir] == nil {
					packages[dir] = map[string]string{}
				}
				if packages[dir][string(m[1])] == "" {
					packages[dir][string(m[1])] = p
				}
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		var dirs []string
		for dir, pkgs := range packages {
			if len(pkgs) == 1 {
				dirs = append(dirs, dir)
			}
		}
		slices.Sort(dirs)
		step := max(1, (len(dirs)+cueNativeSample-1)/cueNativeSample)
		reader, err := deps.New()
		if err != nil {
			t.Fatal(err)
		}
		inputs := make([]deps.Input, 0, len(files))
		for _, f := range files {
			inputs = append(inputs, deps.Input{Path: f})
		}
		reads, err := reader.ReadFiles(t.Context(), os.DirFS(root), inputs)
		if err != nil {
			t.Fatal(err)
		}
		byPath := map[string]deps.FileDeps{}
		for _, r := range reads {
			byPath[r.Path] = r
		}
		candidates := slices.Clone(files)
		if !slices.Contains(candidates, "cue.mod/module.cue") {
			candidates = append(candidates, "cue.mod/module.cue")
		}
		for i := 0; i < len(dirs); i += step {
			dir := dirs[i]
			c, ok := done[name+" "+dir]
			if !ok {
				c = cueCase{Module: name, Dir: dir}
				for _, f := range packages[dir] {
					c.Seed = f
				}
				cueNativeCase(t, root, &c, byPath, candidates)
				line, err := json.Marshal(c)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := out.Write(append(line, '\n')); err != nil {
					t.Fatal(err)
				}
			}
			if c.Skipped == "" {
				cases++
				native += c.Native
				found += c.Found
				wrong += len(c.Wrong)
			}
		}
	}
	t.Logf("cases %d native edges %d found %d wrong %d", cases, native, found, wrong)
	if cases == 0 || wrong != 0 || float64(found) < 0.95*float64(native) {
		t.Errorf("want 0 wrong and at least 0.95 of native edges: %d wrong, %d of %d", wrong, found, native)
	}
}

func cueNativeCase(t *testing.T, root string, c *cueCase, reads map[string]deps.FileDeps, candidates []string) {
	eval := func() bool {
		cmd := exec.CommandContext(t.Context(), "cue", "eval", "./"+c.Dir)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "CUE_REGISTRY=none")
		return cmd.Run() == nil
	}
	if !eval() {
		c.Skipped = "eval-fails-unbroken"
		return
	}
	reached, queue := map[string]bool{c.Seed: true}, []string{c.Seed}
	for len(queue) > 0 {
		r := reads[queue[0]]
		queue = queue[1:]
		for _, u := range r.Unknowns {
			c.Unknowns = append(c.Unknowns, r.Path+" "+string(u.Code))
		}
		for _, e := range r.Edges {
			if !reached[e.To] {
				reached[e.To] = true
				queue = append(queue, e.To)
			}
		}
	}
	slices.Sort(c.Unknowns)
	c.Unknowns = slices.Compact(c.Unknowns)
	// A missing reference fails only a file that is built, and two do not cancel, so a set that evaluates holds no
	// native edge and a failing set is halved.
	var native []string
	var probe func([]string)
	probe = func(set []string) {
		saved := make([][]byte, len(set))
		for i, f := range set {
			name := filepath.Join(root, f)
			src, err := os.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			saved[i] = src
			if err := os.WriteFile(name, append(slices.Clone(src), "\nzzBroken: zzNothing\n"...), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		ok := eval()
		for i, f := range set {
			if err := os.WriteFile(filepath.Join(root, f), saved[i], 0o644); err != nil {
				t.Fatal(err)
			}
		}
		switch {
		case ok:
		case len(set) == 1:
			native = append(native, set[0])
		default:
			probe(set[:len(set)/2])
			probe(set[len(set)/2:])
		}
	}
	probe(slices.DeleteFunc(slices.Clone(candidates), func(f string) bool { return f == c.Seed }))
	delete(reached, c.Seed)
	c.Native = len(native)
	for _, f := range native {
		if f != "cue.mod/module.cue" {
			c.Sources++
		}
		if reached[f] {
			c.Found++
		} else {
			c.Missing = append(c.Missing, f)
		}
	}
	for f := range reached {
		if !slices.Contains(native, f) {
			c.Wrong = append(c.Wrong, f)
		}
	}
	slices.Sort(c.Wrong)
	slices.Sort(c.Missing)
}
