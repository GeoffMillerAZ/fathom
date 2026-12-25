package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// localPathForms are the argument forms of the verbs that do not read "[-root ROOT] NAME". X is the target, a
// relative name. Every verb also runs the default forms, so a new verb is covered without a line here.
var localPathForms = map[string][]string{
	"at":                     {"-root ROOT X:1", "-root ROOT -in-process X:1"},
	"window":                 {"-root ROOT X:1", "-root ROOT -in-process X:1"},
	"segment":                {"-root ROOT -in-process X"},
	"outline":                {"-root ROOT -in-process X", "-root ROOT -format json X"},
	"extract":                {"-root ROOT -in-process X", "-root ROOT -rows X", "-root ROOT -walk good.go", "-archive X", "-root ROOT -siblings X good.go"},
	"resources":              {"-root ROOT -in-process X", "-root ROOT -module X good.go"},
	"pack":                   {"-root ROOT -at X:1", "-root ROOT -diff X"},
	"find":                   {"-root ROOT F", "-root X F"},
	"delta":                  {"-root ROOT X good.go", "-root ROOT good.go X"},
	"treedelta":              {"X tree", "tree X", "-symbols -graph -locks -facts X X"},
	"review":                 {"X tree", "tree X", "-base ROOT -diff X", "-base X -diff good.go", "-catalog X tree tree"},
	"needs":                  {"-root ROOT -provider X", "-root X -provider good.go", "-root ROOT -target X", "-root ROOT -provider good.go -entry X", "-root ROOT -provider good.go -check -declared X", "-root ROOT -provider good.go -package-record X"},
	"prepare-package-record": {"-root ROOT -provider X -go /nonexistent -out OUT", "-root X -provider tree -go /nonexistent -out OUT"},
	"pathfilters":            {"--map X --root ROOT", "--map good.go --root ROOT X", "--map good.go --root X"},
	"boundaries":             {"--rules X --root ROOT", "--rules good.go --root ROOT X", "--rules good.go --root X"},
	"closure":                {"-root ROOT X", "-root X good.go", "-reverse -go-packages -root ROOT X"},
	"paths":                  {"-root ROOT X good.go", "-root X good.go good.go"},
	"deps":                   {"-root ROOT X", "-root X good.go", "-tree -root X -companion out"},
	"keys":                   {"-check X"},
	"contract":               {"-catalog X"},
	"catalog":                {"diff X X", "import -dir out X", "import -dir X -region r X"},
	"interface":              {"-root ROOT X", "-base X tree", "-root X tree"},
	"rows":                   {"-file X"},
	"schema":                 {"X"},
	"dialects":               {"-pack X"},
	"capabilities":           {"-pack X"},
}

var localPathDefaults = []string{"-root ROOT X", "-root ROOT", "-root X", "X"}

