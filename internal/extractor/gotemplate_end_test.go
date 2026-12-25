package extractor

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"text/template/parse"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// goTemplateAlone holds every define and block of a file that parses to the
// parser: its text from action to end action must parse alone as the same
// name. It returns how many there are and how many pass.
func goTemplateAlone(t *testing.T, path string, src []byte) (total, passed int) {
	t.Helper()
	ends := goTemplateDefineEnd(src)
	for _, d := range goDefines(src) {
		end, ok := ends[d.start]
		if !ok {
			t.Logf("%s:%d is not an action", path, lineAt(src, d.start))
			continue // Inside a comment or a string.
		}
		total++
		alone := src[d.start:end]
		trees, err := goTemplateTrees(alone)
		// Any other name must belong to a block or define inside this one.
		good := err == nil && trees[d.name] != nil
		if good {
			// A block also calls itself where it stands. Nothing else is outside.
			for _, n := range trees[goTemplateRoot].Root.Nodes {
				call, is := n.(*parse.TemplateNode)
				good = good && is && call.Name == d.name
			}
		}
		for name := range trees {
			good = good && (name == goTemplateRoot || slices.ContainsFunc(goDefines(alone), func(n goDefine) bool { return n.name == name }))
		}
		if good {
			passed++
		} else {
			t.Errorf("%s:%d does not parse alone", path, lineAt(src, d.start))
		}
	}
	return total, passed
}

// goTemplateEnded fails for a define or block symbol of a parsed file that has
// no end line.
func goTemplateEnded(t *testing.T, path string, src []byte) {
	t.Helper()
	nodes, err := NewGoTemplateExtractor(nil).Extract("svc", path, src)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range nodes {
		if n.Kind == core.KindGoTemplate && n.EndLine < n.Line {
			t.Errorf("%s:%d has no end line", path, n.Line)
		}
	}
}

func TestGoTemplateDefineEnds(t *testing.T) {
	want := map[string]map[string][2]int{
		"_helpers.tpl": {"chart.name": {5, 7}, "chart.fullname": {9, 17}, "chart.labels": {19, 27}, "chart.extra": {28, 30}, "chart.inner": {29, 29}},
		"page.html":    {"row": {2, 2}, "multi": {3, 6}, "twice": {8, 8}},
		"crlf.gotmpl":  {"crlf": {1, 4}},
		"idents.tpl":   {"idents": {1, 6}},
	}
	for file, spans := range want {
		src, err := os.ReadFile(filepath.Join("testdata", "lp2-158", file))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := goTemplateTrees(src); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		nodes, err := NewGoTemplateExtractor(nil).Extract("svc", file, src)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string][2]int{}
		for _, n := range nodes {
			got[n.Name] = [2]int{n.Line, n.EndLine}
		}
		for name, span := range spans {
			if got[name] != span {
				t.Errorf("%s: %s spans %v, want %v", file, name, got[name], span)
			}
		}
		if len(got) != len(spans) {
			t.Errorf("%s: %d symbols, want %d", file, len(got), len(spans))
		}
		goTemplateAlone(t, file, src)
	}

	// A file the parser refuses keeps its symbols and no end line.
	nodes, err := NewGoTemplateExtractor(nil).Extract("svc", "a.tpl", []byte("{{ define \"a\" }}\n{{ end }}\n{{ if }}"))
	if err != nil || len(nodes) != 1 || nodes[0].EndLine != 0 {
		t.Errorf("refused file: %+v, err %v", nodes, err)
	}
}

// TestGoTemplateDefineEndsCorpus grades every file under the folder
// GOTEMPLATE_CORPUS names that holds a define or block and parses
// (calibration/oracles/lang-library/lp2-158).
func TestGoTemplateDefineEndsCorpus(t *testing.T) {
	root := os.Getenv("GOTEMPLATE_CORPUS")
	if root == "" {
		t.Skip("GOTEMPLATE_CORPUS is not set")
	}
	projects, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	sum := 0
	for _, p := range projects {
		files, refused, total, passed := 0, 0, 0, 0
		dir := filepath.Join(root, p.Name())
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() && d.Name() == ".git" {
				if err == nil {
					return fs.SkipDir
				}
				return err
			}
			ext := filepath.Ext(path)
			if !d.Type().IsRegular() || !slices.Contains([]string{".tpl", ".tmpl", ".gotmpl", ".gohtml", ".html", ".yaml", ".yml", ".txt"}, ext) {
				return nil
			}
			src, err := os.ReadFile(path)
			if err != nil || !HasGoAction(src) || len(goDefines(src)) == 0 {
				return err
			}
			rel := strings.TrimPrefix(path, root)
			if _, err := goTemplateTrees(src); err != nil {
				refused++
				return nil
			}
			files++
			n, ok := goTemplateAlone(t, rel, src)
			total, passed = total+n, passed+ok
			goTemplateEnded(t, rel, src)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		sum += total
		t.Logf("%s: files %d, refused %d, defines and blocks %d, parse alone %d", p.Name(), files, refused, total, passed)
	}
	if sum < 300 {
		t.Errorf("%d defines and blocks, want at least 300", sum)
	}
}
