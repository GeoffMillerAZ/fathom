package view_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// In the seeded files a name cNN is declared, wNN is not, and nNN stands where
// no call is: prose, output and code that is not read.
func TestMarkdownCommandCalls(t *testing.T) {
	tree := os.DirFS("testdata/mdcalls")
	seeded := regexp.MustCompile(`\b[cw][0-9]{2}\b`)
	want := map[string]int{}
	wrong := 0
	if err := fs.WalkDir(tree, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(name, ".md") && !strings.HasSuffix(name, ".mdc") {
			return err
		}
		src, err := fs.ReadFile(tree, name)
		for i, line := range strings.Split(string(src), "\n") {
			for _, n := range seeded.FindAllString(line, -1) {
				status := view.CallLinked
				if n[0] == 'w' {
					status, wrong = view.CallMissing, wrong+1
				}
				want[fmt.Sprintf("%s:%d %s %s", name, i+1, n, status)]++
			}
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	report := view.ReadCommandCalls(context.Background(), tree, view.TreeOptions{})
	got := map[string]int{}
	sources := map[string]int{}
	for _, c := range report.Calls {
		got[fmt.Sprintf("%s:%d %s %s", c.File, c.Line, c.Name, c.Status)]++
		sources[c.Source]++
	}
	for key, n := range want {
		if n != 1 || got[key] != 1 {
			t.Errorf("%s: listed %d times", key, got[key])
		}
	}
	for key := range got {
		if want[key] == 0 {
			t.Errorf("not seeded: %s", key)
		}
	}
	if len(want) < 50 || wrong != 15 || sources[view.CallInFence] == 0 || sources[view.CallInSpan] == 0 {
		t.Errorf("%d calls, %d wrong, %v", len(want), wrong, sources)
	}
	if len(report.CallGaps) != 0 {
		t.Errorf("gaps: %+v", report.CallGaps)
	}

	t.Run("unknowns", func(t *testing.T) {
		report := view.ReadCommandCalls(context.Background(), commandTree(map[string]string{
			"Makefile": "a:\n",
			"README.md": "```sh\nmake <target>\nmake a NAME=<x>\nmake [opt] ...\nnpm run <script>\n```\n" +
				"`task <name>`\n\n```\nmake a\n```\n\n```\n$ ls\n```\n\n```\nplain\n```\n\n" +
				"```sh\nif then\n```\n\n```sh\nmake a ./...\n[ -f x ] && make a <in >out\nmake a <input 2>errors\nmake a <input &>log\n```\n",
			"docs/guide.md":            "`make a`\n",
			"node_modules/x/README.md": "`make a`\n",
			"sub/CONTRIBUTING.md":      "`make a`\n",
		}), view.TreeOptions{})
		var got []string
		for _, c := range report.Calls {
			got = append(got, fmt.Sprintf("%s:%d %s %s %s %s", c.File, c.Line, c.Source, c.Name, c.Status, c.Reason))
		}
		want := []string{
			"README.md:2 markdown-fence  unknown computed-word",
			"README.md:3 markdown-fence a unknown computed-word",
			"README.md:4 markdown-fence  unknown computed-word",
			"README.md:5 markdown-fence  unknown computed-word",
			"README.md:7 markdown-span  unknown computed-word",
			"README.md:26 markdown-fence ./... missing ",
			"README.md:26 markdown-fence a linked ",
			"README.md:27 markdown-fence a linked ",
			"README.md:28 markdown-fence a linked ",
			"README.md:29 markdown-fence a linked ",
			"sub/CONTRIBUTING.md:1 markdown-span a unknown run-directory",
		}
		if !slices.Equal(got, want) {
			t.Errorf("calls: %q", got)
		}
		var gaps []string
		for _, g := range report.CallGaps {
			gaps = append(gaps, fmt.Sprintf("%s:%d %s", g.File, g.Line, g.Reason))
		}
		want = []string{"README.md:10 untagged-fence", "README.md:14 untagged-fence", "README.md:22 shell-parse-error", "node_modules:0 skipped-folder"}
		if !slices.Equal(gaps, want) {
			t.Errorf("gaps: %q", gaps)
		}
	})
}
