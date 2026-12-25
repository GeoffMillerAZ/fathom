package view

import (
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func namesFile(name, dialect, src string) FileResult {
	return FileResult{Path: name, Src: []byte(src), Result: lang.Result{Dialect: dialect}}
}

// namesRows renders the links as "line edge from name status reason".
func namesRows(links []Link) []string {
	out := []string{}
	for _, l := range links {
		end := l.To
		if end == nil {
			end = l.Target
		}
		name := ""
		if end != nil {
			name = end.Key
		}
		out = append(out, strings.Join(strings.Fields(fmt.Sprintf("%d %s %s %s %s %s", l.Line, l.Edge, l.From.Key, name, l.Status, l.Reason)), " "))
	}
	return out
}

func TestInFileNameLinks(t *testing.T) {
	const wf = ".github/workflows/w.yml"
	for _, tc := range []struct {
		name  string
		files []FileResult
		want  []string
	}{
		{"renamed job and step id", []FileResult{namesFile(wf, "github-actions", `on: push
jobs:
  Compile:
    runs-on: x
    steps: [{id: made, run: a}]
    outputs:
      o: ${{ steps.made.outputs.o }}
  t:
    needs: [build, compile]
    if: needs.COMPILE.result == 'success'
    runs-on: x
    steps:
      - run: echo ${{ needs['build'].result }} ${{ steps.made.outputs.o }}
`)}, []string{
			"7 step_context Compile made linked",
			"9 needs t build missing name-not-declared",
			"9 needs t Compile linked",
			"10 needs_context t Compile linked",
			"13 needs_context t build missing name-not-declared",
			"13 step_context t made missing name-not-declared",
		}},
		{"a job this job does not need", []FileResult{namesFile(wf, "github-actions", `jobs:
  a: {runs-on: x}
  b:
    runs-on: x
    steps: [{run: "${{ needs.a.result }} ${{ toJSON(needs) }} ${{ needs.*.result }}"}]
`)}, []string{"5 needs_context b a missing name-not-declared"}},
		{"aliased steps, job and value", []FileResult{namesFile(wf, "github-actions", `jobs:
  a:
    runs-on: x
    steps: &steps
      - {id: made, run: a}
      - {run: "${{ steps.made.outputs.o }}"}
  b:
    runs-on: x
    steps: *steps
  c: &job
    needs: a
    runs-on: x
    env: {V: &v "${{ needs.a.result }} ${{ steps.made.outputs.o }}"}
  d: *job
  e:
    runs-on: x
    env: {V: *v}
`)}, []string{
			"6 step_context a made linked",
			"6 step_context b made linked",
			"11 needs c a linked",
			"11 needs d a linked",
			"13 needs_context c a linked",
			"13 step_context c made missing name-not-declared",
			"13 needs_context d a linked",
			"13 step_context d made missing name-not-declared",
			"13 needs_context e a missing name-not-declared",
			"13 step_context e made missing name-not-declared",
		}},
		{"an alias of itself", []FileResult{namesFile(wf, "github-actions", `jobs:
  a: &a
    runs-on: x
    env: {SELF: *a, V: "${{ needs.gone.result }}"}
`)}, []string{"4 needs_context a gone missing name-not-declared"}},
		{"computed names", []FileResult{namesFile(wf, "github-actions", `jobs:
  a: {runs-on: x}
  b:
    needs: ${{ matrix.deps }}
    runs-on: x
    steps: [{run: "${{ needs.a.result }} ${{ steps[matrix.id].outputs.x }}"}]
`)}, []string{
			"4 needs b unknown computed-name",
			"6 needs_context b unknown computed-name",
			"6 step_context b unknown computed-name",
		}},
		{"composite action", []FileResult{namesFile("x/action.yml", "github-actions", `outputs:
  o: {value: "${{ steps.gone.outputs.o }}"}
runs:
  using: composite
  steps: [{id: here, run: "${{ steps.here.outputs.o }}"}]
`)}, []string{
			"2 step_context gone missing name-not-declared",
			"5 step_context here linked",
		}},
		{"renamed service and undeclared volume", []FileResult{namesFile("compose.yaml", "docker-compose", `services:
  web:
    image: x
    depends_on: [db, Cache]
    volumes: [data:/d, ./src:/src, /tmp:/tmp, ~/a:/a, /anonymous, "${DIR}:/e", {type: volume, source: gone, target: /g}, {type: bind, source: nope, target: /n}]
    networks: [default, front]
    secrets: [token, {source: nokey}]
    configs: [{source: cfg}]
    build: {context: ., secrets: [token]}
  database:
    image: y
    depends_on: {web: {condition: service_started}, later: {required: false}}
volumes: {data: {}}
networks: {front: {}}
secrets: {token: {external: true}}
`)}, []string{
			"4 depends_on web Cache missing name-not-declared",
			"4 depends_on web db missing name-not-declared",
			"5 reads web unknown needs-render",
			"5 reads web unknown outside-tree",
			"5 reads web unknown outside-tree",
			"5 reads web unknown target-not-in-tree",
			"5 reads web unknown target-not-in-tree",
			"5 uses_volume web unknown computed-name",
			"5 uses_volume web data linked",
			"5 uses_volume web gone missing name-not-declared",
			"6 uses_network web default linked",
			"6 uses_network web front linked",
			"7 uses_secret web nokey missing name-not-declared",
			"7 uses_secret web token linked",
			"8 uses_config web cfg missing name-not-declared",
			"9 uses_secret web token linked",
			"12 depends_on database unknown optional-dependency",
			"12 depends_on database web linked",
		}},
		{"merged compose", []FileResult{namesFile("compose.yaml", "docker-compose", `include: [other.yaml]
services:
  a: {image: x, depends_on: [a, b]}
`)}, []string{"3 depends_on a a linked", "3 depends_on a unknown merged-configuration"}},
		{"override beside", []FileResult{
			namesFile("d/compose.yaml", "docker-compose", "services:\n  a: {image: x, depends_on: [b]}\n"),
			namesFile("d/compose.override.yaml", "docker-compose", "services:\n  b: {image: x}\n"),
		}, []string{"2 depends_on a unknown merged-configuration"}},
		{"merge key", []FileResult{namesFile("compose.yaml", "docker-compose", `x-a: &a {image: x}
services:
  a: {<<: *a, depends_on: [b]}
`)}, []string{"3 depends_on a unknown merged-configuration"}},
		{"unparsed", []FileResult{namesFile("compose.yaml", "docker-compose", "services: [\n")},
			[]string{"1 depends_on unknown parse-error", "1 reads unknown parse-error"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := namesRows(Links(tc.files))
			slices.Sort(got)
			want := slices.Clone(tc.want)
			slices.Sort(want)
			if !slices.Equal(got, want) {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		})
	}
}

// The .native files hold what actionlint 1.7.7 and docker compose config 2.39.4
// printed for the hand-written fixtures. actionlint places a bad needs entry at
// its job, so those and the Compose errors are compared by job and name.
func TestInFileNameLinksAgreeWithNativeTools(t *testing.T) {
	property := regexp.MustCompile(`:(\d+):\d+: property "([^"]+)"`)
	owned := regexp.MustCompile(`(?:job|service) "([^"]+)" (?:needs job|depends on undefined service|refers to undefined volume) "?([^" :]+)`)
	for name, fixture := range map[string]struct{ path, dialect string }{
		"workflow": {".github/workflows/workflow.yml", "github-actions"},
		"compose":  {"compose.yaml", "docker-compose"},
		"volume":   {"compose.yaml", "docker-compose"},
	} {
		src, err := os.ReadFile(path.Join("testdata/infilenames", name+".yaml"))
		if err != nil {
			t.Fatal(err)
		}
		native, err := os.ReadFile(path.Join("testdata/infilenames", name+".native"))
		if err != nil {
			t.Fatal(err)
		}
		want := []string{}
		for line := range strings.Lines(string(native)) {
			if m := property.FindStringSubmatch(line); m != nil {
				want = append(want, m[1]+" "+m[2])
			} else if m := owned.FindStringSubmatch(line); m != nil {
				want = append(want, m[1]+" "+m[2])
			}
		}
		got := []string{}
		for _, l := range Links([]FileResult{namesFile(fixture.path, fixture.dialect, string(src))}) {
			if l.Status != "missing" {
				continue
			}
			at := strconv.Itoa(l.Line)
			if l.Edge == "needs" || l.Edge == "depends_on" || l.Edge == "uses_volume" {
				at = l.From.Key
			}
			got = append(got, at+" "+l.Target.Key)
		}
		slices.Sort(got)
		slices.Sort(want)
		if len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("%s: got %q, native %q", name, got, want)
		}
	}
}
