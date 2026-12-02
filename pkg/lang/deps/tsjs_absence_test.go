package deps_test

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// LX-61 census and native check. Opt-in: it needs the pinned JavaScript
// subjects checked out outside the repository and the pinned Node binary.
//
//	FATHOM_DEP_TSJS_ABSENCE=<dir holding one clean checkout per subject name>
//	FATHOM_DEP_TSJS_NODE=<absolute path of the pinned node binary>
//	FATHOM_DEP_TSJS_ABSENCE_OUT=<census JSON to write> (optional)
//	FATHOM_DEP_TSJS_ABSENCE_BEFORE=<census JSON from the previous reader> (optional)
//
// The native check links every tracked package identity into a root
// node_modules, the way a workspace installation would, and asks Node to
// resolve each site the reader calls external. Every link is removed and the
// checkout is proved clean again before the test returns.

const tsjsAbsenceMinimumGraded = 200

type tsjsAbsenceSite struct {
	Subject, File, Raw string
	Line               int
	Class              string // external, file, builtin or unknown:<code>
	Pinned             bool
}

type tsjsAbsenceCensus struct {
	Files    map[string]int
	Complete map[string]int
	Sites    []tsjsAbsenceSite
}

func tsjsAbsenceBare(raw string) bool {
	return raw != "" && !strings.HasPrefix(raw, ".") && !strings.HasPrefix(raw, "/") &&
		!strings.HasPrefix(raw, "#") && !strings.Contains(raw, ":")
}

// tsjsAbsenceSites classifies every bare-specifier site once. An edge
// outranks the external-unpinned unknown that accompanies it.
func tsjsAbsenceSites(subject string, files []deps.FileDeps) []tsjsAbsenceSite {
	var out []tsjsAbsenceSite
	for _, f := range files {
		seen := make(map[string]int)
		add := func(s tsjsAbsenceSite) {
			key := fmt.Sprintf("%d\x00%s", s.Line, s.Raw)
			if i, ok := seen[key]; ok {
				if strings.HasPrefix(out[i].Class, "unknown:") && !strings.HasPrefix(s.Class, "unknown:") {
					out[i] = s
				}
				return
			}
			seen[key] = len(out)
			out = append(out, s)
		}
		for _, e := range f.Edges {
			if e.Kind != deps.KindImport || !tsjsAbsenceBare(e.Raw) {
				continue
			}
			class := "file"
			switch {
			case strings.HasPrefix(e.To, "node:"):
				class = "builtin"
			case e.Resolution == deps.ResolvedExternal:
				class = "external"
			}
			add(tsjsAbsenceSite{subject, f.Path, e.Raw, e.Line, class, e.Version != ""})
		}
		for _, u := range f.Unknowns {
			if u.Code == deps.UnknownExternalUnpinned || !tsjsAbsenceBare(u.Raw) {
				continue
			}
			add(tsjsAbsenceSite{subject, f.Path, u.Raw, u.Line, "unknown:" + string(u.Code), false})
		}
	}
	slices.SortFunc(out, func(a, b tsjsAbsenceSite) int {
		return cmp.Or(cmp.Compare(a.Subject, b.Subject), cmp.Compare(a.File, b.File),
			cmp.Compare(a.Line, b.Line), cmp.Compare(a.Raw, b.Raw))
	})
	return out
}

