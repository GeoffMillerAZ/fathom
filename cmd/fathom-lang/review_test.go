package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// writeReviewTree writes files under dir; a value starting with "->" is a
// symlink target, and a name ending in "*" is executable.
func writeReviewTree(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		mode := os.FileMode(0o644)
		if name[len(name)-1] == '*' {
			name, mode = name[:len(name)-1], 0o755
		}
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if len(body) > 2 && body[:2] == "->" {
			if err := os.Symlink(body[2:], full); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(full, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
}

func runReview(t *testing.T, oldFiles, newFiles map[string]string) (reviewReport, []byte, int) {
	t.Helper()
	base := t.TempDir()
	oldDir, newDir := filepath.Join(base, "old"), filepath.Join(base, "new")
	if err := os.MkdirAll(oldDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(newDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeReviewTree(t, oldDir, oldFiles)
	writeReviewTree(t, newDir, newFiles)
	var out, errw bytes.Buffer
	code := run(context.Background(), []string{"review", oldDir, newDir}, nil, &out, &errw)
	var rep reviewReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("review output: %v\n%s\n%s", err, out.String(), errw.String())
	}
	return rep, out.Bytes(), code
}

const reviewGoOld = `package p

func Keep() int { return 1 }

func Body() int { return 1 }

func Sig(a int) int { return a }

func Gone() {}
`

const reviewGoNew = `package p

func Keep() int { return 1 }

func Body() int { return 2 }

func Sig(a, b int) int { return a }

func Fresh() {}
`

func TestReviewGoSymbolsAndProperties(t *testing.T) {
	rep, _, code := runReview(t, map[string]string{"p.go": reviewGoOld}, map[string]string{"p.go": reviewGoNew})
	if code != 0 || rep.SchemaVersion != 1 || !rep.Header.Complete {
		t.Fatalf("exit %d, header %+v", code, rep.Header)
	}
	if !slices.Equal(rep.Files.Changed, []string{"p.go"}) || len(rep.Changed) != 1 ||
		rep.Changed[0].Old == nil || !rep.Changed[0].Old.Complete || rep.Changed[0].New.Dialect != "go" {
		t.Fatalf("files %+v changed %+v", rep.Files, rep.Changed)
	}
	kinds := map[string]string{}
	for _, f := range rep.Symbols.Files {
		for _, e := range f.Entries {
			kinds[e.Identity.Name] = e.Kind
		}
	}
	want := map[string]string{"Body": "changed", "Sig": "changed", "Gone": "removed", "Fresh": "added"}
	for name, kind := range want {
		if kinds[name] != kind {
			t.Errorf("%s: %q, want %q (all %v)", name, kinds[name], kind, kinds)
		}
	}
	if _, ok := kinds["Keep"]; ok {
		t.Errorf("an equal-token symbol must carry no entry: %v", kinds)
	}
	// N43e-D8: no file has a new syntax error, so new_syntax_error reads unknown, never no.
	if rep.Properties.SymbolSet != "no" || rep.Properties.SignatureText != "no" || rep.Properties.NewSyntaxError != "unknown" || len(rep.Syntax) != 0 {
		t.Errorf("properties %+v", rep.Properties)
	}
}

func TestReviewBodyOnlyChangeKeepsSignatureText(t *testing.T) {
	old := "package p\n\nfunc A() int { return 1 }\n"
	new := "package p\n\nfunc A() int { return 2 }\n"
	rep, _, _ := runReview(t, map[string]string{"a.go": old}, map[string]string{"a.go": new})
	p := rep.Properties
	if p.SymbolSet != "yes" || p.SignatureText != "yes" || p.ExternalInputs != "yes" {
		t.Fatalf("properties %+v residual %+v unknown %+v", p, rep.Symbols.Residual, rep.Symbols.Unknown)
	}
	if p.DependencyEdges != "unknown" {
		t.Errorf("equal file edges do not establish global dependency equality: %q", p.DependencyEdges)
	}
}

func TestReviewMeasuresDefaultGoDependencyChange(t *testing.T) {
	const manifest = "module example.test/fixture\ngo 1.23\n"
	before := map[string]string{"go.mod": manifest, "a.go": "package p\nimport _ \"fmt\"\n"}
	after := map[string]string{"go.mod": manifest, "a.go": "package p\nimport _ \"os\"\n"}
	rep, _, _ := runReview(t, before, after)
	if rep.Properties.DependencyEdges != "no" {
		t.Fatalf("default Go review did not report the changed dependency edges: %+v", rep.Properties)
	}
}

func TestReviewUncoveredDialectReadsUnknown(t *testing.T) {
	rep, _, _ := runReview(t, map[string]string{"m.ts": "function a() {}\n"}, map[string]string{"m.ts": "function b() {}\n"})
	if len(rep.Symbols.Unknown) != 1 || rep.Symbols.Unknown[0].Reason != view.ReviewDialectUnmeasured {
		t.Fatalf("unknown %+v", rep.Symbols.Unknown)
	}
	if rep.Properties.SymbolSet != "unknown" || rep.Properties.SignatureText != "unknown" {
		t.Errorf("properties %+v", rep.Properties)
	}
}

func TestReviewListsPythonSymbolChanges(t *testing.T) {
	old := "def gone():\n    return 1\n\n\ndef keep(a):\n    return a\n"
	new := "def added():\n    return 1\n\n\ndef keep(a, b=1):\n    return a\n"
	rep, _, _ := runReview(t, map[string]string{"m.py": old}, map[string]string{"m.py": new})
	if len(rep.Symbols.Files) != 1 || rep.Symbols.Files[0].Path != "m.py" {
		t.Fatalf("symbol files %+v", rep.Symbols.Files)
	}
	var got []string
	for _, e := range rep.Symbols.Files[0].Entries {
		got = append(got, e.Kind+" "+e.Identity.Name)
	}
	slices.Sort(got)
	if want := []string{"added added", "changed keep", "removed gone"}; !slices.Equal(got, want) {
		t.Errorf("entries %q, want %q", got, want)
	}
	if p := rep.Properties; p.SymbolSet != "no" || p.SignatureText != "no" {
		t.Errorf("properties %+v", p)
	}
	// What a Python change keeps is not decided, so the path is still named.
	if want := []view.ReviewUnknownFile{{Path: "m.py", Reason: view.ReviewAbsenceUnmeasured}}; !slices.Equal(rep.Symbols.Unknown, want) {
		t.Errorf("unknown %+v", rep.Symbols.Unknown)
	}
}

func TestReviewNeverSaysPythonSymbolsAreKept(t *testing.T) {
	for name, c := range map[string]struct{ old, new string }{
		"body":   {"def a():\n    return 1\n", "def a():\n    return 2\n"},
		"import": {"def a():\n    return 1\n", "from os import sep\n\n\ndef a():\n    return 1\n"},
		// A definition that moves under a condition is still there.
		"conditional": {"def a():\n    return 1\n", "if x:\n    def a():\n        return 1\n"},
	} {
		t.Run(name, func(t *testing.T) {
			rep, _, _ := runReview(t, map[string]string{"m.py": c.old}, map[string]string{"m.py": c.new})
			if p := rep.Properties; p.SymbolSet != "unknown" || p.SignatureText != "unknown" {
				t.Errorf("properties %+v", p)
			}
			if want := []view.ReviewUnknownFile{{Path: "m.py", Reason: view.ReviewAbsenceUnmeasured}}; !slices.Equal(rep.Symbols.Unknown, want) {
				t.Errorf("unknown %+v", rep.Symbols.Unknown)
			}
			for _, f := range rep.Symbols.Files {
				for _, e := range f.Entries {
					if e.Kind == "removed" {
						t.Errorf("a kept definition reads removed: %+v", e.Identity)
					}
				}
			}
		})
	}
}

func TestReviewEmptyPythonFileNeverReadsSymbolsKept(t *testing.T) {
	// An empty file has no residual, so only the dialect rule keeps it unknown.
	rep, _, _ := runReview(t, map[string]string{"a.txt": "a\n"}, map[string]string{"a.txt": "a\n", "p/__init__.py": ""})
	if p := rep.Properties; p.SymbolSet != "unknown" || p.SignatureText != "unknown" {
		t.Errorf("properties %+v residual %+v", p, rep.Symbols.Residual)
	}
}

func TestReviewPrintsNoCommentOfAPythonHeader(t *testing.T) {
	const def = "def a(x,  # ZZCOMMENT\n      y):\n    return "
	rep, raw, _ := runReview(t, map[string]string{"m.py": def + "1\n"}, map[string]string{"m.py": def + "2\n"})
	if len(rep.Symbols.Files) != 1 || bytes.Contains(raw, []byte("ZZCOMMENT")) {
		t.Errorf("symbol files %+v, comment printed %t", rep.Symbols.Files, bytes.Contains(raw, []byte("ZZCOMMENT")))
	}
}

func TestReviewMovesGroupsModeAndSymlinks(t *testing.T) {
	old := map[string]string{
		"a/moved.txt": "moved bytes\n",
		"dup1.txt":    "dup\n", "dup2.txt": "dup\n",
		"run.sh":   "echo hi\n",
		"link":     "->a/moved.txt",
		"same.txt": "same\n",
	}
	new := map[string]string{
		"b/moved.txt": "moved bytes\n",
		"dup3.txt":    "dup\n", "dup4.txt": "dup\n",
		"run.sh*":  "echo hi\n",
		"link":     "->same.txt",
		"same.txt": "same\n",
	}
	rep, _, _ := runReview(t, old, new)
	if len(rep.Files.Moved) != 1 || rep.Files.Moved[0].From != "a/moved.txt" || rep.Files.Moved[0].To != "b/moved.txt" {
		t.Errorf("moved %+v", rep.Files.Moved)
	}
	if rep.Header.AmbiguousMoves != 1 || !slices.Equal(rep.Files.Added, []string{"dup3.txt", "dup4.txt"}) ||
		!slices.Equal(rep.Files.Removed, []string{"dup1.txt", "dup2.txt"}) {
		t.Errorf("ambiguous group must read removed and added: %+v", rep.Files)
	}
	if !slices.Equal(rep.Files.Changed, []string{"link", "run.sh"}) {
		t.Errorf("mode-only and symlink changes: %v", rep.Files.Changed)
	}
	skipped := map[string]string{}
	for _, s := range rep.Header.Skipped {
		skipped[s.Path+"|"+s.Side] = s.Reason
	}
	if skipped["link|old"] != view.ReviewNotRegular || skipped["link|new"] != view.ReviewNotRegular {
		t.Errorf("a symlink is skipped with a reason on both sides: %v", skipped)
	}
	if rep.Properties.ExternalInputs != "unknown" || rep.Properties.SymbolSet != "unknown" {
		t.Errorf("a skipped path leaves properties unknown: %+v", rep.Properties)
	}
}

// A static read cannot tell a tag from a branch, so a commit pin moved to a
// named ref reads unknown, never "not weakened".
func TestReviewActionPinToNamedRefIsUnknown(t *testing.T) {
	flow := func(ref string) string {
		return "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@" + ref + "\n"
	}
	commit := string(bytes.Repeat([]byte("a"), 40))
	name := ".github/workflows/ci.yml"
	rep, _, _ := runReview(t, map[string]string{name: flow(commit)}, map[string]string{name: flow("v4.2.2")})
	if len(rep.Inputs) != 1 || rep.Inputs[0].PinBefore != "commit" || rep.Inputs[0].Weakened != "unknown" {
		t.Fatalf("inputs %+v", rep.Inputs)
	}
	if rep.Properties.ExternalInputs != "unknown" {
		t.Errorf("an unknown pin class leaves external_inputs unknown: %+v", rep.Properties)
	}
}

// A Dockerfile image entity names its reference, so a re-pin is one input
// removed and one added, and external_inputs reads no.
func TestReviewImageRepinIsAddedInput(t *testing.T) {
	old := "FROM alpine@sha256:" + string(bytes.Repeat([]byte("a"), 64)) + "\n"
	rep, _, _ := runReview(t, map[string]string{"Dockerfile": old}, map[string]string{"Dockerfile": "FROM alpine:3.20\n"})
	if len(rep.Inputs) != 2 || rep.Properties.ExternalInputs != "no" {
		t.Fatalf("inputs %+v properties %+v", rep.Inputs, rep.Properties)
	}
}

func TestReviewWeakenedTable(t *testing.T) {
	for _, c := range []struct {
		kind          view.InputKind
		before, after string
		want          string
	}{
		{view.InputImage, "digest", "tag", "yes"},
		{view.InputImage, "tag", "untagged", "yes"},
		{view.InputImage, "untagged", "digest", "no"},
		{view.InputImage, "unknown", "tag", "unknown"},
		{view.InputGitHubActionsUse, "commit", "branch", "yes"},
		{view.InputGitHubActionsUse, "branch", "tag", "no"},
		{view.InputGitHubActionsUse, "tag", "unknown", "unknown"},
		{view.InputTerraformModule, "constraint", "unpinned", "unknown"},
		{view.InputHelmChart, "constraint", "constraint", "no"},
	} {
		if got := view.ReviewWeakened(c.kind, c.before, c.after); got != c.want {
			t.Errorf("%s %s->%s: %s, want %s", c.kind, c.before, c.after, got, c.want)
		}
	}
}

func TestReviewTerraformAttributeClassChange(t *testing.T) {
	old := "resource \"aws_s3_bucket\" \"b\" {\n  bucket = \"fixed\"\n}\n"
	new := "resource \"aws_s3_bucket\" \"b\" {\n  bucket = var.name\n}\n"
	rep, _, _ := runReview(t, map[string]string{"main.tf": old}, map[string]string{"main.tf": new})
	if len(rep.Resources) != 1 || len(rep.Resources[0].Attrs) != 1 || rep.Resources[0].Attrs[0].ClassBefore != "literal" {
		t.Fatalf("resources %+v", rep.Resources)
	}
	if rep.Properties.ExternalInputs != "no" {
		t.Errorf("a class change reads external_inputs no: %+v", rep.Properties)
	}
}

func TestReviewIdenticalTrees(t *testing.T) {
	files := map[string]string{"a.go": "package a\n", "README.md": "# r\n"}
	rep, _, code := runReview(t, files, files)
	p := rep.Properties
	if code != 0 || p.SymbolSet != "yes" || p.SignatureText != "yes" || p.DependencyEdges != "yes" || p.ExternalInputs != "yes" {
		t.Fatalf("exit %d properties %+v", code, p)
	}
	if rep.Header.Old.Files != 2 || rep.Header.New.Files != 2 {
		t.Errorf("file counts %+v", rep.Header)
	}
}

func TestReviewBinaryEmptyChangeMatchesPrintedSchema(t *testing.T) {
	dir := t.TempDir()
	writeReviewTree(t, dir, map[string]string{"p.go": "package p\nfunc F() {}\n"})
	bin := filepath.Join(buildLangBinary(t), "fathom-lang")
	out, errw, code := runIn(dir, bin, "review", dir, dir)
	if code != 0 {
		t.Fatalf("review exit %d: %s", code, errw)
	}
	schema, errw, code := runIn(dir, bin, "schema", "review")
	if code != 0 {
		t.Fatalf("schema review exit %d: %s", code, errw)
	}
	if err := schemaChecker(t, "review", []byte(schema))([]byte(out)); err != nil {
		t.Errorf("raw review output does not match the printed schema: %v", err)
	}

	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	for _, group := range []struct{ section, arrays string }{
		{"", "changed_files inputs inputs_unknown resources resources_unknown"},
		{"header", "trust limits_hit skipped failures"},
		{"files", "added removed changed moved groups residuals"},
		{"symbols", "files residual unknown_files"},
	} {
		fields := doc
		prefix := ""
		if group.section != "" {
			fields = nil
			if err := json.Unmarshal(doc[group.section], &fields); err != nil {
				t.Fatalf("%s: %v", group.section, err)
			}
			prefix = group.section + "."
		}
		for _, name := range strings.Fields(group.arrays) {
			var values []json.RawMessage
			if err := json.Unmarshal(fields[name], &values); err != nil || values == nil || len(values) != 0 {
				t.Errorf("%s%s = %s, want an empty array", prefix, name, fields[name])
			}
		}
	}
}

// The document is byte-identical on two runs and from a second root path.
func TestReviewDeterministic(t *testing.T) {
	old := map[string]string{"p.go": reviewGoOld, "Dockerfile": "FROM a:1\n", "x/y.txt": "y\n"}
	new := map[string]string{"p.go": reviewGoNew, "Dockerfile": "FROM a\n", "z/y.txt": "y\n"}
	_, first, _ := runReview(t, old, new)
	_, second, _ := runReview(t, old, new)
	if !bytes.Equal(first, second) {
		t.Fatalf("two runs differ:\n%s\n%s", first, second)
	}
	if bytes.Contains(first, []byte(os.TempDir())) {
		t.Errorf("the document names an absolute path")
	}
}

// B9: each section equals its source view's output on the same trees.
func TestReviewContextualDeltaReportsWrittenSignatureChange(t *testing.T) {
	old := goFile("const (A int = iota; B)\n")
	next := goFile("const (A int64 = iota; B)\n")
	rep, _, code := runReview(t, old, next)
	if code != 0 {
		t.Fatalf("review exit %d", code)
	}
	if rep.Properties.SignatureText != view.ReviewNo {
		t.Errorf("signature_text = %q, want no", rep.Properties.SignatureText)
	}
	for _, file := range rep.Symbols.Files {
		for _, entry := range file.Entries {
			if entry.Identity.Name == "B" && entry.Kind == "changed" &&
				entry.Before != nil && entry.After != nil &&
				entry.Before.ContextFingerprint != entry.After.ContextFingerprint &&
				entry.Before.SignatureFingerprint == "" && entry.After.SignatureFingerprint == "" {
				return
			}
		}
	}
	t.Fatal("E4 omitted the context change on implicit repeat B")
}

func TestReviewSectionsEqualSourceViews(t *testing.T) {
	old := map[string]string{"p.go": reviewGoOld, "Dockerfile": "FROM a:1\n", "m/a.txt": "m\n"}
	new := map[string]string{"p.go": reviewGoNew, "Dockerfile": "FROM a\n", "n/a.txt": "m\n"}
	base := t.TempDir()
	oldDir, newDir := filepath.Join(base, "o"), filepath.Join(base, "n")
	writeReviewTree(t, oldDir, old)
	writeReviewTree(t, newDir, new)
	doc, err := review(context.Background(), oldDir, newDir, "old", "new", 0)
	if err != nil {
		t.Fatal(err)
	}
	if problems := reviewSourceMismatches(context.Background(), doc, oldDir, newDir); len(problems) != 0 {
		t.Fatal(problems)
	}
}

// reviewSourceMismatches recomputes E1 from treedelta, and E2, E4, E7 and E8
// of every changed path from fresh in-process reads of each side: the door
// read, delta, inventory and the static resource read. It names every section
// that differs.
func reviewSourceMismatches(ctx context.Context, doc view.ReviewDoc, oldDir, newDir string) []string {
	var problems []string
	d := treeDelta(ctx, oldDir, newDir, false, 0)
	var added, removed, changed []string
	for _, e := range d.Entries {
		switch e.Status {
		case view.DeltaAdded:
			added = append(added, e.Path)
		case view.DeltaRemoved:
			removed = append(removed, e.Path)
		case view.DeltaChanged:
			changed = append(changed, e.Path)
		}
	}
	eq := func(a, b any) bool {
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		return bytes.Equal(x, y)
	}
	if !slices.Equal(nonNilStrings(added), doc.Files.Added) || !slices.Equal(nonNilStrings(removed), doc.Files.Removed) ||
		!slices.Equal(nonNilStrings(changed), doc.Files.Changed) || !eq(d.Moves, doc.Files.Moved) ||
		!eq(d.Groups, doc.Files.Groups) || !eq(d.Residuals, doc.Files.Residuals) || d.Complete != doc.Header.Complete {
		problems = append(problems, "E1 differs from treedelta")
	}
	symbols := map[string][]view.DeltaDocEntry{}
	for _, f := range doc.Symbols.Files {
		symbols[f.Path] = f.Entries
	}
	reader, err := lang.New()
	if err != nil {
		panic(err)
	}
	defer reader.Close()
	for _, c := range doc.Changed {
		fresh := [2]*reviewFresh{}
		for i, s := range []struct {
			dir  string
			side *view.ReviewSide
		}{{oldDir, c.Old}, {newDir, c.New}} {
			if s.side == nil {
				continue
			}
			fresh[i] = readReviewFresh(ctx, reader, s.dir, c.Path)
			if s.side.Dialect != fresh[i].side.Dialect || s.side.Complete != fresh[i].side.Complete {
				problems = append(problems, fmt.Sprintf("E2 differs from the door read at %s: %+v, fresh %+v", c.Path, *s.side, fresh[i].side))
			}
		}
		complete := (fresh[0] == nil || fresh[0].side.Complete) && (fresh[1] == nil || fresh[1].side.Complete)
		goSide := func(s *view.ReviewSide) bool { return s == nil || (s.Complete && s.Dialect == "go") }
		if goSide(c.Old) && goSide(c.New) {
			want := view.Delta(c.Path, fresh[0].result(), fresh[1].result(), view.Sources{Before: fresh[0].source(), After: fresh[1].source()})
			if !eq(nonNilEntries(want.Entries), nonNilEntries(symbols[c.Path])) {
				problems = append(problems, "E4 differs from delta at "+c.Path)
			}
		}

		var gotInputs []view.ReviewInputRow
		for _, r := range doc.Inputs {
			if r.Path == c.Path {
				gotInputs = append(gotInputs, r)
			}
		}
		var gotResources []view.ReviewResRow
		for _, r := range doc.Resources {
			if r.Path == c.Path {
				gotResources = append(gotResources, r)
			}
		}
		var wantInputs []view.ReviewInputRow
		var wantResources []view.ReviewResRow
		if complete {
			wantInputs = freshInputRows(c.Path, fresh[0], fresh[1])
			resourcesKnown := true
			for _, f := range fresh {
				if f != nil && f.resources != nil && (f.resources.Err != "" || !f.resources.Complete) {
					resourcesKnown = false
				}
			}
			if resourcesKnown {
				wantResources = freshResourceRows(c.Path, fresh[0], fresh[1])
			}
		}
		if !eq(sortedJSON(gotInputs), sortedJSON(wantInputs)) {
			problems = append(problems, fmt.Sprintf("E7 differs from inventory at %s: %+v, fresh %+v", c.Path, gotInputs, wantInputs))
		}
		if !eq(sortedJSON(gotResources), sortedJSON(wantResources)) {
			problems = append(problems, fmt.Sprintf("E8 differs from the resource read at %s: %+v, fresh %+v", c.Path, gotResources, wantResources))
		}
	}
	return problems
}

// reviewFresh is one side read again in this process.
type reviewFresh struct {
	side      view.ReviewSide
	res       lang.Result
	src       []byte
	resources *view.ReviewResources
}

func (f *reviewFresh) result() lang.Result {
	if f == nil {
		return lang.Result{}
	}
	return f.res
}

func (f *reviewFresh) source() []byte {
	if f == nil {
		return []byte{}
	}
	return f.src
}

func readReviewFresh(ctx context.Context, reader *lang.Reader, dir, name string) *reviewFresh {
	out := &reviewFresh{}
	full := filepath.Join(dir, filepath.FromSlash(name))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		return out
	}
	src, err := os.ReadFile(full)
	if err != nil || int64(len(src)) > lang.DefaultMaxFileBytes {
		return out
	}
	res, err := reader.Extract(ctx, lang.File{Path: name, Src: src})
	if err != nil {
		return out
	}
	out.res = res
	out.side = view.ReviewSide{Dialect: res.Dialect}
	if res.Skipped != "" {
		return out
	}
	out.src = src
	out.side.Complete = !res.Incomplete
	out.resources = reviewResourceRead(ctx, name, src)
	return out
}

func sortedJSON[T any](rows []T) []string {
	out := []string{}
	for _, r := range rows {
		b, _ := json.Marshal(r)
		out = append(out, string(b))
	}
	slices.Sort(out)
	return out
}

type freshInputID struct {
	kind               view.InputKind
	path, entity, fact string
	occurrence         int
}

func freshInventory(path string, f *reviewFresh) map[freshInputID]string {
	out := map[freshInputID]string{}
	if f == nil {
		return out
	}
	seen := map[freshInputID]int{}
	for _, e := range view.Inventory([]view.FileResult{{Path: path, Result: f.res}}) {
		id := freshInputID{kind: e.Kind, path: e.Source.Path, entity: e.Source.Entity, fact: e.Source.Fact}
		seen[id]++
		id.occurrence = seen[id]
		out[id] = e.PinClass
	}
	return out
}

func freshInputRows(path string, old, new *reviewFresh) []view.ReviewInputRow {
	before, after := freshInventory(path, old), freshInventory(path, new)
	var rows []view.ReviewInputRow
	row := func(id freshInputID, status string) view.ReviewInputRow {
		return view.ReviewInputRow{Kind: id.kind, Path: id.path, Entity: id.entity, Fact: id.fact,
			Occurrence: id.occurrence, Status: status, PinBefore: before[id], PinAfter: after[id]}
	}
	for id, pin := range before {
		next, ok := after[id]
		switch {
		case !ok:
			rows = append(rows, row(id, view.DeltaRemoved))
		case next != pin:
			r := row(id, view.DeltaChanged)
			r.Weakened = view.ReviewWeakened(id.kind, pin, next)
			rows = append(rows, r)
		}
	}
	for id := range after {
		if _, ok := before[id]; !ok {
			rows = append(rows, row(id, view.DeltaAdded))
		}
	}
	return rows
}

type freshResID struct {
	tool, mode, typ, name, provider string
	occurrence                      int
}

func freshResourceSet(f *reviewFresh) map[freshResID]map[string]string {
	out := map[freshResID]map[string]string{}
	if f == nil || f.resources == nil {
		return out
	}
	seen := map[freshResID]int{}
	for _, r := range f.resources.Resources {
		id := freshResID{r.Tool, r.Mode, r.Type, r.Name, r.Provider, 0}
		seen[id]++
		id.occurrence = seen[id]
		out[id] = r.Attrs
	}
	return out
}

func freshResourceRows(path string, old, new *reviewFresh) []view.ReviewResRow {
	before, after := freshResourceSet(old), freshResourceSet(new)
	var rows []view.ReviewResRow
	row := func(id freshResID, status string) view.ReviewResRow {
		return view.ReviewResRow{Path: path, Tool: id.tool, Mode: id.mode, Type: id.typ, Name: id.name,
			Provider: id.provider, Occurrence: id.occurrence, Status: status, Attrs: []view.ReviewAttrClass{}}
	}
	for id, attrs := range before {
		next, ok := after[id]
		if !ok {
			rows = append(rows, row(id, view.DeltaRemoved))
			continue
		}
		r := row(id, view.DeltaChanged)
		for _, name := range slices.Sorted(maps.Keys(attrs)) {
			if attrs[name] != next[name] {
				r.Attrs = append(r.Attrs, view.ReviewAttrClass{Path: name, ClassBefore: attrs[name], ClassAfter: next[name]})
			}
		}
		for _, name := range slices.Sorted(maps.Keys(next)) {
			if _, ok := attrs[name]; !ok {
				r.Attrs = append(r.Attrs, view.ReviewAttrClass{Path: name, ClassAfter: next[name]})
			}
		}
		if len(r.Attrs) != 0 {
			rows = append(rows, r)
		}
	}
	for id := range after {
		if _, ok := before[id]; !ok {
			rows = append(rows, row(id, view.DeltaAdded))
		}
	}
	return rows
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nonNilEntries(s []view.DeltaDocEntry) []view.DeltaDocEntry {
	if s == nil {
		return []view.DeltaDocEntry{}
	}
	return s
}

// The document uses exactly the schema's keys: every required key is
// present and no key is outside the declared properties, at the top level
// and in each object section.
func TestReviewMatchesSchemaKeys(t *testing.T) {
	raw, err := os.ReadFile("schemas/review.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	type obj struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}
	var schema struct {
		obj
		Defs map[string]obj `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	_, out, _ := runReview(t, map[string]string{"p.go": reviewGoOld, "main.tf": "resource \"a\" \"b\" {\n  x = 1\n}\n"},
		map[string]string{"p.go": reviewGoNew, "main.tf": "resource \"a\" \"b\" {\n  x = var.y\n}\n"})
	var doc map[string]json.RawMessage
	json.Unmarshal(out, &doc)
	check := func(label string, s obj, got map[string]json.RawMessage) {
		for _, k := range s.Required {
			if _, ok := got[k]; !ok {
				t.Errorf("%s: required %q missing", label, k)
			}
		}
		for k := range got {
			if _, ok := s.Properties[k]; !ok {
				t.Errorf("%s: %q is not in the schema", label, k)
			}
		}
	}
	check("document", schema.obj, doc)
	for key, def := range map[string]string{"header": "Header", "files": "Files", "symbols": "Symbols", "properties": "Properties"} {
		var section map[string]json.RawMessage
		json.Unmarshal(doc[key], &section)
		check(key, schema.Defs[def], section)
	}
	for key, def := range map[string]string{"changed_files": "Changed", "resources": "Resource"} {
		var rows []map[string]json.RawMessage
		json.Unmarshal(doc[key], &rows)
		if len(rows) == 0 {
			t.Fatalf("%s is empty in the fixture", key)
		}
		for _, r := range rows {
			check(key, schema.Defs[def], r)
		}
	}
}

// B2: 20 constructed moves (identical blob, sole removed and sole added path)
// read moved, and 20 constructed ambiguous groups (two or more removed or
// added paths with one blob) read not moved. Zero false moves.
func TestReviewB2ConstructedMoves(t *testing.T) {
	falseMoves, missed := 0, 0
	for i := range 20 {
		body := fmt.Sprintf("move %d\n", i)
		rep, _, _ := runReview(t, map[string]string{"a/f.txt": body, "keep.txt": "k\n"},
			map[string]string{fmt.Sprintf("b%d/g.txt", i): body, "keep.txt": "k\n"})
		if len(rep.Files.Moved) != 1 || rep.Files.Moved[0].From != "a/f.txt" {
			missed++
		}
		var old, new map[string]string
		switch i % 4 {
		case 0: // two removed, two added
			old = map[string]string{"x1": body, "x2": body}
			new = map[string]string{"y1": body, "y2": body}
		case 1: // one removed, two added
			old = map[string]string{"x1": body}
			new = map[string]string{"y1": body, "y2": body}
		case 2: // two removed, one added
			old = map[string]string{"x1": body, "x2": body}
			new = map[string]string{"y1": body}
		default: // one each, but an unchanged path holds the blob
			old = map[string]string{"x1": body, "h": body}
			new = map[string]string{"y1": body, "h": body}
		}
		rep, _, _ = runReview(t, old, new)
		if len(rep.Files.Moved) != 0 {
			falseMoves++
		}
		if rep.Header.AmbiguousMoves != 1 || len(rep.Files.Added) == 0 || len(rep.Files.Removed) == 0 {
			t.Errorf("group %d: %+v %+v", i, rep.Header, rep.Files)
		}
	}
	if falseMoves != 0 || missed != 0 {
		t.Fatalf("B2: %d false moves, %d constructed moves missed", falseMoves, missed)
	}
}

// Round 2, item 1: a workflow moved into .github/workflows and a text file
// moved to a .go name are read on both paths and never read yes.
func TestReviewMovedFilesAreRead(t *testing.T) {
	body := "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: some/action@main\n"
	rep, _, _ := runReview(t, map[string]string{"ci/build.yml": body, "keep.txt": "k\n"},
		map[string]string{".github/workflows/build.yml": body, "keep.txt": "k\n"})
	if len(rep.Files.Moved) != 1 || rep.Properties.ExternalInputs == "yes" {
		t.Errorf("moved %+v inputs %+v properties %+v", rep.Files.Moved, rep.Inputs, rep.Properties)
	}
	src := "package p\n\nfunc A() {}\n"
	rep, _, _ = runReview(t, map[string]string{"gen.go.txt": src}, map[string]string{"gen.go": src})
	if len(rep.Files.Moved) != 1 || rep.Properties.SymbolSet == "yes" {
		t.Errorf("moved %+v symbols %+v properties %+v", rep.Files.Moved, rep.Symbols, rep.Properties)
	}
}

// Round 2, item 2: an old side the door skips as binary is not an absent
// side, so the new side's input is not added.
func TestReviewBinaryOldSideIsNotAbsent(t *testing.T) {
	name := ".github/workflows/ci.yml"
	flow := "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@" + strings.Repeat("a", 40) + "\n"
	rep, _, _ := runReview(t, map[string]string{name: "\x00\x01\x02binary\x00"}, map[string]string{name: flow})
	if len(rep.Inputs) != 0 || len(rep.InputsUnknown) != 1 || rep.InputsUnknown[0].Side != "old" ||
		rep.Properties.ExternalInputs != "unknown" {
		t.Fatalf("inputs %+v unknown %+v properties %+v", rep.Inputs, rep.InputsUnknown, rep.Properties)
	}
}

// Round 2, item 3: E2 carries the fileclass fact of each side, undecided and
// unknown passed through with their reasons.
func TestReviewFileClassPerSide(t *testing.T) {
	old := map[string]string{
		"go.mod": "module m\n", "vendor/modules.txt": "# x\n", "vendor/x/y.go": "package y\n",
		"gen.go": "// Code generated by tool. DO NOT EDIT.\n\npackage m\n", "a_test.go": "package m\n", "plain.go": "package m\n",
	}
	new := map[string]string{
		"go.mod": "module m\n", "vendor/modules.txt": "# x\n", "vendor/x/y.go": "package y\n\nfunc Y() {}\n",
		"gen.go": "// Code generated by tool. DO NOT EDIT.\n\npackage m\n\nfunc G() {}\n", "a_test.go": "package m\n\nfunc T() {}\n",
		"plain.go": "package m\n\nfunc P() {}\n",
	}
	rep, _, _ := runReview(t, old, new)
	want := map[string]string{"vendor/x/y.go": "vendored", "gen.go": "generated", "a_test.go": "test", "plain.go": "undecided"}
	got := map[string]string{}
	for _, c := range rep.Changed {
		for _, s := range []*view.ReviewSide{c.Old, c.New} {
			if s == nil || s.FileClass == nil {
				t.Fatalf("%s has a side without a file class: %+v", c.Path, c)
			}
		}
		if c.Old.FileClass.Primary != c.New.FileClass.Primary {
			t.Errorf("%s: classes differ %+v %+v", c.Path, c.Old.FileClass, c.New.FileClass)
		}
		got[c.Path] = c.New.FileClass.Primary
	}
	for path, class := range want {
		if got[path] != class {
			t.Errorf("%s: class %q, want %q (all %v)", path, got[path], class, got)
		}
	}
	// A Go file whose head cannot be read reads unknown with the reason.
	rep, _, _ = runReview(t, map[string]string{"x.go": "->gone.go"}, map[string]string{"x.go": "package x\n"})
	if len(rep.Changed) != 1 || rep.Changed[0].Old.FileClass == nil || rep.Changed[0].Old.FileClass.Primary != "" ||
		len(rep.Changed[0].Old.FileClass.Unknown) == 0 {
		t.Errorf("a symlink side reads an unknown class: %+v", rep.Changed)
	}
}

// Round 2, item 4: the B9 check compares E2, E7 and E8 with fresh reads, so a
// wrong row fails it.
func TestReviewB9CatchesWrongSections(t *testing.T) {
	commit := strings.Repeat("a", 40)
	flow := func(ref string) string {
		return "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@" + ref + "\n"
	}
	old := map[string]string{".github/workflows/ci.yml": flow(commit), "main.tf": "resource \"a\" \"b\" {\n  x = 1\n}\n", "p.go": reviewGoOld}
	new := map[string]string{".github/workflows/ci.yml": flow("main"), "main.tf": "resource \"a\" \"b\" {\n  x = var.y\n}\n", "p.go": reviewGoNew}
	base := t.TempDir()
	oldDir, newDir := filepath.Join(base, "o"), filepath.Join(base, "n")
	writeReviewTree(t, oldDir, old)
	writeReviewTree(t, newDir, new)
	ctx := context.Background()
	doc, err := review(ctx, oldDir, newDir, "old", "new", 0)
	if err != nil {
		t.Fatal(err)
	}
	if problems := reviewSourceMismatches(ctx, doc, oldDir, newDir); len(problems) != 0 {
		t.Fatal(problems)
	}
	if len(doc.Inputs) == 0 || len(doc.Resources) == 0 {
		t.Fatalf("fixture lacks rows: %+v %+v", doc.Inputs, doc.Resources)
	}
	for name, corrupt := range map[string]func(*view.ReviewDoc){
		"E7": func(d *view.ReviewDoc) { d.Inputs[0].PinAfter = "digest" },
		"E8": func(d *view.ReviewDoc) { d.Resources[0].Attrs[0].ClassAfter = "literal" },
		"E2": func(d *view.ReviewDoc) { d.Changed[0].New.Dialect = "python" },
	} {
		bad := doc
		bad.Inputs = slices.Clone(doc.Inputs)
		bad.Resources = slices.Clone(doc.Resources)
		bad.Resources[0].Attrs = slices.Clone(doc.Resources[0].Attrs)
		bad.Changed = slices.Clone(doc.Changed)
		side := *bad.Changed[0].New
		bad.Changed[0].New = &side
		corrupt(&bad)
		problems := reviewSourceMismatches(ctx, bad, oldDir, newDir)
		if !slices.ContainsFunc(problems, func(p string) bool { return strings.HasPrefix(p, name) }) {
			t.Errorf("a wrong %s row passes B9: %v", name, problems)
		}
	}
}

// Round 2, item 8: review reads in the supervised child links and inventory
// use, so a file past the memory ceiling or the tree deadline is a limit in E0
// and the verb exits as they do.
func TestReviewSupervisedLimits(t *testing.T) {
	for _, c := range []struct {
		file, limit string
		args        []string
		timeout     time.Duration
	}{
		{"fault-alloc.txt", "memory-limit", []string{"-max-memory", "400MiB"}, time.Minute},
		{"fault-hang.txt", "time-limit", nil, 2 * time.Second},
	} {
		t.Run(c.limit, func(t *testing.T) {
			base := t.TempDir()
			oldDir, newDir := filepath.Join(base, "old"), filepath.Join(base, "new")
			writeReviewTree(t, oldDir, map[string]string{c.file: "a\n", "keep.txt": "k\n"})
			writeReviewTree(t, newDir, map[string]string{c.file: "b\n", "keep.txt": "k\n"})
			ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
			defer cancel()
			var out, errw bytes.Buffer
			code := run(ctx, append(append([]string{"review"}, c.args...), oldDir, newDir), nil, &out, &errw)
			var rep reviewReport
			if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
				t.Fatalf("exit %d: %v\n%s", code, err, errw.String())
			}
			if code != 1 || !slices.Contains(rep.Header.LimitsHit, c.limit) ||
				!slices.ContainsFunc(rep.Header.Skipped, func(s view.ReviewSkip) bool { return s.Path == c.file && s.Reason == c.limit }) {
				t.Fatalf("exit %d header %+v", code, rep.Header)
			}
		})
	}
}

// Round 3, item 1: a review whose dependency batch hit the tree deadline
// names the limit in the header and exits 1, as links does.
func TestReviewDepsLimitExits(t *testing.T) {
	in := view.ReviewInput{OldLabel: "old", NewLabel: "new",
		Delta:   view.DeltaResult{Complete: true},
		DepsErr: view.ReviewSides{Old: "time-limit"}}
	doc := view.Review(in)
	if !doc.Header.Complete || !slices.Contains(doc.Header.LimitsHit, "time-limit") {
		t.Fatalf("header %+v", doc.Header)
	}
	var ue usageError
	if err := reviewExit(doc); err == nil || errors.As(err, &ue) {
		t.Fatalf("exit for a deps time limit: %v, want a non-usage error (exit 1)", err)
	}
	if err := reviewExit(view.Review(view.ReviewInput{Delta: view.DeltaResult{Complete: true}})); err != nil {
		t.Fatalf("exit for a finished review: %v", err)
	}
}

// Round 3, item 2: an interrupted run skips its remaining reads as canceled,
// says so in the header and exits 1, as links does.
func TestReviewCanceledExits(t *testing.T) {
	base := t.TempDir()
	oldDir, newDir := filepath.Join(base, "old"), filepath.Join(base, "new")
	writeReviewTree(t, oldDir, map[string]string{"fault-hang.txt": "a\n", "keep.txt": "k\n"})
	writeReviewTree(t, newDir, map[string]string{"fault-hang.txt": "b\n", "keep.txt": "k\n"})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	timer := time.AfterFunc(2*time.Second, cancel)
	defer timer.Stop()
	var out, errw bytes.Buffer
	code := run(ctx, []string{"review", oldDir, newDir}, nil, &out, &errw)
	var rep reviewReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("exit %d: %v\n%s", code, err, errw.String())
	}
	if code != 1 || !rep.Header.Canceled {
		t.Fatalf("exit %d header %+v", code, rep.Header)
	}
}

// reviewTestsOf runs review over two trees and returns its tests section.
func reviewTestsOf(t *testing.T, oldFiles, newFiles map[string]string) view.TestConservation {
	t.Helper()
	rep, _, _ := runReview(t, oldFiles, newFiles)
	return rep.Tests
}

func TestReviewTestConservationSection(t *testing.T) {
	const moved = "package p\n\nfunc TestMoved(t *testing.T) { check(t, 1) }\n"
	got := reviewTestsOf(t, map[string]string{
		"a_test.go":    "package p\n\nfunc TestGone(t *testing.T) { check(t, 2) }\n\nfunc TestSkip(t *testing.T) { check(t, 3) }\n\nfunc TestWeak(t *testing.T) { t.Error(1); t.Error(2) }\n",
		"from_test.go": moved,
	}, map[string]string{
		"a_test.go":  "package p\n\nfunc TestSkip(t *testing.T) { t.Skip(); check(t, 3) }\n\nfunc TestWeak(t *testing.T) { t.Error(1) }\n",
		"to_test.go": moved,
	})
	want := view.TestConservation{
		Removed: []view.TestPosition{{Path: "a_test.go", Line: 3, Name: "TestGone"}},
		Renamed: []view.TestMove{{Old: view.TestPosition{Path: "from_test.go", Line: 3, Name: "TestMoved"},
			New: view.TestPosition{Path: "to_test.go", Line: 3, Name: "TestMoved"}}},
		Skipped:  []view.TestPosition{{Path: "a_test.go", Line: 3, Name: "TestSkip"}},
		Weakened: []view.TestAssertions{{TestPosition: view.TestPosition{Path: "a_test.go", Line: 5, Name: "TestWeak"}, Before: 2, After: 1}},
		Unknown:  []view.ReviewSectionUnknown{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

// A test missing from its file is not stated as removed while a new side that
// could hold it was not read: a file, or a directory the delta did not enter.
func TestReviewTestConservationUnreadHome(t *testing.T) {
	const gone = "package p\n\nfunc TestGone(t *testing.T) { check(t, 1) }\n"
	for name, c := range map[string]struct {
		files   map[string]string
		unknown []view.ReviewSectionUnknown
	}{
		"symlink side": {
			map[string]string{"b_test.go": "->elsewhere"},
			[]view.ReviewSectionUnknown{{Path: "a_test.go", Side: "old", Reason: view.TestsMoveUnread},
				{Path: "b_test.go", Side: "new", Reason: view.ReviewNotRegular}},
		},
		"nested repository": {
			map[string]string{"d/.git/HEAD": "ref: refs/heads/main\n", "d/a_test.go": gone},
			[]view.ReviewSectionUnknown{{Path: "a_test.go", Side: "old", Reason: view.TestsMoveUnread},
				{Path: "d", Side: "new", Reason: view.ResidualNestedRepo}},
		},
	} {
		got := reviewTestsOf(t, map[string]string{"a_test.go": gone}, c.files)
		if len(got.Removed) != 0 || !slices.Equal(got.Unknown, c.unknown) {
			t.Errorf("%s: removed %v, unknown %v, want %v", name, got.Removed, got.Unknown, c.unknown)
		}
	}
}

// The tests section holds pytest tests too, with a move into an unchanged file.
func TestReviewPythonTestConservationSection(t *testing.T) {
	const home = "def test_c():\n    check(2)\n"
	got := reviewTestsOf(t,
		map[string]string{"test_x.py": "def test_a():\n    check(1)\n\ndef test_b():\n    check(2)\n", "test_y.py": home},
		map[string]string{"test_x.py": "", "test_y.py": home})
	removed := []view.TestPosition{{Path: "test_x.py", Line: 1, Name: "test_a"}}
	renamed := []view.TestMove{{Old: view.TestPosition{Path: "test_x.py", Line: 4, Name: "test_b"},
		New: view.TestPosition{Path: "test_y.py", Line: 1, Name: "test_c"}}}
	if !slices.Equal(got.Removed, removed) || !slices.Equal(got.Renamed, renamed) || len(got.Unknown) != 0 {
		t.Errorf("got %+v", got)
	}
}

// The tests section holds Jest and Vitest tests too, with no title, and with a
// move into an unchanged file.
func TestReviewScriptTestConservationSection(t *testing.T) {
	const home = "it('c', () => { check(2) })\n"
	got := reviewTestsOf(t,
		map[string]string{"x.test.ts": "it('a', () => { check(1) })\nit('b', () => { check(2) })\n", "y.test.ts": home},
		map[string]string{"x.test.ts": "", "y.test.ts": home})
	removed := []view.TestPosition{{Path: "x.test.ts", Line: 1}}
	renamed := []view.TestMove{{Old: view.TestPosition{Path: "x.test.ts", Line: 2},
		New: view.TestPosition{Path: "y.test.ts", Line: 1}}}
	if !slices.Equal(got.Removed, removed) || !slices.Equal(got.Renamed, renamed) || len(got.Unknown) != 0 {
		t.Errorf("got %+v", got)
	}
}
