package deps_test

// TestCUEDepsNative compares the closure of each file's edges with the files the
// cue binary reads for its package: a file is a native edge when a reference to
// nothing added to it makes cue eval of the package directory fail. Every file
// the binary builds in the package directory is judged.
//
// It is opt-in. FATHOM_CUE_MODULES lists module roots (colon separated, scratch
// copies only: files are rewritten and restored). FATHOM_CUE_OUT is a JSON
// Lines file holding one finished case per line, so a second run goes on from
// there. Sample rule: package directories sorted, every k-th, at most 15 a
// module.
//
// TestCUEDepsRecorded replays the recorded answers for the hand-written module
// testdata/cue-native without cue. To record them again, run the test above on
// a copy of that folder with FATHOM_CUE_OUT naming testdata/cue-native.jsonl,
// removed first.

import (
	"bufio"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const cueNativeSample = 15

type cueCase struct {
	Module  string    `json:"module"`
	Dir     string    `json:"dir"`
	Skipped string    `json:"skipped,omitempty"`
	Native  []string  `json:"native,omitempty"`
	Files   []cueRead `json:"files,omitempty"`
}

// cueRead is one judged file. Native counts its native edges.
type cueRead struct {
	Path     string   `json:"path"`
	Complete bool     `json:"complete"`
	Native   int      `json:"native"`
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
	var missed, wrong, cases int
	for _, root := range strings.Split(modules, ":") {
		name := filepath.Base(root)
		var complete, selected, native, found, sources int
		dirs, files, byPath := cueLoad(t, root)
		step := max(1, (len(dirs)+cueNativeSample-1)/cueNativeSample)
		candidates := slices.Clone(files)
		if !slices.Contains(candidates, "cue.mod/module.cue") {
			candidates = append(candidates, "cue.mod/module.cue")
		}
		// Embedded files that are not CUE are probed too.
		for _, f := range files {
			for _, e := range byPath[f].Edges {
				if e.Kind == deps.KindEmbed && !slices.Contains(candidates, e.To) {
					candidates = append(candidates, e.To)
				}
			}
		}
		for _, f := range files {
			if len(byPath[f].Unknowns) == 0 && f != "cue.mod/module.cue" {
				sources++
			}
		}
		for i := 0; i < len(dirs); i += step {
			dir := dirs[i]
			c, ok := done[name+" "+dir]
			if !ok {
				c = cueCase{Module: name, Dir: dir}
				cueNativeCase(t, root, &c, byPath, candidates)
				line, err := json.Marshal(c)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := out.Write(append(line, '\n')); err != nil {
					t.Fatal(err)
				}
			}
			if c.Skipped != "" {
				t.Logf("%s %s skipped %s", name, dir, c.Skipped)
				continue
			}
			cases++
			for _, f := range c.Files {
				selected++
				wrong += len(f.Wrong)
				if !f.Complete {
					continue
				}
				complete++
				native += f.Native
				found += f.Found
				if len(f.Missing) > 0 {
					missed++
				}
			}
		}
		t.Logf("| %s | %d/%d | %d | %d | %d/%d |", name, complete, selected, native, found, sources, len(files))
	}
	t.Logf("cases %d wrong %d complete files that miss %d", cases, wrong, missed)
	if cases == 0 || wrong != 0 || missed != 0 {
		t.Errorf("want 0 wrong edges and 0 complete files that miss: %d wrong, %d missing", wrong, missed)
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
			// A text embed accepts any bytes, so a file that is not CUE is removed.
			if path.Ext(f) != ".cue" {
				err = os.Remove(name)
			} else {
				err = os.WriteFile(name, append(slices.Clone(src), "\nzzBroken: zzNothing\n"...), 0o644)
			}
			if err != nil {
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
	probe(candidates)
	slices.Sort(native)
	c.Native = native
	c.Files = cueJudge(c.Dir, native, reads)
}

// cueLoad lists the package directories and CUE files of a module, and what the
// reader reads of each file.
func cueLoad(t *testing.T, root string) (dirs, files []string, byPath map[string]deps.FileDeps) {
	packages := map[string]map[string]bool{}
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
				packages[dir] = map[string]bool{}
			}
			packages[dir][string(m[1])] = true
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for dir, pkgs := range packages {
		if len(pkgs) == 1 {
			dirs = append(dirs, dir)
		}
	}
	slices.Sort(dirs)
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
	byPath = map[string]deps.FileDeps{}
	for _, r := range reads {
		byPath[r.Path] = r
	}
	return dirs, files, byPath
}

// cueJudge compares what each file of dir reaches with its native files.
func cueJudge(dir string, native []string, reads map[string]deps.FileDeps) []cueRead {
	var out []cueRead
	for _, f := range native {
		if path.Dir(f) != dir || path.Ext(f) != ".cue" {
			continue
		}
		file := cueRead{Path: f, Complete: len(reads[f].Unknowns) == 0}
		for _, u := range reads[f].Unknowns {
			file.Unknowns = append(file.Unknowns, string(u.Code))
		}
		slices.Sort(file.Unknowns)
		file.Unknowns = slices.Compact(file.Unknowns)
		reached, queue := map[string]bool{f: true}, []string{f}
		for len(queue) > 0 {
			r := reads[queue[0]]
			queue = queue[1:]
			for _, e := range r.Edges {
				if !reached[e.To] {
					reached[e.To] = true
					queue = append(queue, e.To)
				}
			}
		}
		for _, to := range native {
			if to == f {
				continue
			}
			file.Native++
			if reached[to] {
				file.Found++
			} else {
				file.Missing = append(file.Missing, to)
			}
		}
		for to := range reached {
			if to != f && !slices.Contains(native, to) {
				file.Wrong = append(file.Wrong, to)
			}
		}
		slices.Sort(file.Wrong)
		slices.Sort(file.Missing)
		out = append(out, file)
	}
	slices.SortFunc(out, func(a, b cueRead) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// TestCUEDepsRecorded is the gate's half of TestCUEDepsNative: the native files
// are what cue v0.17.1 answered, and the reader must still reach them.
func TestCUEDepsRecorded(t *testing.T) {
	recorded, err := os.ReadFile("testdata/cue-native.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	dirs, _, reads := cueLoad(t, "testdata/cue-native")
	var replayed []string
	complete, incomplete := 0, 0
	for _, line := range strings.Split(strings.TrimSpace(string(recorded)), "\n") {
		var c cueCase
		if err := json.Unmarshal([]byte(line), &c); err != nil {
			t.Fatal(err)
		}
		replayed = append(replayed, c.Dir)
		got := cueJudge(c.Dir, c.Native, reads)
		if !reflect.DeepEqual(got, c.Files) {
			t.Errorf("%s: read %+v, recorded %+v", c.Dir, got, c.Files)
		}
		for _, f := range got {
			if !f.Complete {
				incomplete++
				continue
			}
			complete++
			if len(f.Wrong) > 0 || len(f.Missing) > 0 {
				t.Errorf("%s reads complete: wrong %v missing %v", f.Path, f.Wrong, f.Missing)
			}
		}
	}
	slices.Sort(replayed)
	if !slices.Equal(replayed, dirs) || complete == 0 || incomplete == 0 {
		t.Errorf("replayed %v of %v, %d complete, %d incomplete", replayed, dirs, complete, incomplete)
	}
}
