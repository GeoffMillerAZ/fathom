package iac_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

func readPipeline(t *testing.T, files map[string]string) *iac.GitLabPipeline {
	t.Helper()
	fsys := fstest.MapFS{}
	for name, src := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(src)}
	}
	got, err := iac.ReadGitLabCI(context.Background(), fsys, ".gitlab-ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func links(p *iac.GitLabPipeline) []string {
	out := []string{}
	for _, l := range p.Links {
		out = append(out, strings.TrimSuffix(strings.Join([]string{l.From, l.Kind, l.Target, l.State, l.Reason}, "|"), "|"))
	}
	slices.Sort(out)
	return out
}

func job(t *testing.T, p *iac.GitLabPipeline, name string) iac.GitLabJob {
	t.Helper()
	for _, j := range p.Jobs {
		if j.Name == name {
			return j
		}
	}
	t.Fatalf("no job %q", name)
	return iac.GitLabJob{}
}

func names(j iac.GitLabJob) []string {
	out := []string{}
	for _, v := range j.Variables {
		out = append(out, v.Name+":"+v.Source)
	}
	return out
}

func TestGitLabIncludeForms(t *testing.T) {
	p := readPipeline(t, map[string]string{
		".gitlab-ci.yml": `include:
  - /ci/a.yml
  - local: 'ci/more/*.yml'
  - ci/missing.yml
  - https://user:hunter2@example.com/x.yml?token=hunter2
  - remote: https://example.com/y.yml
  - project: group/tools
    ref: v1
    file: [one.yml, two.yml]
  - template: Jobs/Build.gitlab-ci.yml
  - component: example.com/g/c/build@1
  - local: ci/$KIND.yml
  - local: ci/cond.yml
    rules:
      - if: $CI_COMMIT_TAG
`,
		"ci/a.yml":          "include: ci/deeper.yml\n",
		"ci/deeper.yml":     "x:\n  script: [make]\n",
		"ci/more/b.yml":     "{}\n",
		"ci/more/sub/c.yml": "{}\n",
		"ci/cond.yml":       "{}\n",
	})
	want := []string{
		"|include-component|example.com/g/c/build@1|unknown|component",
		"|include-local|ci/$KIND.yml|unknown|variable-in-path",
		"|include-local|ci/a.yml|resolved",
		"|include-local|ci/cond.yml|conditional|include-rules",
		"|include-local|ci/deeper.yml|resolved",
		"|include-local|ci/missing.yml|absent|no-such-file",
		"|include-local|ci/more/b.yml|resolved",
		"|include-project|group/tools:one.yml@v1|unknown|other-project",
		"|include-project|group/tools:two.yml@v1|unknown|other-project",
		"|include-remote|https://example.com/x.yml|unknown|remote",
		"|include-remote|https://example.com/y.yml|unknown|remote",
		"|include-template|Jobs/Build.gitlab-ci.yml|unknown|gitlab-template",
	}
	if got := links(p); !slices.Equal(got, want) {
		t.Fatalf("links:\n%s", strings.Join(got, "\n"))
	}
	out, _ := json.Marshal(p)
	if strings.Contains(string(out), "hunter2") {
		t.Fatal("credential in output")
	}
	if p.Complete {
		t.Fatal("unread includes must leave the pipeline incomplete")
	}
}

func TestGitLabJobLinks(t *testing.T) {
	p := readPipeline(t, map[string]string{
		".gitlab-ci.yml": `include: base.yml
build:
  extends: .base
  script: [make]
test:
  needs: [build, {job: gone, optional: true}, {project: g/p, job: j, ref: main}, {pipeline: $P, job: up}]
  dependencies: [build]
  script:
    - !reference [.base, script]
    - !reference [.nothing, script]
child:
  trigger:
    include: child.yml
down:
  trigger: group/other
loop:
  extends: loop
`,
		"base.yml":  ".base:\n  needs: [setup]\n  script: [echo]\nsetup:\n  script: [true]\n",
		"child.yml": "a:\n  script: [true]\n",
	})
	want := []string{
		".base|needs|setup|resolved",
		"build|extends|.base|resolved",
		"build|needs|setup|resolved",
		"child|trigger-include|child.yml|resolved",
		"down|trigger-project|group/other|unknown|other-project",
		"loop|extends|loop|unknown|extends-cycle",
		"test|dependencies|build|resolved",
		"test|needs|build|resolved",
		"test|needs|g/p:j@main|unknown|other-project",
		"test|needs|gone|absent|optional",
		"test|needs|up|unknown|other-pipeline",
		"test|reference|.base.script|resolved",
		"test|reference|.nothing.script|absent",
		"|include-local|base.yml|resolved",
	}
	slices.Sort(want)
	if got := links(p); !slices.Equal(got, want) {
		t.Fatalf("links:\n%s", strings.Join(got, "\n"))
	}
}

