package change

import (
	"context"
	"errors"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const packFixture = "testdata/pack"

func planFixture(t *testing.T, budget int, anchors ...PackAnchor) PackPlanResult {
	t.Helper()
	repo, err := os.OpenRoot(packFixture)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	got, err := PlanPack(context.Background(), repo, anchors, budget)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func lineOf(t *testing.T, name, text string) int {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(packFixture, name))
	if err != nil {
		t.Fatal(err)
	}
	before, _, found := strings.Cut(string(src), text)
	if !found {
		t.Fatalf("%s lacks %q", name, text)
	}
	return strings.Count(before, "\n") + 1
}

func anchorTotal(t *testing.T) PackAnchor {
	line := lineOf(t, "app/app.go", "order, err :=")
	return PackAnchor{Path: "app/app.go", Line: line, EndLine: line}
}

func spanned(spans []PackSpan, step string) []string {
	out := []string{}
	for _, s := range spans {
		if s.Step == step {
			key, _, _ := strings.Cut(s.Address, "~")
			out = append(out, key)
		}
	}
	slices.Sort(out)
	return out
}

func TestPlanPackOrderAndSpans(t *testing.T) {
	got := planFixture(t, 1<<20, anchorTotal(t))
	if want := []string{"app/app.go#app.Total"}; !slices.Equal(spanned(got.Spans, PackAnchorStep), want) {
		t.Fatalf("anchors %v", spanned(got.Spans, PackAnchorStep))
	}
	want := []string{
		"app/app.go#app.Limit", "app/app.go#app.Request", "app/app.go#app.count", "app/errors.go#app.errTooLong",
		"store/store.go#DB.DB.Load", "store/store.go#store.DB", "store/store.go#store.Key", "store/store.go#store.Order",
	}
	if headers := spanned(got.Spans, PackHeaderStep); !slices.Equal(headers, want) {
		t.Fatalf("headers %v, want %v", headers, want)
	}
	if refs := spanned(got.Spans, PackReferrerStep); !slices.Equal(refs, []string{"app/serve.go#app.Serve"}) {
		t.Fatalf("referrers %v", refs)
	}
	steps := []string{PackAnchorStep, PackHeaderStep, PackBodyStep, PackReferrerStep}
	at, used := 0, 0
	for _, s := range got.Spans {
		next := slices.Index(steps, s.Step)
		if next < at {
			t.Fatalf("step %s after %s", s.Step, steps[at])
		}
		at, used = next, used+s.Bytes
		if s.Bytes != s.Range.EndByte-s.Range.StartByte || s.Candidate == (s.Step == PackAnchorStep) {
			t.Fatalf("span %+v", s)
		}
	}
	if used != got.Used || len(got.Omitted) != 0 || len(got.Unread) != 0 {
		t.Fatalf("used %d of %d, omitted %v, unread %v", got.Used, used, got.Omitted, got.Unread)
	}
}

func TestPlanPackBudgetAndDeterminism(t *testing.T) {
	full := planFixture(t, 1<<20, anchorTotal(t))
	for budget := 0; budget <= full.Used; budget += 37 {
		got := planFixture(t, budget, anchorTotal(t))
		if got.Used > budget || len(got.Spans)+len(got.Omitted) != len(full.Spans) {
			t.Fatalf("budget %d: used %d, %d taken and %d omitted of %d", budget, got.Used, len(got.Spans), len(got.Omitted), len(full.Spans))
		}
		if again := planFixture(t, budget, anchorTotal(t)); !reflect.DeepEqual(got, again) {
			t.Fatalf("budget %d: two runs differ", budget)
		}
	}
}

func TestPlanPackNamesGaps(t *testing.T) {
	got := planFixture(t, 1000,
		PackAnchor{Path: "go.mod", Line: 1, EndLine: 1},
		PackAnchor{Path: "app/none.go", Line: 1, EndLine: 1},
		PackAnchor{Path: "app/app.go", Line: 1, EndLine: 1})
	want := []PackGap{
		{Path: "app/app.go", Line: 1, Reason: "no-declaration"},
		{Path: "app/none.go", Line: 1, Reason: "not-in-tree"},
		{Path: "go.mod", Line: 1, Reason: "not-go"},
	}
	if !slices.Equal(got.Unheld, want) || len(got.Spans) != 0 {
		t.Fatalf("unheld %v, spans %v", got.Unheld, got.Spans)
	}
}

func TestPlanPackDiffAnchors(t *testing.T) {
	tree := fstest.MapFS{"a.go": {Data: []byte("package a\n\nfunc F() {\n\tg()\n}\n\nfunc g() {}\n")}}
	diff := "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -3,3 +3,3 @@ x\n func F() {\n-\th()\n+\tg()\n }\n"
	got, _, err := DiffAnchors(tree, []byte(diff))
	if err != nil || !slices.Equal(got, []PackAnchor{{Path: "a.go", Line: 4, EndLine: 4}}) {
		t.Fatalf("anchors %v, %v", got, err)
	}
	removal := "--- a/a.go\n+++ b/a.go\n@@ -4,2 +4 @@\n \tg()\n-\th()\n"
	got, _, err = DiffAnchors(tree, []byte(removal))
	if err != nil || !slices.Equal(got, []PackAnchor{{Path: "a.go", Line: 4, EndLine: 5}}) {
		t.Fatalf("removal anchors %v, %v", got, err)
	}
	for reason, bad := range map[string]string{
		"not-in-tree": strings.Replace(diff, "+\tg()", "+\tz()", 1),
		"malformed":   "--- a/a.go\n+++ b/a.go\n@@ -1,4 +1,4 @@\n package a\n",
	} {
		var refusal *PackRefusal
		if _, _, err := DiffAnchors(tree, []byte(bad)); !errors.As(err, &refusal) || refusal.Reason != reason {
			t.Fatalf("%s: %v", reason, err)
		}
	}
}

func TestPlanPackDiffNamesEntriesWithoutNewLines(t *testing.T) {
	tree := fstest.MapFS{"a.go": {Data: []byte("package a\n")}}
	diff := "diff --git a/gone.go b/gone.go\ndeleted file mode 100644\n--- a/gone.go\n+++ /dev/null\n@@ -1 +0,0 @@\n-package a\n" +
		"diff --git a/old.go b/new.go\nsimilarity index 100%\nrename from old.go\nrename to new.go\n" +
		"diff --git a/logo.png b/logo.png\nindex 1..2 100644\nBinary files a/logo.png and b/logo.png differ\n" +
		"diff --git a/run me.sh b/run me.sh\nold mode 100644\nnew mode 100755\n" +
		"diff --git a/empty.go b/empty.go\ndeleted file mode 100644\nindex 1..0\n" +
		"diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -0,0 +1 @@\n+package a\n"
	anchors, gaps, err := DiffAnchors(tree, []byte(diff))
	want := []PackGap{
		{Path: "gone.go", Reason: "deleted"},
		{Path: "new.go", Reason: "renamed-only"},
		{Path: "logo.png", Reason: "binary"},
		{Path: "run me.sh", Reason: "no-hunk"},
		{Path: "empty.go", Reason: "deleted"},
	}
	if err != nil || !slices.Equal(anchors, []PackAnchor{{Path: "a.go", Line: 1, EndLine: 1}}) || !slices.Equal(gaps, want) {
		t.Fatalf("anchors %v, gaps %v, %v", anchors, gaps, err)
	}
	two := "--- a/x.go\n+++ /dev/null\n@@ -1 +0,0 @@\n-package a\n--- a/y.go\n+++ /dev/null\n@@ -1 +0,0 @@\n-package a\n" +
		"--- a/a.go\n+++ b/a.go\n@@ -0,0 +1 @@\n+package a\n"
	if _, gaps, err := DiffAnchors(tree, []byte(two)); err != nil || !slices.Equal(gaps, []PackGap{{Path: "x.go", Reason: "deleted"}, {Path: "y.go", Reason: "deleted"}}) {
		t.Fatalf("plain entries: gaps %v, %v", gaps, err)
	}
	for name, c := range map[string]struct{ diff, path, reason string }{
		"plain deletion": {"--- a/gone.go\n+++ /dev/null\n@@ -1 +0,0 @@\n-package a\n", "gone.go", "deleted"},
		"plain binary":   {"Binary files a/logo.png and b/logo.png differ\n", "logo.png", "binary"},
	} {
		_, gaps, err := DiffAnchors(tree, []byte(c.diff))
		if err != nil || !slices.Equal(gaps, []PackGap{{Path: c.path, Reason: c.reason}}) {
			t.Fatalf("%s: gaps %v, %v", name, gaps, err)
		}
	}
}

// needed lists the in-tree top-level declarations, as "path:line" of their
// name, that go/types resolves from the declaration named name of package app.
func needed(t *testing.T, name string) []string {
	t.Helper()
	fset := token.NewFileSet()
	info := &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
	checked := map[string]*types.Package{}
	files := map[string][]*ast.File{}
	for _, dir := range []string{"store", "app"} {
		names, err := filepath.Glob(filepath.Join(packFixture, dir, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			f, err := parser.ParseFile(fset, n, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files[dir] = append(files[dir], f)
		}
		standard := importer.Default()
		config := types.Config{Importer: importerFunc(func(p string) (*types.Package, error) {
			if pkg := checked[p]; pkg != nil {
				return pkg, nil
			}
			return standard.Import(p)
		})}
		pkg, err := config.Check(path.Join("example.test/pack", dir), fset, files[dir], info)
		if err != nil {
			t.Fatal(err)
		}
		checked[pkg.Path()] = pkg
	}
	// holder is the top-level declaration that holds a position.
	holder := func(pos token.Pos) (ast.Node, string) {
		for _, list := range files {
			for _, f := range list {
				for _, d := range f.Decls {
					if pos < d.Pos() || pos >= d.End() {
						continue
					}
					var node ast.Node = d
					if g, ok := d.(*ast.GenDecl); ok {
						for _, s := range g.Specs {
							if pos >= s.Pos() && pos < s.End() {
								node = s
							}
						}
					}
					at := fset.Position(node.Pos())
					rel, _ := filepath.Rel(packFixture, at.Filename)
					return node, filepath.ToSlash(rel)
				}
			}
		}
		return nil, ""
	}
	var from ast.Node
	for _, f := range files["app"] {
		for _, d := range f.Decls {
			if fn, ok := d.(*ast.FuncDecl); ok && fn.Name.Name == name {
				from = fn
			}
		}
	}
	out := []string{}
	ast.Inspect(from, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		obj := info.Uses[id]
		if _, isImport := obj.(*types.PkgName); isImport || obj == nil || obj.Pkg() == nil || checked[obj.Pkg().Path()] == nil {
			return true
		}
		if node, file := holder(obj.Pos()); node != nil && node != from {
			out = append(out, file+"#"+obj.Pkg().Name()+":"+declName(node))
		}
		return true
	})
	slices.Sort(out)
	return slices.Compact(out)
}

func declName(n ast.Node) string {
	switch d := n.(type) {
	case *ast.FuncDecl:
		return d.Name.Name
	case *ast.TypeSpec:
		return d.Name.Name
	case *ast.ValueSpec:
		return d.Names[0].Name
	case *ast.GenDecl:
		return declName(d.Specs[0])
	}
	return ""
}

type importerFunc func(string) (*types.Package, error)

func (f importerFunc) Import(p string) (*types.Package, error) { return f(p) }

func TestPackCoversNeededDeclarations(t *testing.T) {
	want := needed(t, "Total")
	if len(want) < 3 {
		t.Fatalf("needed %v", want)
	}
	for _, budget := range []int{8 << 10, 32 << 10} {
		got := planFixture(t, budget, anchorTotal(t))
		held := map[string]bool{}
		for _, s := range got.Spans {
			if s.Step == PackHeaderStep {
				file, key, _ := strings.Cut(s.Address, "#")
				key, _, _ = strings.Cut(key, "~")
				parts := strings.Split(key, ".")
				pkg := "app"
				if file == "store/store.go" {
					pkg = "store"
				}
				held[file+"#"+pkg+":"+parts[len(parts)-1]] = true
			}
		}
		for _, w := range want {
			if !held[w] {
				t.Errorf("budget %d: needed %s has no header in the pack", budget, w)
			}
		}
	}
}

// Two declarations on one line share their span, and the choice between them
// must not follow map order.
func TestPlanPackSharedLineIsStable(t *testing.T) {
	dir := t.TempDir()
	src := "package a\n\ntype ( A int; B int; C int; D int )\n\nfunc F(a A, b B, c C, d D) {}\n"
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	repo, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	var first PackPlanResult
	for i := range 20 {
		got, err := PlanPack(context.Background(), repo, []PackAnchor{{Path: "a.go", Line: 5, EndLine: 5}}, 1<<10)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = got
		} else if !reflect.DeepEqual(first, got) {
			t.Fatalf("two runs differ: %v and %v", first.Spans, got.Spans)
		}
	}
}

// A diff that empties a file leaves no line to anchor, which is said and not dropped.
func TestPlanPackDiffNamesAnEmptiedFile(t *testing.T) {
	tree := fstest.MapFS{"a.go": {Data: []byte{}}}
	anchors, gaps, err := DiffAnchors(tree, []byte("--- a/a.go\n+++ b/a.go\n@@ -1,2 +0,0 @@\n-package a\n-\n"))
	if err != nil || len(anchors) != 0 || !slices.Equal(gaps, []PackGap{{Path: "a.go", Reason: "no-declaration"}}) {
		t.Fatalf("anchors %v, gaps %v, %v", anchors, gaps, err)
	}
}
