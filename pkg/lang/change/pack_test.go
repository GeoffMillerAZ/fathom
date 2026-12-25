package change

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"math/rand/v2"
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
		whole := slices.DeleteFunc(slices.Clone(got.Spans), func(s PackSpan) bool { return s.Partial })
		if got.Used > budget || len(whole)+len(got.Omitted) != len(full.Spans) {
			t.Fatalf("budget %d: used %d, %d taken and %d omitted of %d", budget, got.Used, len(whole), len(got.Omitted), len(full.Spans))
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

// packLong writes one function of 200 lines that calls a helper, so headers
// compete with it for the budget.
func packLong(t *testing.T, name string) (*os.Root, int, int) {
	t.Helper()
	head, line, tail := "package a\n\nfunc long() {", "\thelper(%d)", "}\n\nfunc helper(int) {\n}"
	switch path.Ext(name) {
	case ".py":
		head, line, tail = "def long():", "    helper(%d)", "    return\n\n\ndef helper(n):\n    return n"
	case ".ts":
		head, line, tail = "export function long(): void {", "  helper(%d);", "}\n\nfunction helper(n: number): number {\n  return n;\n}"
	}
	body := []string{head}
	for i := range 198 {
		body = append(body, fmt.Sprintf(line, i))
	}
	first := strings.Count(head, "\n") + 1
	src := strings.Join(body, "\n") + "\n" + tail + "\n"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	repo, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { repo.Close() })
	return repo, first, first + 199
}

// packHolds checks the invariants of a pack and reports whether a span holds line.
func packHolds(t *testing.T, got PackPlanResult, line int) bool {
	t.Helper()
	used, held := 0, false
	for i, s := range got.Spans {
		used += s.Bytes
		held = held || int(s.Range.Line) <= line && line <= int(s.Range.EndLine)
		for _, o := range got.Spans[:i] {
			if s.Path == o.Path && s.Range.StartByte < o.Range.EndByte && o.Range.StartByte < s.Range.EndByte {
				t.Fatalf("spans overlap: %+v and %+v", o, s)
			}
		}
		if s.Partial && (s.Step != PackAnchorStep || !slices.ContainsFunc(got.Omitted, func(o PackSpan) bool {
			return o.Path == s.Path && o.Range.StartByte <= s.Range.StartByte && o.Range.EndByte >= s.Range.EndByte && !o.Partial
		})) {
			t.Fatalf("partial span without its omitted declaration: %+v", s)
		}
	}
	if used != got.Used || used > got.Budget {
		t.Fatalf("used %d, spans %d, budget %d", got.Used, used, got.Budget)
	}
	return held
}

func TestPlanPackAlwaysHoldsTheAnchorLine(t *testing.T) {
	for _, name := range []string{"a.go", "a.py", "a.ts"} {
		t.Run(name, func(t *testing.T) {
			repo, first, last := packLong(t, name)
			// One read of the tree serves every plan.
			p, err := newPacker(context.Background(), repo)
			if err != nil {
				t.Fatal(err)
			}
			defer p.reader.Close()
			check := func(budget, line, end int) PackPlanResult {
				got, err := p.plan([]PackAnchor{{Path: name, Line: line, EndLine: end}}, budget)
				if err != nil {
					t.Fatal(err)
				}
				// No line of the file is over 31 bytes.
				if !packHolds(t, got, line) && budget >= 31 {
					t.Fatalf("budget %d does not hold line %d: %+v", budget, line, got.Spans)
				}
				return got
			}
			for line := first; line <= last; line++ {
				for _, budget := range []int{31, 400, 2600} {
					check(budget, line, line)
				}
			}
			random := rand.New(rand.NewPCG(207, 1))
			for range 100 {
				line := first + random.IntN(last-first+1)
				check(1+random.IntN(4000), line, min(last, line+random.IntN(3)*random.IntN(60)))
			}
			got := check(400, 100, 100)
			if len(got.Spans) == 0 || !got.Spans[0].Partial || got.Spans[0].Bytes > 200 || len(got.Omitted) == 0 {
				t.Fatalf("window: %+v", got)
			}
			if fit := check(1<<20, 100, 100); slices.ContainsFunc(fit.Spans, func(s PackSpan) bool { return s.Partial }) {
				t.Fatalf("a declaration that fits is partial: %+v", fit.Spans)
			}
			// Two frames in one declaration: the lower rank is windowed first.
			two, err := p.plan([]PackAnchor{
				{Path: name, Line: 20, EndLine: 20, Rank: 1}, {Path: name, Line: 180, EndLine: 180}}, 400)
			if err != nil {
				t.Fatal(err)
			}
			if !packHolds(t, two, 180) || !packHolds(t, two, 20) || int(two.Spans[0].Range.Line) > 180 || int(two.Spans[0].Range.EndLine) < 180 {
				t.Fatalf("two anchors: %+v", two.Spans)
			}
		})
	}
}

// A TypeScript anchor that fits at first, and no longer after the headers,
// still holds its line, and so does a class around a method taken whole.
func TestPlanPackAnchorLineAfterHeaders(t *testing.T) {
	dir := t.TempDir()
	src := "export function late(): void {\n  helper(1);\n  helper(2);\n  helper(3);\n}\n\n" +
		"function helper(n: number): number {\n  return n;\n}\n\n" +
		"export class Box {\n  size = 1;\n  open(): void {\n    this.size = 2;\n  }\n}\n"
	if err := os.WriteFile(filepath.Join(dir, "a.ts"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	repo, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer repo.Close()
	p, err := newPacker(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	defer p.reader.Close()
	for budget := 14; budget <= len(src); budget++ {
		got, err := p.plan([]PackAnchor{{Path: "a.ts", Line: 3, EndLine: 3}}, budget)
		if err != nil {
			t.Fatal(err)
		}
		if !packHolds(t, got, 3) {
			t.Fatalf("budget %d: %+v", budget, got.Spans)
		}
	}
	got, err := p.plan([]PackAnchor{{Path: "a.ts", Line: 14, EndLine: 14}, {Path: "a.ts", Line: 12, EndLine: 12, Rank: 1}}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if !packHolds(t, got, 14) || !packHolds(t, got, 12) {
		t.Fatalf("class and method: %+v", got.Spans)
	}
}