func TestTSJSAbsenceCensus(t *testing.T) {
	root := os.Getenv("FATHOM_DEP_TSJS_ABSENCE")
	if root == "" {
		t.Skip("set FATHOM_DEP_TSJS_ABSENCE and FATHOM_DEP_TSJS_NODE to census the pinned JavaScript subjects")
	}
	root = tsjsRequiredPath(t, "FATHOM_DEP_TSJS_ABSENCE")
	node := tsjsRequiredPath(t, "FATHOM_DEP_TSJS_NODE")
	data, err := os.ReadFile(filepath.Join(tsjsOracleDir, "pins.json"))
	if err != nil {
		t.Fatal(err)
	}
	var pins struct {
		Node     string
		Subjects []tsjsSubject
	}
	if err := json.Unmarshal(data, &pins); err != nil {
		t.Fatal(err)
	}
	if version, err := exec.CommandContext(t.Context(), node, "--version").Output(); err != nil || strings.TrimSpace(string(version)) != pins.Node {
		t.Fatalf("node %q is not the pinned %s: %v", version, pins.Node, err)
	}
	t.Run("control", func(t *testing.T) { tsjsAbsenceControl(t, node) })

	census := tsjsAbsenceCensus{Files: map[string]int{}, Complete: map[string]int{}}
	reader := &deps.Reader{}
	for _, s := range pins.Subjects {
		if s.Dialect != "javascript" {
			continue
		}
		checkout := filepath.Join(root, s.Name)
		files := tsjsReadCorpus(t, reader, checkout, s.Dialect, tsjsSelection(t, s, checkout))
		census.Files[s.Name] = len(files)
		for _, f := range files {
			if f.Complete {
				census.Complete[s.Name]++
			}
		}
		census.Sites = append(census.Sites, tsjsAbsenceSites(s.Name, files)...)
	}
	if out := os.Getenv("FATHOM_DEP_TSJS_ABSENCE_OUT"); out != "" {
		if err := os.WriteFile(out, asJSON(t, census), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	tsjsAbsenceReport(t, census)

	graded, violations := 0, 0
	for _, s := range pins.Subjects {
		if s.Dialect != "javascript" {
			continue
		}
		var external []tsjsAbsenceSite
		for _, site := range census.Sites {
			if site.Subject == s.Name && site.Class == "external" {
				external = append(external, site)
			}
		}
		g, v := tsjsAbsenceNative(t, node, s, filepath.Join(root, s.Name), external)
		graded, violations = graded+g, violations+v
		t.Logf("LX-61 native %s: %d external sites, %d graded, %d select a tracked tree file", s.Name, len(external), g, v)
	}
	verdict := "PASSED"
	switch {
	case violations != 0:
		verdict = "FAILED"
		t.Errorf("%d external sites select a tracked tree file under pinned Node", violations)
	case graded < tsjsAbsenceMinimumGraded:
		verdict = "INCONCLUSIVE"
	}
	t.Logf("LX-61 native verdict: %s (%d graded, %d violations, minimum %d)", verdict, graded, violations, tsjsAbsenceMinimumGraded)
}

func tsjsAbsenceReport(t *testing.T, after tsjsAbsenceCensus) {
	t.Helper()
	for _, name := range slices.Sorted(maps.Keys(after.Files)) {
		t.Logf("LX-61 complete %s: %d of %d files", name, after.Complete[name], after.Files[name])
	}
	classes := make(map[string]int)
	for _, s := range after.Sites {
		classes[s.Subject+" "+s.Class]++
	}
	for _, k := range slices.Sorted(maps.Keys(classes)) {
		t.Logf("LX-61 sites %s: %d", k, classes[k])
	}
	file := os.Getenv("FATHOM_DEP_TSJS_ABSENCE_BEFORE")
	if file == "" {
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var before tsjsAbsenceCensus
	if err := json.Unmarshal(data, &before); err != nil {
		t.Fatal(err)
	}
	key := func(s tsjsAbsenceSite) string {
		return fmt.Sprintf("%s\x00%s\x00%d\x00%s", s.Subject, s.File, s.Line, s.Raw)
	}
	now := make(map[string]tsjsAbsenceSite, len(after.Sites))
	for _, s := range after.Sites {
		now[key(s)] = s
	}
	moves := make(map[string]int)
	for _, s := range before.Sites {
		if s.Class != "external" {
			continue
		}
		next, ok := now[key(s)]
		class := "missing"
		if ok {
			class = next.Class
		}
		moves[s.Subject+" external -> "+class]++
		moves["all external -> "+class]++
	}
	for _, k := range slices.Sorted(maps.Keys(moves)) {
		t.Logf("LX-61 transition %s: %d", k, moves[k])
	}
	for _, name := range slices.Sorted(maps.Keys(before.Files)) {
		t.Logf("LX-61 complete before %s: %d of %d files", name, before.Complete[name], before.Files[name])
	}
}

// tsjsAbsenceResolver asks Node for each site through require and import
// resolution from the importing file. It prints one JSON line per site.
const tsjsAbsenceResolver = `
import fs from 'node:fs';
import { createRequire } from 'node:module';
import { pathToFileURL, fileURLToPath } from 'node:url';
const sites = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const out = [];
for (const s of sites) {
  const r = { resolved: [], missing: 0, other: [] };
  try { r.resolved.push(createRequire(s.file).resolve(s.raw)); }
  catch (e) { if (e.code === 'MODULE_NOT_FOUND') r.missing++; else r.other.push(String(e.code)); }
  try {
    const url = import.meta.resolve(s.raw, pathToFileURL(s.file).href);
    if (url.startsWith('file:')) r.resolved.push(fileURLToPath(url));
  } catch (e) { if (e.code === 'ERR_MODULE_NOT_FOUND') r.missing++; else r.other.push(String(e.code)); }
  out.push(r);
}
process.stdout.write(JSON.stringify(out));
`

type tsjsAbsenceAnswer struct {
	Resolved []string
	Missing  int
	Other    []string
}

func tsjsAbsenceResolve(t *testing.T, node, dir string, sites []map[string]string) []tsjsAbsenceAnswer {
	t.Helper()
	scratch := t.TempDir()
	script := filepath.Join(scratch, "resolve.mjs")
	input := filepath.Join(scratch, "sites.json")
	if err := os.WriteFile(script, []byte(tsjsAbsenceResolver), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, asJSON(t, sites), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), node, "--experimental-import-meta-resolve", script, input)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "NODE_PATH=", "NODE_OPTIONS=")
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("pinned node: %v", err)
	}
	var answers []tsjsAbsenceAnswer
	if err := json.Unmarshal(b, &answers); err != nil || len(answers) != len(sites) {
		t.Fatalf("pinned node answers: %v (%d for %d sites)", err, len(answers), len(sites))
	}
	return answers
}

