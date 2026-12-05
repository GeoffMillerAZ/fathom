package deps_test

// LX-68 (issue 433): needs -check with -entry and -declared. The check lists
// the provider with its own walk and calls every regular file proven (kept
// by the view), declared, or unexplained; a pruned target is absent, not a
// stopper; and without the three options the report is what it was.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// checkTree is a module with a consumer cmd/app that imports lib/a, a
// command lib/tool nothing imports (an entry) that imports lib/c and embeds
// lib/tool/assets/x.txt, and files no Go import reaches.
func checkTree(t *testing.T) string {
	t.Helper()
	return needsTree(t, map[string]string{
		"go.mod":                 needsMod,
		"cmd/app/main.go":        "package main\n\nimport \"example.com/needs/lib/a\"\n\nfunc main() { a.A() }\n",
		"lib/a/a.go":             "package a\n\nfunc A() {}\n",
		"lib/a/README.md":        "a\n",
		"lib/b/b.go":             "package b\n\nfunc B() {}\n",
		"lib/c/c.go":             "package c\n\nfunc C() {}\n",
		"lib/tool/main.go":       "package main\n\nimport (\n\t_ \"embed\"\n\n\t\"example.com/needs/lib/c\"\n)\n\n//go:embed assets/x.txt\nvar x string\n\nfunc main() { c.C() }\n",
		"lib/tool/default.pgo":   "pgo\n",
		"lib/tool/main_test.go":  "package main\n",
		"lib/tool/assets/x.txt":  "x\n",
		"lib/.hidden/notes.txt":  "n\n",
		"lib/_under/u.go":        "package under\n",
		"lib/a/testdata/in.json": "{}\n",
	})
}

func checkOpt(declared string, entries ...string) deps.NeedsOptions {
	return deps.NeedsOptions{Provider: "lib", Entries: entries, Declared: []byte(declared), Check: true}
}

const checkDeclared = "lib/a/README.md\tread by a script\n" +
	"lib/b/b.go\tbuilt by hand\n" +
	"lib/a/a.go\talso imported\n" +
	"lib/tool/main_test.go\ta test someone runs\n" +
	"lib/.hidden/notes.txt\tnotes\n" +
	"lib/_under/u.go\tunder\n" +
	"lib/a/testdata/in.json\tfixture\n"

func TestNeedsCheckPass(t *testing.T) {
	root := checkTree(t)
	got := needsRun(t, root, checkOpt(checkDeclared, "lib/tool"))
	c := got.Check
	if c == nil {
		t.Fatal("no check object under Check")
	}
	if c.Verdict != deps.NeedsPass || !got.Complete {
		t.Fatalf("verdict %q complete %v, stoppers %+v, check %+v", c.Verdict, got.Complete, got.Stoppers, c)
	}
	// Proven: lib/a/a.go (import), the entry's main.go, default.pgo and the
	// embed target, lib/c/c.go (reached from the entry).
	kept := needsKept(got)
	for _, p := range []string{"lib/a/a.go", "lib/tool/main.go", "lib/tool/default.pgo", "lib/tool/assets/x.txt", "lib/c/c.go"} {
		if _, ok := kept[p]; !ok {
			t.Errorf("%s not kept: %v", p, kept)
		}
	}
	if kept["lib/tool/main.go"] != deps.NeedsUnit+"/"+deps.NeedsSelected {
		t.Errorf("entry file kept as %q, want a selected unit member", kept["lib/tool/main.go"])
	}
	for _, k := range got.Kept {
		if k.Path == "lib/tool/main.go" && (len(k.Chain) != 1 || k.Chain[0].Kind != deps.NeedsEntry || k.Chain[0].File != "lib/tool") {
			t.Errorf("entry chain %+v, want one step of kind entry on lib/tool", k.Chain)
		}
		if k.Path == "lib/c/c.go" && (len(k.Chain) != 2 || k.Chain[0].Kind != deps.NeedsEntry) {
			t.Errorf("lib/c chain %+v, want the entry step then the import", k.Chain)
		}
	}
	if !slices.ContainsFunc(got.Reaches, func(r deps.NeedsReach) bool { return r.Kind == deps.NeedsEntry && r.To == "lib/tool" }) {
		t.Errorf("no entry reach to lib/tool: %+v", got.Reaches)
	}
	if c.Counts.Files != 11 || c.Counts.Proven != 5 || c.Counts.Declared != 6 || c.Counts.DeclaredGo != 3 || c.Counts.Redundant != 1 ||
		c.Counts.Unexplained != 0 || c.Counts.Absent != 0 || c.Counts.FailedDeclarations != 0 {
		t.Errorf("counts %+v", c.Counts)
	}
	if want := []string{"lib/_under/u.go", "lib/b/b.go", "lib/tool/main_test.go"}; !slices.Equal(c.DeclaredGo, want) {
		t.Errorf("declared_go %v, want %v", c.DeclaredGo, want)
	}
	if len(c.RedundantDeclarations) != 1 || c.RedundantDeclarations[0] != (deps.NeedsDeclaration{Path: "lib/a/a.go", Reason: "also imported", Line: 3}) {
		t.Errorf("redundant %+v", c.RedundantDeclarations)
	}
	if len(c.Declared) != 6 || c.Declared[0].Path != "lib/.hidden/notes.txt" || c.Declared[0].Line != 5 || c.Declared[0].Reason != "notes" {
		t.Errorf("declared %+v", c.Declared)
	}
}