func TestGitLabJobVariables(t *testing.T) {
	p := readPipeline(t, map[string]string{
		".gitlab-ci.yml": `variables:
  GLOBAL: g
  API_TOKEN: "abc$ecretpart"
  DATABASE_URL: "postgres://u:ab$ecretpart@db/x"
default:
  before_script: [echo $FROM_DEFAULT]
.base:
  variables: {TARGET: "$GLOBAL-$OUTSIDE"}
  image: $IMAGE
build:
  extends: .base
  rules:
    - if: $CI_COMMIT_BRANCH == "main"
  script:
    - for f in *; do echo "$f ${TARGET:-x} \$ESCAPED $$ $env:PWSH ${env:BRACED} %PERCENT%"; done
plain:
  inherit: {default: false, variables: false}
  script: [echo ok]
`,
	})
	want := []string{
		"BRACED:not-in-files", "CI_COMMIT_BRANCH:predefined", "FROM_DEFAULT:not-in-files", "GLOBAL:declared", "IMAGE:not-in-files",
		"OUTSIDE:not-in-files", "PWSH:not-in-files", "TARGET:declared", "f:script-assigned",
	}
	j := job(t, p, "build")
	if got := names(j); !slices.Equal(got, want) {
		t.Fatalf("variables: %v", got)
	}
	if j.Complete || !slices.Contains(j.Reasons, "program-may-read-environment") ||
		!slices.Contains(j.Reasons, "percent-form-in-script") || !slices.Contains(j.Reasons, "secret-value-not-read") || !slices.Contains(j.Reasons, "escaped-dollar") {
		t.Fatalf("limits: %v %v", j.Complete, j.Reasons)
	}
	if got := names(job(t, p, "plain")); len(got) != 0 {
		t.Fatalf("plain: %v", got)
	}
	out, _ := json.Marshal(p)
	if strings.Contains(string(out), "ecretpart") {
		t.Fatal("part of a secret value in output")
	}
}

func TestGitLabUnreadRootAndBombs(t *testing.T) {
	bomb := "a: &a [x,x,x,x,x,x,x,x,x,x]\n"
	for i, prev := 0, "a"; i < 8; i++ {
		next := prev + "a"
		bomb += next + ": &" + next + " [" + strings.Repeat("*"+prev+",", 10) + "]\n"
		prev = next
	}
	for name, src := range map[string]string{"syntax": "a: [\n", "bomb": bomb} {
		p := readPipeline(t, map[string]string{".gitlab-ci.yml": src})
		if p.Complete || len(p.Unknowns) == 0 || len(p.Jobs) != 0 {
			t.Fatalf("%s: %+v", name, p.Unknowns)
		}
	}
}

func TestGitLabReferenceThroughReference(t *testing.T) {
	p := readPipeline(t, map[string]string{".gitlab-ci.yml": `.a:
  variables: {X: "$DEEP"}
.b:
  variables: !reference [.a, variables]
job:
  script: [echo]
  variables:
    Y: !reference [.b, variables, X]
`})
	for _, l := range p.Links {
		if l.State != "resolved" {
			t.Fatalf("link: %+v", l)
		}
	}
	if got := names(job(t, p, "job")); !slices.Equal(got, []string{"DEEP:not-in-files"}) {
		t.Fatalf("variables: %v", got)
	}
}

