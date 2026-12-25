package view_test

import (
	"context"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The fixture's scripts come from a YAML parser with GitLab's merge rules and
// from BuildKit's parser, its calls from mvdan/sh and its command lists from
// npm and make, recorded by calibration/oracles/lang-library/lp2-74c/oracle.py
// record.
func TestGitLabAndDockerCallsAgreeWithNativeParsers(t *testing.T) {
	src, err := os.ReadFile("testdata/cidocker.native.json")
	if err != nil {
		t.Fatal(err)
	}
	var native []struct {
		File, Tool, Name string
		Line             int
		Dir, Status      *string
	}
	if err := json.Unmarshal(src, &native); err != nil {
		t.Fatal(err)
	}
	report := view.ReadCommandCalls(context.Background(), os.DirFS("testdata/cidocker"), view.TreeOptions{})
	left := slices.Clone(report.Calls)
	definite := 0
	for _, want := range native {
		at := slices.IndexFunc(left, func(c view.CommandCall) bool {
			return c.File == want.File && c.Line == want.Line && c.Tool == want.Tool && c.Name == want.Name
		})
		if at < 0 {
			t.Errorf("not listed: %s:%d %s %s", want.File, want.Line, want.Tool, want.Name)
			continue
		}
		got := left[at]
		left = slices.Delete(left, at, at+1)
		if got.Status == view.CallUnknown {
			continue
		}
		definite++
		if want.Dir == nil || *want.Dir != got.Dir || want.Status == nil || *want.Status != got.Status {
			t.Errorf("%s:%d %s %s is %s in %q, the native list disagrees", got.File, got.Line, got.Tool, got.Name, got.Status, got.Dir)
		}
	}
	if len(left) != 0 {
		t.Errorf("extra calls: %+v", left)
	}
	if definite < 15 {
		t.Errorf("%d definite statuses, want the fixture's 15 or more", definite)
	}
}

func TestReadGitLabCommandCalls(t *testing.T) {
	report := view.ReadCommandCalls(context.Background(), os.DirFS("testdata/cidocker"), view.TreeOptions{})
	want := []string{
		".gitlab-ci.yml:7 make docs . linked ",
		".gitlab-ci.yml:11 make build . linked ",
		".gitlab-ci.yml:12 make gone . missing ",
		".gitlab-ci.yml:15 make lint . linked ",
		".gitlab-ci.yml:19 make docs . linked ",
		".gitlab-ci.yml:27 npm unit web linked ",
		".gitlab-ci.yml:28 npm nope web missing ",
		".gitlab-ci.yml:34 make check web linked ",
		".gitlab-ci.yml:34 npm build web linked ",
		"Dockerfile:4 make build  unknown not-copied",
		"Dockerfile:6 make build . linked ",
		"Dockerfile:7 make gone . missing ",
		"Dockerfile:11 npm unit web linked ",
		"Dockerfile:12 make check web linked ",
		"Dockerfile:15 make test web missing ",
		"Dockerfile:17 make test  unknown no-workdir",
		"Dockerfile:20 make check web linked ",
		"Dockerfile:20 npm build web linked ",
		"Dockerfile:21 make build  unknown not-copied",
		"ci/more.yml:3 make test . linked ",
	}
	if got := callLines(report); !slices.Equal(got, want) {
		t.Errorf("calls:\n%s", strings.Join(got, "\n"))
	}
	var gaps []string
	for _, gap := range report.CallGaps {
		gaps = append(gaps, gap.File+" "+gap.Reason)
	}
	wantGaps := []string{".gitlab-ci.yml include-not-read", ".gitlab-ci.yml extends-not-in-file",
		".gitlab-ci.yml script-not-in-file", "Dockerfile exec-form-run"}
	for _, gap := range wantGaps {
		if !slices.Contains(gaps, gap) {
			t.Errorf("no gap %q in %q", gap, gaps)
		}
	}
	for _, c := range report.Calls {
		if c.File == ".gitlab-ci.yml" && c.Line == 11 && c.From != ".base" {
			t.Errorf("line 11 is from %q, want .base", c.From)
		}
	}
}

func TestReadGitLabCommandCallsGaps(t *testing.T) {
	report := view.ReadCommandCalls(context.Background(), commandTree(map[string]string{
		"Makefile": "a:\n",
		".gitlab-ci.yml": "x:\n  script: [!reference [.no, script], make a]\n" +
			".t:\n  script: make a\ny:\n  extends: .t\n  before_script: [cd sub]\nz:\n  extends: .t\n",
		"Dockerfile":      "FROM a\nWORKDIR /w\nCOPY . .\nCOPY --from=x /y /w/Makefile\nRUN make a\nSHELL [\"pwsh\", \"-c\"]\nRUN make a\n",
		".dockerignore":   "Makefile\n",
		"b.Dockerfile":    "FROM a\nWORKDIR /w\nCOPY . .\nRUN make a\n",
		"s/Dockerfile":    "FROM a\nWORKDIR /w\nCOPY . .\nRUN make a\n",
		"sub/placeholder": "",
	}), view.TreeOptions{})
	want := []string{
		".gitlab-ci.yml:2 make a  unknown reference-not-in-file",
		".gitlab-ci.yml:4 make a  unknown directory-varies",
		"Dockerfile:5 make a  unknown other-copy",
		"Dockerfile:7 make a  unknown shell-not-sh",
		"b.Dockerfile:4 make a . unknown dockerignore",
		"s/Dockerfile:4 make a  unknown build-context",
	}
	if got := callLines(report); !slices.Equal(got, want) {
		t.Errorf("calls:\n%s", strings.Join(got, "\n"))
	}
}

// A before_script that is not in the file could move the shell, so the script
// after it is not answered from the root.
func TestReadGitLabCommandCallsUnreadBeforeScript(t *testing.T) {
	report := view.ReadCommandCalls(context.Background(), commandTree(map[string]string{
		"Makefile": "a:\n",
		// A parent that is not in the file, and an include that is not read.
		".gitlab-ci.yml": "include:\n  - local: ci/jobs.yml\n  - template: T.gitlab-ci.yml\n" +
			"p:\n  extends: .no\n  script: make a\nq:\n  script: make a\n" +
			"own:\n  before_script: []\n  script: make a\noff:\n  inherit: {default: false}\n  script: make a\n",
		"ci/jobs.yml": "r:\n  script: make a\n",
		// The default of an included file.
		"d.gitlab-ci.yml": "include: ci/default.yml\ns:\n  script: make a\n",
		"ci/default.yml":  "default:\n  before_script: [cd sub]\n",
		// A file whose own default wins over what it includes.
		"e.gitlab-ci.yml": "include: ci/default.yml\ndefault:\n  before_script: [make a]\nt:\n  script: make a\n",
		// A reference that is not in the file may move what follows it.
		"f.gitlab-ci.yml": "u:\n  script:\n    - make a\n    - !reference [.no, script]\n    - make a\n",
		// GitLab merges a job or a parent two files write, key by key.
		"g.gitlab-ci.yml": "include: ci/g.yml\n.t: {}\nj:\n  script: make a\nk:\n  extends: .t\n  script: make a\n" +
			"mine:\n  before_script: []\n  script: make a\nsame:\n  script: make a\n",
		"ci/g.yml": "j:\n  before_script: [cd sub]\n.t:\n  before_script: [cd sub]\nmine:\n  before_script: [cd sub]\n" +
			"same:\n  before_script: [make a]\n",
		// The including file moves the job or the parent an included file writes.
		"h.gitlab-ci.yml": "include: ci/h.yml\nv:\n  before_script: [cd sub]\nw:\n  extends: .no\n",
		"ci/h.yml":        "v:\n  script: make a\nw:\n  script: make a\n",
		// A referenced key that two files write.
		"i.gitlab-ci.yml": "include: ci/i.yml\n.r:\n  script: [cd sub]\n",
		"ci/i.yml":        ".r:\n  script: [make a]\nx:\n  script:\n    - !reference [.r, script]\n    - make a\n",
		"sub/placeholder": "",
	}), view.TreeOptions{})
	want := []string{
		".gitlab-ci.yml:6 make a  unknown extends-not-in-file",
		".gitlab-ci.yml:8 make a  unknown before-script-not-in-file",
		".gitlab-ci.yml:11 make a . linked ",
		".gitlab-ci.yml:14 make a . linked ",
		"ci/g.yml:8 make a . linked ",
		"ci/h.yml:2 make a  unknown before-script-not-in-file",
		"ci/h.yml:4 make a  unknown before-script-not-in-file",
		"ci/i.yml:2 make a  unknown reference-not-in-file",
		"ci/i.yml:6 make a  unknown reference-not-in-file",
		"ci/jobs.yml:2 make a  unknown before-script-not-in-file",
		"d.gitlab-ci.yml:3 make a  unknown before-script-not-in-file",
		"e.gitlab-ci.yml:3 make a . linked ",
		"e.gitlab-ci.yml:5 make a . linked ",
		"f.gitlab-ci.yml:3 make a . linked ",
		"f.gitlab-ci.yml:5 make a  unknown reference-not-in-file",
		"g.gitlab-ci.yml:4 make a  unknown before-script-not-in-file",
		"g.gitlab-ci.yml:7 make a  unknown before-script-not-in-file",
		"g.gitlab-ci.yml:10 make a . linked ",
		"g.gitlab-ci.yml:12 make a . linked ",
	}
	if got := callLines(report); !slices.Equal(got, want) {
		t.Errorf("calls:\n%s", strings.Join(got, "\n"))
	}
}

// The shell takes a reserved word straight after a subshell.
func TestReadCommandCallsElseAfterSubshell(t *testing.T) {
	report := view.ReadCommandCalls(context.Background(), commandTree(map[string]string{
		"Makefile": "a:\n",
		"x.sh":     "if true; then (make a) else true; fi\n",
	}), view.TreeOptions{})
	if got, want := callLines(report), []string{"x.sh:1 make a . linked "}; !slices.Equal(got, want) {
		t.Errorf("calls: %q, gaps: %v", got, report.CallGaps)
	}
}