func checkVerdict(t *testing.T, root string, opt deps.NeedsOptions) *deps.NeedsCheck {
	t.Helper()
	got := needsRun(t, root, opt)
	if got.Check == nil {
		t.Fatal("no check object")
	}
	return got.Check
}

func TestNeedsCheckUnexplained(t *testing.T) {
	root := checkTree(t)
	for _, p := range []string{"lib/a/stray.txt", "lib/a/stray_test.go", "lib/new/n.txt", "lib/.claude/s.md", "lib/a/testdata/extra.json"} {
		writeFile(t, root, p, "s\n")
	}
	c := checkVerdict(t, root, checkOpt(checkDeclared, "lib/tool"))
	want := []string{"lib/.claude/s.md", "lib/a/stray.txt", "lib/a/stray_test.go", "lib/a/testdata/extra.json", "lib/new/n.txt"}
	if c.Verdict != deps.NeedsFail || !slices.Equal(c.Unexplained, want) || c.Counts.Unexplained != 5 {
		t.Errorf("verdict %q unexplained %v, want fail %v", c.Verdict, c.Unexplained, want)
	}
}

// R1: a stray non-test Go file in a kept directory is a member of its unit:
// proven, not unexplained.
func TestNeedsCheckStrayGoFileIsProven(t *testing.T) {
	root := checkTree(t)
	writeFile(t, root, "lib/a/stray.go", "package a\n")
	c := checkVerdict(t, root, checkOpt(checkDeclared, "lib/tool"))
	if c.Verdict != deps.NeedsPass {
		t.Errorf("verdict %q, %+v: the unit rule proves a stray Go file (R1)", c.Verdict, c)
	}
}

func TestNeedsCheckAbsent(t *testing.T) {
	cases := []struct {
		name, remove, kind, path string
		entry                    bool
	}{
		{"pruned import", "lib/c", deps.NeedsImport, "lib/c", false},
		{"pruned embed", "lib/tool/assets", deps.NeedsEmbed, "lib/tool/assets/x.txt", false},
		{"missing entry", "lib/tool", deps.NeedsEntry, "lib/tool", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := checkTree(t)
			if err := os.RemoveAll(filepath.Join(root, tc.remove)); err != nil {
				t.Fatal(err)
			}
			declared := checkDeclared
			if tc.entry {
				declared = strings.ReplaceAll(declared, "lib/tool/main_test.go\ta test someone runs\n", "")
			}
			got := needsRun(t, root, checkOpt(declared, "lib/tool"))
			c := got.Check
			if c.Verdict != deps.NeedsFail || len(c.Absent) != 1 || c.Absent[0].Kind != tc.kind || c.Absent[0].Path != tc.path {
				t.Fatalf("verdict %q absent %+v stoppers %+v, want fail with one %s absent %s", c.Verdict, c.Absent, got.Stoppers, tc.kind, tc.path)
			}
			if !got.Complete || len(got.Stoppers) != 0 {
				t.Errorf("absent target kept as a stopper: complete %v %+v", got.Complete, got.Stoppers)
			}
			// Without -check the same tree reads a stopper.
			plain := needsRun(t, root, deps.NeedsOptions{Provider: "lib", Entries: []string{"lib/tool"}})
			want := deps.NeedsU2Unresolved
			if tc.kind == deps.NeedsEmbed {
				want = deps.NeedsU4Embed
			}
			if plain.Complete || plain.Check != nil || !slices.ContainsFunc(plain.Stoppers, func(s deps.NeedsStopper) bool { return s.Cause == want }) {
				t.Errorf("without -check: complete %v, stoppers %+v, want a %s", plain.Complete, plain.Stoppers, want)
			}
		})
	}
}