// localPathTree is a temporary root holding a readable file, an unreadable file, an unreadable directory and a
// directory. It is the working directory of the test, so a verb without -root reads under it too.
func localPathTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, d := range []string{"tree", "adir", "lockeddir"} {
		if err := os.Mkdir(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, mode := range map[string]os.FileMode{"good.go": 0o644, "tree/good.go": 0o644, "locked.go": 0} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("package a\n\nfunc F() {}\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(root, "lockeddir"), 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(root, "lockeddir"), 0o755) })
	t.Chdir(root)
	return root
}

// localPathRead is a form that reads X, and what its output must say about a missing and an unreadable X. The text
// proves the form got as far as the read. An empty want leaves that target to the sweep.
type localPathRead struct{ form, missing, locked string }

// opened is the form of an open or read error: the path under the root and the class.
func opened(form string) localPathRead {
	return localPathRead{form, "missing.go: no such file", "locked.go: permission denied"}
}

var localPathReads = map[string][]localPathRead{
	"at":                     {opened("-root ROOT X:1"), opened("-root ROOT -in-process X:1")},
	"window":                 {opened("-root ROOT X:1"), opened("-root ROOT -in-process X:1")},
	"outline":                {opened("-root ROOT X"), opened("-root ROOT -in-process X")},
	"segment":                {opened("-root ROOT X"), opened("-root ROOT -in-process X")},
	"check":                  {opened("-root ROOT X")},
	"extract":                {opened("-root ROOT X"), opened("-root ROOT -in-process X"), opened("-root ROOT -rows X"), opened("-root ROOT -siblings X good.go"), opened("-archive X")},
	"resources":              {opened("-root ROOT X"), opened("-root ROOT -in-process X"), {"-root ROOT -module X", "missing.go: no such file", ""}},
	"delta":                  {opened("-root ROOT X good.go"), opened("-root ROOT good.go X")},
	"review":                 {opened("-catalog X tree tree"), opened("-base tree -diff X")},
	"needs":                  {opened("-root ROOT -provider tree -check -declared X")},
	"pack":                   {opened("-root ROOT -diff X"), {"-root ROOT -at X:1", `"reason":"not-in-tree"`, `"reason":"unreadable"`}},
	"boundaries":             {opened("--rules X --root ROOT")},
	"pathfilters":            {opened("--map X --root ROOT")},
	"keys":                   {opened("-check X")},
	"contract":               {opened("-catalog X")},
	"catalog":                {opened("diff X X"), opened("import -dir OUT v1=X"), {"import -dir OUT -region us-east-1 X", "missing.go: no such file", "locked.go: permission denied"}},
	"lockfile":               {opened("X")},
	"receipt":                {opened("-base tree -diff X")},
	"mutants":                {opened("-root ROOT X")},
	"align":                  {opened("-path F.go X good.go good.go")},
	"splice":                 {opened("-path a.go X good.go good.go")},
	"interface":              {opened("-root ROOT X")},
	"gitlab":                 {opened("-root ROOT X")},
	"prepare-package-record": {{"-root X -provider tree -go /nonexistent -out OUT", "missing.go: no such file", ""}},
	// These report a file they could not read as a gap row, not as an error text.
	"cite":     {{"-root ROOT -defines X#main.F", `"ground": "unread-file"`, `"ground": "unread-file"`}, opened("-claims X")},
	"resolve":  {{"-root ROOT X#F", `"reason": "no-such-file"`, `"reason": "unreadable"`}},
	"closure":  {{"-root ROOT X", "missing.go was not read", ""}},
	"stoppers": {{"-root ROOT X", "missing.go was not read", ""}},
	"affected": {{"-root ROOT X", "\"not_in_tree\": [\n    \"missing.go\"", "locked.go was not read"}},
	"paths":    {{"-root ROOT X good.go", `"not-in-tree"`, ""}},
	"deps":     {{"-root ROOT X", `"path": "missing.go"`, `"path": "locked.go"`}},
}

// localPathReadsNone are the verbs with no form that reads a named file and says so: they take a tree, a name, a
// record on standard input or nothing.
var localPathReadsNone = []string{
	"agent-config", "annotate", "bisect", "callfit", "callkeys", "capabilities", "commands", "cycles", "dialects", "dossier", "envjoin", "facts",
	"find", "ignored", "inventory", "licences", "links", "mentions", "occurrences", "owners", "roles", "rollup", "rows", "sbom",
	"schema", "serve", "tasks", "treedelta", "unused-exports",
}

func localPathVerbs(t *testing.T) []string {
	t.Helper()
	names := map[string]bool{}
	for _, v := range dispatchVerbs(readMain(t)) {
		names[v] = true
	}
	for v := range verbs {
		names[v] = true
	}
	sorted := make([]string, 0, len(names))
	for v := range names {
		sorted = append(sorted, v)
	}
	sort.Strings(sorted)
	return sorted
}

// runLocalPath runs verb in form with X the target and returns both outputs. It fails the test when either holds
// the root or the operating system's text, or when the run made the missing file.
func runLocalPath(t *testing.T, root, outDir, verb, form, x string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{verb}
	for _, a := range strings.Fields(form) {
		switch {
		case a == "ROOT":
			a = root
		case a == "OUT":
			a = filepath.Join(outDir, "out")
		case a == "X" || strings.HasPrefix(a, "X:") || strings.HasPrefix(a, "X#"):
			a = x + a[1:]
		case a == "v1=X":
			a = "v1=" + x
		}
		args = append(args, a)
	}
	var out, errw bytes.Buffer
	run(context.Background(), args, strings.NewReader(""), &out, &errw)
	got := errw.String() + out.String()
	for _, bad := range []string{root, real, "no such file or directory"} {
		if at := strings.Index(got, bad); at >= 0 {
			t.Errorf("%s %s: output holds %q: %.200q", form, x, bad, got[max(0, at-100):])
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "missing.go")); err == nil {
		t.Fatalf("%s %s made missing.go", form, x)
	}
	return got
}

func TestNoLocalPathInAnyVerb(t *testing.T) {
	for _, verb := range localPathVerbs(t) {
		t.Run(verb, func(t *testing.T) {
			root, outDir := localPathTree(t), t.TempDir()
			forms := append(append([]string{}, localPathForms[verb]...), localPathDefaults...)
			ran := map[string]bool{}
			for _, form := range forms {
				for _, x := range []string{"missing.go", "locked.go", "adir", "lockeddir", "lockeddir/a.go"} {
					if key := strings.ReplaceAll(form, "X", x); !ran[key] {
						ran[key] = true
						runLocalPath(t, root, outDir, verb, form, x)
					}
				}
			}
		})
	}
}

func TestNoLocalPathNamesTheFile(t *testing.T) {
	for _, verb := range localPathVerbs(t) {
		reads := localPathReads[verb]
		if (len(reads) == 0) != slices.Contains(localPathReadsNone, verb) {
			t.Errorf("%s: list it in exactly one of localPathReads and localPathReadsNone", verb)
		}
		t.Run(verb, func(t *testing.T) {
			root, outDir := localPathTree(t), t.TempDir()
			for _, r := range reads {
				for x, want := range map[string]string{"missing.go": r.missing, "locked.go": r.locked} {
					if want == "" || (x == "locked.go" && os.Geteuid() == 0) {
						continue
					}
					if got := runLocalPath(t, root, outDir, verb, r.form, x); !strings.Contains(got, want) {
						t.Errorf("%s %s: want %q in %.300q", r.form, x, want, got)
					}
				}
			}
		})
	}
}

// delta reads a schema document on a path of its own, which the .go targets of the sweep do not reach.
func TestNoLocalPathInSchemaDelta(t *testing.T) {
	root := localPathTree(t)
	if err := os.WriteFile(filepath.Join(root, "good.graphql"), []byte("type Q { a: Int }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, form := range []string{"-schema -root ROOT X good.graphql", "-schema -root ROOT good.graphql X"} {
		got := runLocalPath(t, root, t.TempDir(), "delta", form, "missing.graphql")
		if !strings.Contains(got, `missing.graphql: no such file"`) {
			t.Errorf("%s: %.300q", form, got)
		}
	}
}
