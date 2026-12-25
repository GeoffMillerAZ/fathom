package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

type changedTestOutput struct {
	Changed []string `json:"changed"`
	Results []struct {
		Workflow     string   `json:"workflow"`
		Event        string   `json:"event"`
		Verdict      string   `json:"verdict"`
		Passed       []string `json:"passed"`
		NotEvaluated []string `json:"not_evaluated"`
		Reason       string   `json:"reason"`
	} `json:"results"`
	NotPathFiltered []struct {
		Workflow string `json:"workflow"`
		Event    string `json:"event"`
	} `json:"not_path_filtered"`
}

func runChanged(t *testing.T, root string, paths ...string) (changedTestOutput, int, []byte) {
	t.Helper()
	args := []string{"pathfilters", "--root", root}
	for _, p := range paths {
		args = append(args, "-changed", p)
	}
	out, errw, code := runCmd(t, args...)
	var doc changedTestOutput
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("exit %d, stdout %q, stderr %q: %v", code, out, errw, err)
	}
	if err := validator(t, "pathfilters-changed")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	return doc, code, []byte(out)
}

// Pattern lists and file paths from GitHub's filter pattern cheat sheet:
// https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-syntax#filter-pattern-cheat-sheet
func TestPathFiltersChangedFiles(t *testing.T) {
	t.Run("cheat sheet", func(t *testing.T) {
		pairs := 0
		for _, tt := range []struct {
			patterns string
			yes, no  []string
		}{
			{"'*'", []string{"README.md", "server.rb"}, []string{"docs/README.md"}},
			{"'*.jsx?'", []string{"page.js", "page.jsx"}, []string{"src/page.js"}},
			{"'**'", []string{"all/the/files.md"}, nil},
			{"'*.js'", []string{"app.js", "index.js"}, []string{"src/app.js"}},
			{"'**.js'", []string{"index.js", "js/index.js", "src/js/app.js"}, nil},
			{"'docs/*'", []string{"docs/README.md", "docs/file.txt"}, []string{"docs/mona/octocat.txt"}},
			{"'docs/**'", []string{"docs/README.md", "docs/mona/octocat.txt"}, nil},
			{"'docs/**/*.md'", []string{"docs/README.md", "docs/mona/hello-world.md", "docs/a/markdown/file.md"}, nil},
			{"'**/docs/**'", []string{"docs/hello.md", "dir/docs/my-file.txt", "space/docs/plan/space.doc"}, nil},
			{"'**/README.md'", []string{"README.md", "js/README.md"}, nil},
			{"'**/*src/**'", []string{"a/src/app.js", "my-src/code/js/app.js"}, nil},
			{"'**/*-post.md'", []string{"my-post.md", "path/their-post.md"}, nil},
			{"'**/migrate-*.sql'", []string{"migrate-10909.sql", "db/migrate-v1.0.sql", "db/sept/migrate-v1.sql"}, nil},
			{"'*.md', '!README.md'", []string{"hello.md"}, []string{"README.md", "docs/hello.md"}},
			{"'*.md', '!README.md', 'README*'", []string{"hello.md", "README.md", "README.doc"}, nil},
		} {
			root := setupPathFilterRepo(t, map[string]string{
				".github/workflows/ci.yml": "on: {push: {paths: [" + tt.patterns + "]}}\n",
			})
			for verdict, paths := range map[string][]string{"runs": tt.yes, "skipped": tt.no} {
				for _, p := range paths {
					pairs++
					doc, code, _ := runChanged(t, root, p)
					if code != 0 || len(doc.Results) != 1 || doc.Results[0].Verdict != verdict {
						t.Errorf("%s with %s: exit %d, %+v, want %s", tt.patterns, p, code, doc.Results, verdict)
					}
				}
			}
		}
		if pairs < 30 {
			t.Fatalf("%d pairs, want at least 30", pairs)
		}
	})

	t.Run("seeded workflows", func(t *testing.T) {
		const sel = "event selector "
		seeds := []struct {
			name, src string
			want      []string // event verdict passed not_evaluated reason
		}{
			{"a01.yml", "on: push", []string{"push runs [README.md vote/app.py] []"}},
			{"a02.yaml", "on: [push, pull_request]", []string{"pull_request runs [README.md vote/app.py] []", "push runs [README.md vote/app.py] []"}},
			{"a03.yml", "on: {push: {paths: ['vote/**']}}", []string{"push runs [vote/app.py] []"}},
			{"a04.yml", "on: {push: {paths: ['result/**']}}", []string{"push skipped [] []"}},
			{"a05.yml", "on: {push: {paths-ignore: ['**.md']}}", []string{"push runs [vote/app.py] []"}},
			{"a06.yml", "on: {push: {paths-ignore: ['**.md', 'vote/**']}}", []string{"push skipped [] []"}},
			{"a07.yml", "on: {pull_request_target: {paths: ['*.md']}}", []string{"pull_request_target runs [README.md] []"}},
			{"a08.yml", "on: {push: {paths: ['vote/**', '!vote/*.py']}}", []string{"push skipped [] []"}},
			{"a09.yml", "on: {push: {branches: [main], paths: ['vote/**']}}", []string{"push runs [vote/app.py] [" + sel + "branches]"}},
			{"a10.yml", "on: {push: {tags: ['v*']}}", []string{"push runs [README.md vote/app.py] [" + sel + "tags]"}},
			{"a11.yml", "on: push\njobs: {build: {if: false}}", []string{"push runs [README.md vote/app.py] [job build: job if is false or unevaluated]"}},
			{"a12.yml", "on: schedule", nil},
			{"a13.yml", "on: [workflow_dispatch, workflow_call]", nil},
			{"a14.yml", "on: {schedule: [{cron: '0 0 * * *'}], push: {paths: ['x/**']}}", []string{"push skipped [] []"}},
			{"a15.yml", "on: {push: {paths: ['{a,b}']}}", []string{" unknown [] [] invalid-workflow"}},
			{"a16.yml", "on: [", []string{" unknown [] [] invalid-workflow"}},
			{"a17.yml", "on: {pull_request_target: {paths: [true]}}", []string{" unknown [] [] invalid-workflow"}},
			{"a18.yml", "name: none", []string{" unknown [] [] invalid-workflow"}},
			{"a19.yml", "on: push\n#" + strings.Repeat("x", 2<<20), []string{" unknown [] [] unreadable-workflow"}},
			{"a20.yml", "on: {pull_request: {paths: ['README.md']}, push: {paths: ['vote/app.py']}}", []string{"pull_request runs [README.md] []", "push runs [vote/app.py] []"}},
		}
		files := map[string]string{".github/workflows/notes.txt": "on: push"}
		var want []string
		for _, s := range seeds {
			files[".github/workflows/"+s.name] = s.src
			for _, w := range s.want {
				want = append(want, s.name+" "+w)
			}
		}
		root := setupPathFilterRepo(t, files)
		doc, code, wire := runChanged(t, root, "vote/app.py", "README.md", "vote/app.py")
		var got, other []string
		for _, r := range doc.Results {
			line := fmt.Sprintf("%s %s %s %v %v", strings.TrimPrefix(r.Workflow, ".github/workflows/"), r.Event, r.Verdict, r.Passed, r.NotEvaluated)
			if r.Reason != "" {
				line += " " + r.Reason
			}
			got = append(got, line)
		}
		for _, n := range doc.NotPathFiltered {
			other = append(other, strings.TrimPrefix(n.Workflow, ".github/workflows/")+" "+n.Event)
		}
		if code != 1 || !slices.Equal(got, want) {
			t.Errorf("exit %d\ngot  %q\nwant %q", code, got, want)
		}
		if wantOther := []string{"a12.yml schedule", "a13.yml workflow_call", "a13.yml workflow_dispatch", "a14.yml schedule"}; !slices.Equal(other, wantOther) {
			t.Errorf("not path filtered: %q", other)
		}
		if !slices.Equal(doc.Changed, []string{"README.md", "vote/app.py"}) {
			t.Errorf("changed: %q", doc.Changed)
		}
		if _, _, again := runChanged(t, root, "README.md", "vote/app.py"); !bytes.Equal(wire, again) {
			t.Error("output changed on rerun")
		}
	})

	t.Run("no workflows and misuse", func(t *testing.T) {
		root := setupPathFilterRepo(t, map[string]string{"a.txt": ""})
		if doc, code, _ := runChanged(t, root, "a.txt"); code != 0 || len(doc.Results) != 0 {
			t.Errorf("no workflows: exit %d, %+v", code, doc)
		}
		for _, args := range [][]string{
			{"-changed", "../a"},
			{"-changed", ""},
			{"-changed", "a", "--map", "m.json"},
			{"-changed", "a", "--trust-unmeasured", "x"},
			{"-changed", "a", ".github/workflows/ci.yml"},
		} {
			if out, _, code := runCmd(t, append([]string{"pathfilters", "--root", root}, args...)...); code != 2 || out != "" {
				t.Errorf("%v: exit %d, stdout %q", args, code, out)
			}
		}
	})
}