// A U2 into a provider directory that still holds a non-test Go file is a
// stopper, never absent.
func TestNeedsCheckU2WithGoFileStaysAStopper(t *testing.T) {
	root := checkTree(t)
	writeFile(t, root, "lib/c/c.go", "package c\n\nimport \"example.com/needs/lib/c/sub\"\n")
	writeFile(t, root, "lib/c/sub/x.go", "//go:build ignore\n\npackage sub\n")
	got := needsRun(t, root, checkOpt(checkDeclared+"lib/c/sub/x.go\tx\n", "lib/tool"))
	if got.Check.Verdict == deps.NeedsPass || len(got.Check.Absent) != 0 {
		t.Errorf("verdict %q absent %+v stoppers %+v", got.Check.Verdict, got.Check.Absent, got.Stoppers)
	}
}

func TestNeedsCheckUnproven(t *testing.T) {
	for _, mut := range []struct{ name, file, body string }{
		{"replace", "go.mod", needsMod + "\nreplace example.com/x => ./x\n"},
		{"go.work", "go.work", "go 1.24\n\nuse .\n"},
	} {
		t.Run(mut.name, func(t *testing.T) {
			root := checkTree(t)
			writeFile(t, root, mut.file, mut.body)
			writeFile(t, root, "lib/a/stray.txt", "s\n")
			got := needsRun(t, root, checkOpt(checkDeclared, "lib/tool"))
			c := got.Check
			if c.Verdict != deps.NeedsUnproven || len(c.Unexplained) != 0 || got.Complete {
				t.Errorf("verdict %q unexplained %v complete %v, want unproven and nothing called unexplained", c.Verdict, c.Unexplained, got.Complete)
			}
		})
	}
}

func TestNeedsCheckFailedDeclarations(t *testing.T) {
	root := checkTree(t)
	if err := os.Symlink("a", filepath.Join(root, "lib/alink")); err != nil {
		t.Fatal(err)
	}
	lines := []struct{ line, why string }{
		{"lib/a/README.md\tagain", "duplicate"},
		{"lib/a/gone.txt\tno file", "no provider file"},
		{"lib/a\ta directory", "directory"},
		{"lib/alink/a.go\tthrough a link", "symbolic link"},
		{"lib/a/README.md", "no reason"},
		{"lib/a/README.md\t", "no reason"},
		{"lib/a/README.md\tcr\r", "carriage return"},
		{"../lib/a/a.go\tup", "clean"},
		{"/lib/a/a.go\tabsolute", "clean"},
		{"lib/./a/a.go\tdot", "clean"},
		{"cmd/app/main.go\toutside", "provider"},
	}
	declared := checkDeclared + "lib/alink\tthe link\n"
	for _, l := range lines {
		declared += l.line + "\n"
	}
	got := needsRun(t, root, checkOpt(declared, "lib/tool"))
	c := got.Check
	if c.Verdict != deps.NeedsFail || len(c.FailedDeclarations) != len(lines)+1 {
		t.Fatalf("verdict %q failed %d %+v", c.Verdict, len(c.FailedDeclarations), c.FailedDeclarations)
	}
	// The symlink line itself fails too (a path through, or being, a link).
	for i, f := range c.FailedDeclarations {
		if i == 0 {
			if f.Line != 8 || !strings.Contains(f.Why, "symbolic link") {
				t.Errorf("line 8: %+v", f)
			}
			continue
		}
		want := lines[i-1]
		if f.Line != 8+i || !strings.Contains(f.Why, want.why) {
			t.Errorf("failed declaration %d %+v, want line %d naming %q", i, f, 8+i, want.why)
		}
	}
}

