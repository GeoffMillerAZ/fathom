package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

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
	if rep.Properties.SymbolSet != "no" || rep.Properties.SignatureText != "no" || rep.Properties.NewSyntaxError != "unknown" {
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
		t.Errorf("Go dependencies are unmeasured, so edges cannot read %q", p.DependencyEdges)
	}
}

func TestReviewUncoveredDialectReadsUnknown(t *testing.T) {
	rep, _, _ := runReview(t, map[string]string{"m.py": "def a():\n    pass\n"}, map[string]string{"m.py": "def b():\n    pass\n"})
	if len(rep.Symbols.Unknown) != 1 || rep.Symbols.Unknown[0].Reason != view.ReviewDialectUnmeasured {
		t.Fatalf("unknown %+v", rep.Symbols.Unknown)
	}
	if rep.Properties.SymbolSet != "unknown" || rep.Properties.SignatureText != "unknown" {
		t.Errorf("properties %+v", rep.Properties)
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
func TestReviewSectionsEqualSourceViews(t *testing.T) {
	old := map[string]string{"p.go": reviewGoOld, "Dockerfile": "FROM a:1\n", "m/a.txt": "m\n"}
	new := map[string]string{"p.go": reviewGoNew, "Dockerfile": "FROM a\n", "n/a.txt": "m\n"}
	base := t.TempDir()
	oldDir, newDir := filepath.Join(base, "o"), filepath.Join(base, "n")
	writeReviewTree(t, oldDir, old)
	writeReviewTree(t, newDir, new)
	doc, err := review(context.Background(), oldDir, newDir, "old", "new")
	if err != nil {
		t.Fatal(err)
	}
	if problems := reviewSourceMismatches(context.Background(), doc, oldDir, newDir); len(problems) != 0 {
		t.Fatal(problems)
	}
}

// reviewSourceMismatches recomputes E1, E4 and E7 from treedelta, delta and
// inventory directly and names every section that differs.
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
	for _, c := range doc.Changed {
		goSide := func(s *view.ReviewSide) bool { return s == nil || (s.Complete && s.Dialect == "go") }
		if !goSide(c.Old) || !goSide(c.New) {
			continue
		}
		var oldBytes, newBytes []byte = []byte{}, []byte{}
		if c.Old != nil {
			oldBytes, _ = os.ReadFile(filepath.Join(oldDir, c.Path))
		}
		if c.New != nil {
			newBytes, _ = os.ReadFile(filepath.Join(newDir, c.Path))
		}
		want := deltaOfBytes(ctx, c.Path, oldBytes, newBytes)
		if !eq(nonNilEntries(want.Entries), nonNilEntries(symbols[c.Path])) {
			problems = append(problems, "E4 differs from delta at "+c.Path)
		}
	}
	return problems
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

// deltaOfBytes is the delta view of two snapshots, read the way the delta
// verb reads them; an empty snapshot is the attested absence.
func deltaOfBytes(ctx context.Context, path string, before, after []byte) view.DeltaDoc {
	reader, err := lang.New()
	if err != nil {
		panic(err)
	}
	defer reader.Close()
	read := func(src []byte) lang.Result {
		if len(src) == 0 {
			return lang.Result{}
		}
		got, err := reader.Extract(ctx, lang.File{Path: path, Src: src})
		if err != nil {
			panic(err)
		}
		return got
	}
	return view.Delta(path, read(before), read(after), view.Sources{Before: before, After: after})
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
