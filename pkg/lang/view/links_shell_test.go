package view_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func shellLinksOf(t *testing.T, files map[string]string) []string {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	var results []view.FileResult
	for name, src := range files {
		r, err := reader.Extract(t.Context(), lang.File{Path: name, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		results = append(results, view.FileResult{Path: name, Result: r})
	}
	var got []string
	for _, l := range view.Links(results) {
		if l.Family != "bash" {
			continue
		}
		to := "-"
		if l.To != nil {
			to = l.To.Path
		}
		how := l.Strategy
		if l.Reason != "" {
			how = l.Reason
		}
		if l.Strategy == "" {
			t.Errorf("%s:%d has no strategy, which the links schema requires", l.From.Path, l.Line)
		}
		got = append(got, fmt.Sprintf("%s:%d %s %s %s %s", l.From.Path, l.Line, l.Edge, l.Status, to, how))
	}
	return got
}

func TestShellLinks(t *testing.T) {
	const lib = "true\n"
	cases := []struct {
		name, script string
		want         []string // line edge status to strategy-or-reason
	}{
		{"dirname", `source "$(dirname "$0")/x.sh"`, []string{"1 sources linked bin/x.sh script-dir"}},
		{"bash source", `. "$(dirname "${BASH_SOURCE[0]}")/../lib/x.sh"`, []string{"1 sources linked lib/x.sh script-dir"}},
		{"trim", `source "${BASH_SOURCE[0]%/*}/x.sh"` + "\n" + `bash ${0%/*}/x.sh`, []string{"1 sources linked bin/x.sh script-dir", "2 runs linked bin/x.sh script-dir"}},
		{"variable", "DIR=\"$(cd \"$(dirname \"$0\")\" && pwd)\"\nsource \"$DIR/x.sh\"\nexec \"${DIR}/x.sh\" arg", []string{"2 sources linked bin/x.sh script-dir", "3 runs candidate bin/x.sh script-dir"}},
		{"parent variable", "ROOT=\"$(cd \"$(dirname \"$0\")/..\" && pwd)\"\n. \"$ROOT/lib/x.sh\"", []string{"2 sources linked lib/x.sh script-dir"}},
		{"assigned twice", "D=$(dirname \"$0\")\nD=/tmp\n. \"$D/x.sh\"", []string{"3 sources unknown - computed-path"}},
		{"root relative", `bash lib/x.sh`, []string{"1 runs linked lib/x.sh cwd-repo-root"}},
		{"script relative", `./x.sh`, []string{"1 runs linked bin/x.sh cwd-script-dir"}},
		{"both", `sh both.sh`, []string{"1 runs unknown - ambiguous"}},
		{"neither", `source gone.sh`, []string{"1 sources unknown - target-not-in-tree"}},
		{"after cd", "cd /tmp\nsource lib/x.sh", []string{"2 sources unknown - working-directory-changed"}},
		{"cd in subshell", "(cd /tmp && ls)\nsource lib/x.sh", []string{"2 sources linked lib/x.sh cwd-repo-root"}},
		{"computed", "source \"$HOME/x.sh\"\nsource lib/*.sh\nbash -c 'source lib/x.sh'\neval \"$(tool env)\"\ncurl u | bash", []string{
			"1 sources unknown - computed-path", "2 sources unknown - computed-path", "3 runs unknown - computed-path",
			"4 sources unknown - computed-path", "5 runs unknown - computed-path",
		}},
		{"absolute", `source /etc/profile`, []string{"1 sources unknown - outside-tree"}},
		{"forms", "env A=1 bash -euo pipefail lib/x.sh\n/usr/bin/env sh lib/x.sh\nbuiltin source lib/x.sh\n\\. lib/x.sh", []string{
			"1 runs linked lib/x.sh cwd-repo-root", "2 runs linked lib/x.sh cwd-repo-root",
			"3 sources linked lib/x.sh cwd-repo-root", "4 sources candidate lib/x.sh cwd-repo-root",
		}},
		{"not links", "x.sh() { :; }\nx.sh\necho ./x.sh\n# source lib/x.sh\ncat <<'END'\nsource lib/x.sh\nEND\ngit status\nbash -n lib/x.sh\ncommand -v bash\nexec >log", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := shellLinksOf(t, map[string]string{
				"bin/a.sh": c.script + "\n", "bin/x.sh": lib, "lib/x.sh": lib, "bin/both.sh": lib, "both.sh": lib,
			})
			var want []string
			for _, w := range c.want {
				want = append(want, "bin/a.sh:"+w)
			}
			if !slices.Equal(got, want) {
				t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

// TestShellLinksMatchBash checks every linked answer against the committed
// record of one real bash run of the same tree.
func TestShellLinksMatchBash(t *testing.T) {
	const record = "testdata/shell-links-bash.txt"
	root := "testdata/shell-links"
	files := map[string]string{}
	for _, name := range []string{"run.sh", "lib/one.sh", "lib/two.sh", "lib/three.sh"} {
		src, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(src)
	}
	// The record is one real bash run of the fixture, in which each script names itself when it runs or is
	// sourced. To record it again: cd testdata/shell-links && bash run.sh > ../shell-links-bash.txt
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	ran := strings.Fields(string(raw))
	var linked []string
	for _, l := range shellLinksOf(t, files) {
		f := strings.Fields(l)
		// A second source follows a first, so it is a candidate. Every named target must be one bash read.
		if f[2] != "linked" && f[2] != "candidate" {
			t.Errorf("no target: %s", l)
			continue
		}
		from, _, _ := strings.Cut(f[0], ":")
		linked = append(linked, from+">"+f[3])
	}
	sort.Strings(linked)
	sort.Strings(ran)
	if !slices.Equal(linked, ran) {
		t.Errorf("linked %v, bash ran %v", linked, ran)
	}
}

func TestShellLinksUnreadTextMakesACandidate(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"$0 in a sourced file", map[string]string{
			"run.sh": `source "$(dirname "$0")/lib/a.sh"`, "lib/b.sh": "true",
			"lib/a.sh": `bash "$(dirname "$0")/b.sh"` + "\n" + `bash "$(dirname "${BASH_SOURCE[0]}")/b.sh"`,
		}, []string{
			"lib/a.sh:1 runs unknown - computed-path", "lib/a.sh:2 runs linked lib/b.sh script-dir",
			"run.sh:1 sources linked lib/a.sh script-dir",
		}},
		{"$0 with an unresolved source", map[string]string{
			"main.sh": `source "$1"`, "lib/y.sh": "true", "lib/z.sh": `bash "$(dirname "$0")/y.sh"`,
		}, []string{"lib/z.sh:1 runs candidate lib/y.sh script-dir", "main.sh:1 sources unknown - computed-path"}},
		{"after a source", map[string]string{
			"run.sh": `D="$(dirname "$0")"` + "\n" + `source "$D/a.sh"` + "\n" + `source "$D/b.sh"` + "\n" + `bash a.sh`,
			"a.sh":   "true", "b.sh": "true",
		}, []string{
			"run.sh:2 sources linked a.sh script-dir", "run.sh:3 sources candidate b.sh script-dir",
			"run.sh:4 runs candidate a.sh cwd-repo-root",
		}},
		{"wrappers and cd", map[string]string{
			"run.sh": "sudo ./a.sh\nxargs bash a.sh\ntrap 'source a.sh' EXIT\nsudo apt-get install git\nbuiltin cd x\nsource a.sh", "a.sh": "true",
		}, []string{
			"run.sh:1 runs unknown - computed-path", "run.sh:2 runs unknown - computed-path",
			"run.sh:3 runs unknown - computed-path", "run.sh:6 sources unknown - working-directory-changed",
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := shellLinksOf(t, c.files)
			slices.Sort(got)
			if !slices.Equal(got, c.want) {
				t.Errorf("got %q want %q", got, c.want)
			}
		})
	}
}