func TestNeedsCheckSymlinks(t *testing.T) {
	root := checkTree(t)
	for name, target := range map[string]string{
		"lib/ok":       "a",           // holds a proven file
		"lib/okfile":   "a/README.md", // a declared file
		"lib/nothing":  "b/none",      // nothing
		"lib/out":      "../cmd/app",  // outside the provider
		"lib/abs":      "/etc",        // absolute
		"lib/a/parent": "..",          // the provider itself holds proven files
	} {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	c := checkVerdict(t, root, checkOpt(checkDeclared, "lib/tool"))
	want := []string{"lib/abs", "lib/nothing", "lib/out"}
	if c.Verdict != deps.NeedsFail || !slices.Equal(c.Unexplained, want) || c.Counts.Symlinks != 6 {
		t.Errorf("verdict %q unexplained %v symlinks %d, want %v", c.Verdict, c.Unexplained, c.Counts.Symlinks, want)
	}
}

func TestNeedsCheckUsage(t *testing.T) {
	root := checkTree(t)
	for name, opt := range map[string]deps.NeedsOptions{
		"entry outside the provider": checkOpt("", "cmd/app"),
		"entry is a file":            checkOpt("", "lib/a/a.go"),
		"entry not clean":            checkOpt("", "../lib/a"),
		"declared without check":     {Provider: "lib", Declared: []byte("lib/a/a.go\tx\n")},
	} {
		if _, err := deps.Needs(t.Context(), os.DirFS(root), opt); !errors.Is(err, deps.ErrNeedsInput) {
			t.Errorf("%s: err %v, want ErrNeedsInput", name, err)
		}
	}
}

// E5: without -check, -entry and -declared the report has no check object,
// and the JSON is the same bytes as before (no "check" key).
func TestNeedsCheckAbsentWithoutFlags(t *testing.T) {
	root := checkTree(t)
	got := needsRun(t, root, deps.NeedsOptions{Provider: "lib"})
	b, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if got.Check != nil || strings.Contains(string(b), `"check"`) {
		t.Errorf("check present without -check: %s", b)
	}
}

// B6: the check is sorted and the same bytes on a second run.
func TestNeedsCheckDeterministic(t *testing.T) {
	root := checkTree(t)
	writeFile(t, root, "lib/z.txt", "z\n")
	writeFile(t, root, "lib/a/m.txt", "m\n")
	var first []byte
	for i := range 2 {
		got := needsRun(t, root, checkOpt(checkDeclared, "lib/tool"))
		b, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = b
		} else if string(b) != string(first) {
			t.Error("a second run differs")
		}
		if !slices.IsSorted(got.Check.Unexplained) {
			t.Errorf("unexplained not sorted: %v", got.Check.Unexplained)
		}
	}
}

// B6: the check's walk is bounded by MaxFiles; reaching it is a stopper.
func TestNeedsCheckWalkLimit(t *testing.T) {
	root := checkTree(t)
	opt := checkOpt(checkDeclared, "lib/tool")
	opt.MaxFiles = 11 // the module walk reads 10 files; the provider holds 11
	got := needsRun(t, root, opt)
	if got.Check.Verdict != deps.NeedsPass {
		t.Fatalf("verdict %q under a limit that holds: %+v", got.Check.Verdict, got.Stoppers)
	}
	writeFile(t, root, "lib/a/testdata/more/1.json", "{}\n")
	got = needsRun(t, root, opt)
	if got.Check.Verdict != deps.NeedsUnproven || !slices.Contains(got.Limits.Reached, "max_files") {
		t.Errorf("verdict %q reached %v, want unproven at max_files", got.Check.Verdict, got.Limits.Reached)
	}
}

func writeFile(t *testing.T, root, name, body string) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