func TestGitLabMergeSemantics(t *testing.T) {
	p := readPipeline(t, map[string]string{
		".gitlab-ci.yml": `include: base.yml
default:
  image: $DEFAULT_IMAGE
inc:
  variables: {LOCAL: "$FROM_LOCAL"}
.one: {variables: {V: "$ONE"}}
.two: {variables: {V: "$TWO"}}
both:
  extends: [.one, .two]
  script: [x]
`,
		"base.yml": "inc:\n  script: [echo $FROM_INCLUDE]\n  variables: {KEPT: \"$FROM_NESTED\", LOCAL: \"$OVERRIDDEN\"}\n",
	})
	if got, want := names(job(t, p, "inc")), []string{"DEFAULT_IMAGE:not-in-files", "FROM_INCLUDE:not-in-files",
		"FROM_LOCAL:not-in-files", "FROM_NESTED:not-in-files"}; !slices.Equal(got, want) {
		t.Fatalf("include merge: %v", got)
	}
	if got, want := names(job(t, p, "both")), []string{"DEFAULT_IMAGE:not-in-files", "TWO:not-in-files"}; !slices.Equal(got, want) {
		t.Fatalf("extends order: %v", got)
	}
}

func TestGitLabReferencesSupplyKeys(t *testing.T) {
	p := readPipeline(t, map[string]string{".gitlab-ci.yml": `.n: {needs: [build]}
.d: {before_script: ["echo $HIDDEN"]}
default: !reference [.d]
.a: {variables: {FROMA: "1"}}
.b: {extends: .a, variables: {FROMB: "2"}}
build: {script: [x], parallel: 2}
direct: {script: [x], needs: !reference [.n, needs]}
nested: {script: [x], needs: [!reference [.n, needs]]}
one: {script: [x], needs: ["build 1/2"], dependencies: ["build 3/2"]}
ruled:
  script: [x]
  rules: [{if: $A, needs: [ghost]}]
vars:
  variables: !reference [.b, variables]
  parallel: {matrix: [{PROVIDER: [a]}]}
  rules: [{if: $FROMA, variables: {RV: "1"}}]
  script: ["echo $PROVIDER $RV $WF"]
workflow: {rules: [{when: always, variables: {WF: "1"}}]}
`})
	got := links(p)
	for _, want := range []string{"direct|needs|build|resolved", "nested|needs|build|resolved",
		"one|needs|build 1/2|resolved", "one|dependencies|build 3/2|absent", "ruled|needs|ghost|absent"} {
		if !slices.Contains(got, want) {
			t.Errorf("no link %s in\n%s", want, strings.Join(got, "\n"))
		}
	}
	if got := names(job(t, p, "build")); !slices.Equal(got, []string{"HIDDEN:not-in-files"}) {
		t.Errorf("default by reference: %v", got)
	}
	want := []string{"FROMA:declared", "HIDDEN:not-in-files", "PROVIDER:declared", "RV:declared", "WF:declared"}
	if got := names(job(t, p, "vars")); !slices.Equal(got, want) {
		t.Errorf("declared: %v", got)
	}
}

func TestGitLabSecretFragments(t *testing.T) {
	p := readPipeline(t, map[string]string{".gitlab-ci.yml": `variables: {DB_PWD: "Xy7$Qz9abcd", SMTP_PASS: "hunter$SuperSecretTail"}
job:
  parallel: {matrix: [{API_TOKEN: ["sk$live9f8e7d"]}]}
  script: ["mysql -p'Ab$cDeF123' db", "echo \"it's $SEEN\""]
include: [{component: "user:s3cretpw@host/c@1"}]
`})
	out, _ := json.Marshal(p)
	for _, leak := range []string{"Qz9abcd", "SuperSecretTail", "live9f8e7d", "cDeF123", "s3cretpw"} {
		if strings.Contains(string(out), leak) {
			t.Errorf("output holds %s", leak)
		}
	}
	if !slices.Contains(names(job(t, p, "job")), "SEEN:not-in-files") {
		t.Errorf("variables: %v", names(job(t, p, "job")))
	}
}

func TestGitLabConditionalReference(t *testing.T) {
	p := readPipeline(t, map[string]string{
		".gitlab-ci.yml": ".a: {x: [a]}\ninclude: [{local: c.yml, rules: [{if: $Z}]}]\njob: {script: [!reference [.a, y]]}\n",
		"c.yml":          ".a: {y: [b]}\n",
	})
	if got := links(p); !slices.Contains(got, "job|reference|.a.y|conditional|include-rules") {
		t.Fatalf("links: %v", got)
	}
}