// tsjsAbsenceLink installs one root link per tracked package identity. It
// returns a cleanup that removes the links and the root node_modules.
func tsjsAbsenceLink(t *testing.T, dir string, tracked []string) func() {
	t.Helper()
	modules := filepath.Join(dir, "node_modules")
	if _, err := os.Lstat(modules); err == nil {
		t.Fatalf("%s already has a root node_modules", dir)
	}
	cleanup := func() {
		if err := os.RemoveAll(modules); err != nil {
			t.Error(err)
		}
	}
	owners := make(map[string][]string)
	for _, file := range tracked {
		if filepath.Base(file) != "package.json" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			continue
		}
		var m struct{ Name string }
		if json.Unmarshal(data, &m) != nil || m.Name == "" || strings.Contains(m.Name, "..") {
			continue
		}
		owners[m.Name] = append(owners[m.Name], filepath.Dir(file))
	}
	for name, dirs := range owners {
		if len(dirs) != 1 {
			// An ambiguous identity has no single installation target.
			t.Logf("identity %s is tracked %d times; not linked", name, len(dirs))
			continue
		}
		link := filepath.Join(modules, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(link), 0o700); err != nil {
			cleanup()
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(dir, dirs[0]), link); err != nil {
			cleanup()
			t.Fatal(err)
		}
	}
	return cleanup
}

func tsjsAbsenceTracked(t *testing.T, dir string) []string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", "ls-files", "-z")
	cmd.Dir = dir
	b, err := cmd.Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	var out []string
	for name := range strings.SplitSeq(strings.TrimSuffix(string(b), "\x00"), "\x00") {
		if name != "" {
			out = append(out, filepath.FromSlash(name))
		}
	}
	return out
}

// tsjsAbsenceGrade counts graded sites and those whose Node answer is a
// tracked file of dir. A site is graded when Node gave a definite answer.
func tsjsAbsenceGrade(t *testing.T, node, dir string, sites []tsjsAbsenceSite) (graded, violations int) {
	t.Helper()
	if len(sites) == 0 {
		return 0, 0
	}
	tracked := tsjsAbsenceTracked(t, dir)
	inTree := make(map[string]bool, len(tracked))
	for _, f := range tracked {
		inTree[f] = true
	}
	cleanup := tsjsAbsenceLink(t, dir, tracked)
	defer cleanup()
	requests := make([]map[string]string, 0, len(sites))
	for _, s := range sites {
		requests = append(requests, map[string]string{"file": filepath.Join(dir, filepath.FromSlash(s.File)), "raw": s.Raw})
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i, answer := range tsjsAbsenceResolve(t, node, dir, requests) {
		if len(answer.Resolved) == 0 && answer.Missing == 0 {
			t.Logf("ungraded %s:%d %q: %v", sites[i].File, sites[i].Line, sites[i].Raw, answer.Other)
			continue
		}
		graded++
		for _, file := range answer.Resolved {
			resolved, err := filepath.EvalSymlinks(file)
			if err != nil {
				continue
			}
			rel, err := filepath.Rel(real, resolved)
			if err == nil && inTree[rel] {
				violations++
				t.Logf("violation %s:%d %q selects %s", sites[i].File, sites[i].Line, sites[i].Raw, filepath.ToSlash(rel))
				break
			}
		}
	}
	return graded, violations
}

func tsjsAbsenceNative(t *testing.T, node string, s tsjsSubject, dir string, sites []tsjsAbsenceSite) (int, int) {
	t.Helper()
	graded, violations := tsjsAbsenceGrade(t, node, dir, sites)
	tsjsSelection(t, s, dir) // links removed: the checkout is clean again
	return graded, violations
}

// tsjsAbsenceControl proves the native check can see the defect: with a
// workspace installation link in place, Node selects the member's tracked
// file for the specifier the previous JavaScript reader called external.
func tsjsAbsenceControl(t *testing.T, node string) {
	dir := t.TempDir()
	files := map[string]string{
		"package.json":                 `{"private":true,"workspaces":["packages/*"]}`,
		"packages/member/package.json": `{"name":"@invented/locality","main":"index.js"}`,
		"packages/member/index.js":     "module.exports = 1;\n",
		"main.js":                      "require('@invented/locality');\n",
	}
	for name, content := range files {
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "."}} {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = dir
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, b)
		}
	}
	site := tsjsAbsenceSite{File: "main.js", Raw: "@invented/locality", Line: 1, Class: "external"}
	if graded, violations := tsjsAbsenceGrade(t, node, dir, []tsjsAbsenceSite{site}); graded != 1 || violations != 1 {
		t.Fatalf("native control: graded %d, violations %d; want the member file selected", graded, violations)
	}
	got, err := (&deps.Reader{}).ReadFile(t.Context(), os.DirFS(dir), deps.Input{Path: "main.js"}, []byte(files["main.js"]))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range tsjsAbsenceSites("control", []deps.FileDeps{got}) {
		if s.Class == "external" {
			t.Fatalf("reader calls the workspace member external: %+v", got)
		}
	}
}