func TestGitLabWorkIsBounded(t *testing.T) {
	var wide, long strings.Builder
	wide.WriteString("variables:\n")
	for i := range 5000 {
		fmt.Fprintf(&wide, "  V%d: x\n", i)
	}
	for i := range 1000 {
		fmt.Fprintf(&wide, "j%d: {script: [x]}\n", i)
	}
	p := readPipeline(t, map[string]string{".gitlab-ci.yml": wide.String()})
	if p.Complete || !slices.ContainsFunc(p.Unknowns, func(u iac.GitLabUnknown) bool { return u.Reason == "expansion-limit" }) {
		t.Fatal("no limit reported")
	}
	// A long string many jobs share through an alias is scanned once.
	long.WriteString(".b: &b \"" + strings.Repeat("$A ", 100000) + "\"\n")
	for i := range 2000 {
		fmt.Fprintf(&long, "j%d: {script: [*b]}\n", i)
	}
	p = readPipeline(t, map[string]string{".gitlab-ci.yml": long.String()})
	if len(p.Jobs) != 2000 || !slices.Equal(names(p.Jobs[0]), []string{"A:not-in-files"}) || len(p.Unknowns) != 0 {
		t.Fatalf("shared string: %d jobs, %v", len(p.Jobs), p.Unknowns)
	}
}

// The long form of a secret variable, and a list in a matrix, hold the value one level deeper.
func TestGitLabSecretInTheLongForm(t *testing.T) {
	p := readPipeline(t, map[string]string{".gitlab-ci.yml": `variables:
  TOKEN: {value: "ab$Xy9", description: "cd$Zw8"}
  OPEN: {value: "$SHOWN", description: "text"}
build:
  parallel: {matrix: [{API_KEY: ["ef$Qr7"]}]}
  rules: [{variables: {PASSWORD: {value: "gh$Tu6"}}}]
  script: [echo ok]
`})
	out, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"Xy9", "Zw8", "Qr7", "Tu6"} {
		if strings.Contains(string(out), part) {
			t.Errorf("printed %s, a part of a secret value: %s", part, out)
		}
	}
	j := job(t, p, "build")
	if got := names(j); !slices.Contains(got, "SHOWN:not-in-files") || !slices.Contains(j.Reasons, "secret-value-not-read") {
		t.Errorf("variables %v, reasons %v", got, j.Reasons)
	}
}

func TestGitLabTopLevelReferenceIsALink(t *testing.T) {
	p := readPipeline(t, map[string]string{".gitlab-ci.yml": `.v: {x: {A: b}, s: [echo], r: [{when: always}]}
variables: !reference [.v, x]
before_script: [!reference [.v, s]]
workflow: {rules: [!reference [.v, r]]}
build: {script: [echo]}
`})
	want := []string{"before_script|reference|.v.s|resolved", "variables|reference|.v.x|resolved", "workflow|reference|.v.r|resolved"}
	if got := links(p); !slices.Equal(got, want) {
		t.Errorf("links %q, want %q", got, want)
	}
}

// A child pipeline that was not read is named, and hides no name of this one.
func TestGitLabUnreadChildPipelineIsNotComplete(t *testing.T) {
	for _, trigger := range []string{`{include: {local: "$D/c.yml"}}`, `{include: "$D/c.yml"}`} {
		p := readPipeline(t, map[string]string{".gitlab-ci.yml": "j: {trigger: " + trigger + ", needs: [none]}\n"})
		if p.Complete || len(p.Unknowns) != 1 {
			t.Errorf("%s: complete %v beside %v", trigger, p.Complete, p.Unknowns)
		}
		if got := links(p); !slices.Contains(got, "j|needs|none|absent") {
			t.Errorf("%s: links %q", trigger, got)
		}
	}
}

func TestGitLabInterpolatedNamesAreUnknown(t *testing.T) {
	p := readPipeline(t, map[string]string{".gitlab-ci.yml": `"$[[ inputs.p ]]:build": {script: [echo]}
test: {script: [echo], needs: ["api:build"], extends: ".$[[ inputs.base ]]"}
`})
	want := []string{"test|extends|.$[[ inputs.base ]]|unknown|interpolated-inputs", "test|needs|api:build|unknown|may-be-in-unread-include"}
	if got := links(p); !slices.Equal(got, want) || p.Complete {
		t.Errorf("links %q, want %q, complete %v", got, want, p.Complete)
	}
}
