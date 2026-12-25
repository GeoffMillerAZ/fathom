package view_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// blockDelta renders the entries as "kind name lines" and the symbol residuals as "reason before/after".
func blockDelta(t *testing.T, path, before, after string) (entries, residuals []string) {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) lang.Result {
		if src == "" {
			return lang.Result{}
		}
		result, err := reader.Extract(t.Context(), lang.File{Path: path, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	doc := view.Delta(path, read(before), read(after), view.Sources{Before: []byte(before), After: []byte(after)})
	for _, e := range doc.Entries {
		lines := func(s *lang.Symbol) string {
			if s == nil {
				return "-"
			}
			return fmt.Sprintf("%d-%d", s.Line, s.EndLine)
		}
		entries = append(entries, fmt.Sprintf("%s %s %s %s>%s", e.Kind, e.Identity.Kind, e.Identity.Name, lines(e.Before), lines(e.After)))
	}
	for _, r := range doc.Residuals {
		if r.Record == "symbol" {
			residuals = append(residuals, fmt.Sprintf("%s %d/%d", r.Reason, r.Before, r.After))
		}
	}
	slices.Sort(entries)
	return entries, residuals
}

func TestDeltaBlocks(t *testing.T) {
	const image = "ARG BASE=alpine\nFROM ${BASE} AS build\nRUN make\n\nFROM scratch AS final\nCOPY --from=build /out /out\n"
	const services = "services:\n  web:\n    image: a\n    command: |\n      one\n      # tail\n\n  db:\n    image: b\nvolumes:\n  v: {}\n"
	for _, tc := range []struct {
		name, path, before, after string
		entries, residuals        []string
	}{
		{name: "one stage", path: "Dockerfile", before: image, after: strings.Replace(image, "RUN make", "RUN make all", 1),
			entries: []string{"changed DockerStage build 2-3>2-3"}},
		{name: "global argument", path: "Dockerfile", before: image, after: strings.Replace(image, "=alpine", "=debian", 1),
			entries: []string{"changed DockerfileArg BASE 1-1>1-1"}},
		{name: "comment before the next stage", path: "Dockerfile", before: image,
			after: strings.Replace(image, "\n\nFROM scratch", "\n# then\nFROM scratch", 1)},
		{name: "heredoc text is the stage's", path: "Dockerfile",
			before:  "FROM a AS one\nRUN <<EOF\nFROM x AS y\n# n\nEOF\n",
			after:   "FROM a AS one\nRUN <<EOF\nFROM x AS y\n# m\nEOF\n",
			entries: []string{"changed DockerStage one 1-5>1-5"}},
		{name: "added stage", path: "Dockerfile", before: "FROM a AS one\n", after: "FROM a AS one\nFROM b AS two\nRUN x\n",
			entries: []string{"added DockerStage two ->2-3"}},
		{name: "unnamed stage", path: "Dockerfile", before: "FROM alpine\nRUN a\n", after: "FROM alpine\nRUN b\n",
			entries: []string{"changed DockerStage alpine 1-2>1-2"}},
		{name: "one of two unnamed stages", path: "Dockerfile", before: "FROM alpine\nRUN a\nFROM alpine\nRUN b\n",
			after: "FROM alpine\nRUN a\nFROM alpine\nRUN c\n", entries: []string{"changed DockerStage alpine 3-4>3-4"}},
		{name: "which unnamed stage left is unknown", path: "Dockerfile", before: "FROM alpine\nRUN a\nFROM alpine\nRUN b\n",
			after: "FROM alpine\nRUN b\n", residuals: []string{"unknown-occurrence 2/1"}},
		{name: "two arguments on one line", path: "Dockerfile", before: "ARG A=1 B=2\nFROM a AS one\n",
			after:     "ARG A=1 B=3\nFROM a AS one\n",
			residuals: []string{"shared-lines 2/2"}},
		{name: "argument the reader keeps no fact for", path: "Dockerfile", before: "ARG A=1\nARG my-var=2\nFROM a AS one\n",
			after: "ARG A=1\nARG my-var=3\nFROM a AS one\n"},
		{name: "continued argument", path: "Dockerfile", before: "ARG \\\n  A=1\nFROM a AS One\n", after: "ARG \\\n  A=2\nFROM a AS One\n",
			entries: []string{"changed DockerfileArg A 1-2>1-2"}},
		{name: "written alias and CRLF", path: "Dockerfile", before: "FROM a AS One\r\nRUN x\r\n", after: "FROM a AS One\nRUN x\n"},
		{name: "alias in an unchanged file", path: "compose.yaml", before: "x-a: &a\n  image: q\nservices:\n  one: *a\n",
			after: "x-a: &a\n  image: q\nservices:\n  one: *a\n"},
		{name: "service named like the key", path: "compose.yaml", before: "services:\n  services-api:\n    image: a\n",
			after: "services:\n  services-api:\n    image: b\n", entries: []string{"changed ComposeService services-api 2-3>2-3"}},
		{name: "one service", path: "compose.yaml", before: services, after: strings.Replace(services, "# tail", "# other", 1),
			entries: []string{"changed ComposeService web 2-6>2-6"}},
		{name: "top level only", path: "compose.yaml", before: services, after: strings.Replace(services, "v: {}", "w: {}", 1)},
		{name: "null service", path: "compose.yaml", before: "services:\n  web:\n    image: a\n",
			after: "services:\n  web:\n    image: a\n  job:\n"},
		{name: "alias to a changed anchor", path: "compose.yaml",
			before:    "x-a: &a\n  image: q\nservices:\n  one: *a\n  two:\n    <<: *a\n  three:\n    image: z\n",
			after:     "x-a: &a\n  image: r\nservices:\n  one: *a\n  two:\n    <<: *a\n  three:\n    image: z\n",
			residuals: []string{"merged-configuration 2/2"}},
		{name: "services on one line", path: "compose.yaml", before: "services: {a: {image: x}, b: {image: y}}\n",
			after: "services: {a: {image: x}, b: {image: z}}\n", residuals: []string{"shared-lines 2/2"}},
		{name: "value continued left of its key", path: "compose.yaml",
			before:    "services:\n  web:\n    command: \"a\n b\n\"\n  db:\n    image: b\n",
			after:     "services:\n  web:\n    command: \"a\n c\n\"\n  db:\n    image: b\n",
			residuals: []string{"unbounded-block 1/1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries, residuals := blockDelta(t, tc.path, tc.before, tc.after)
			if !slices.Equal(entries, tc.entries) || !slices.Equal(residuals, tc.residuals) {
				t.Fatalf("entries %q residuals %q, want %q %q", entries, residuals, tc.entries, tc.residuals)
			}
		})
	}
}

// LP2-171: delta names the Taskfile tasks and workflow jobs that were added, removed or changed. Each edit is
// seeded at lines written here, so no other entry may be listed, and a change outside every block is a residual.
func TestDeltaTaskAndJobBlocksAgreeWithSeededEdits(t *testing.T) {
	const flow = ".github/workflows/ci.yml"
	const workflow = "on: push\njobs:\n  build:\n    name: Build all\n    # why\n    runs-on: a\n    steps:\n      - run: |\n          one\n          # two\n\n  test:\n    runs-on: b\n"
	const tasks = "version: '3'\nvars:\n  X: y\ntasks:\n  build:\n    cmds:\n      - go build\n  lint: golangci-lint run\n\n  test:\n    deps: [build]\n"
	edit := func(src, old, new string) string {
		if !strings.Contains(src, old) {
			t.Fatalf("no %q to edit", old)
		}
		return strings.Replace(src, old, new, 1)
	}
	for _, tc := range []struct {
		name, path, before, after string
		entries, residuals        []string
		outside                   bool
	}{
		{name: "job changed in a block scalar", path: flow, before: workflow, after: edit(workflow, "# two", "# three"),
			entries: []string{"changed GHAJob build 3-10>3-10"}},
		{name: "job added at the end", path: flow, before: workflow, after: workflow + "  ship:\n    runs-on: c\n",
			entries: []string{"added GHAJob ship ->14-15"}},
		{name: "job removed", path: flow, before: workflow, after: edit(workflow, "  test:\n    runs-on: b\n", ""),
			entries: []string{"removed GHAJob test 12-13>-"}, outside: false},
		{name: "job renamed", path: flow, before: workflow, after: edit(workflow, "  test:", "  check:"),
			entries: []string{"added GHAJob check ->12-13", "removed GHAJob test 12-13>-"}},
		{name: "line outside the jobs", path: flow, before: workflow, after: edit(workflow, "on: push", "on: pull_request"),
			outside: true},
		{name: "workflow line ends", path: flow, before: workflow, after: strings.ReplaceAll(workflow, "\n", "\r\n")},
		{name: "task changed", path: "Taskfile.yml", before: tasks, after: edit(tasks, "go build", "go build ./..."),
			entries: []string{"changed TaskfileTask build 5-7>5-7"}},
		{name: "task added", path: "Taskfile.yml", before: tasks, after: tasks + "  fmt: gofmt -l .\n",
			entries: []string{"added TaskfileTask fmt ->12-12"}},
		{name: "task removed", path: "Taskfile.yml", before: tasks, after: edit(tasks, "  lint: golangci-lint run\n", ""),
			entries: []string{"removed TaskfileTask lint 8-8>-"}},
		{name: "task renamed", path: "Taskfile.yml", before: tasks, after: edit(tasks, "  lint:", "  vet:"),
			entries: []string{"added TaskfileTask vet ->8-8", "removed TaskfileTask lint 8-8>-"}},
		{name: "line outside the tasks", path: "Taskfile.yml", before: tasks, after: edit(tasks, "X: y", "X: z"), outside: true},
		{name: "comment above a task", path: "Taskfile.yml", before: tasks, after: edit(tasks, "  build:\n", "  # b\n  build:\n"),
			outside: true},
		{name: "tasks reordered", path: "Taskfile.yml", before: "version: '3'\ntasks:\n  a: x\n  b: y\n",
			after: "version: '3'\ntasks:\n  b: y\n  a: x\n", outside: true},
		{name: "alias to a changed anchor", path: "Taskfile.yml",
			before:    "version: '3'\nx-c: &c [a]\ntasks:\n  one:\n    cmds: *c\n  two:\n    <<: {cmds: *c}\n",
			after:     "version: '3'\nx-c: &c [b]\ntasks:\n  one:\n    cmds: *c\n  two:\n    <<: {cmds: *c}\n",
			residuals: []string{"merged-configuration 2/2"}, outside: true},
		{name: "repeated task name", path: "Taskfile.yml", before: "version: '3'\ntasks:\n  a: x\n  \"a\": y\n",
			after: "version: '3'\ntasks:\n  a: z\n  \"a\": y\n", residuals: []string{"repeated-name 1/1"}, outside: true},
		{name: "repeated namespaced task", path: "Taskfile.yml", before: "version: '3'\ntasks:\n  a:b: x\n  a:b: y\n",
			after: "version: '3'\ntasks:\n  a:b: z\n  a:b: y\n", residuals: []string{"repeated-name 1/1"}, outside: true},
		{name: "task and job named like their section", path: "Taskfile.yml", before: "version: '3'\ntasks:\n  tasks: x\n  jobs: y\n",
			after:   "version: '3'\ntasks:\n  tasks: z\n  jobs: w\n",
			entries: []string{"changed TaskfileTask jobs 4-4>4-4", "changed TaskfileTask tasks 3-3>3-3"}},
		{name: "job named jobs", path: flow, before: "on: push\njobs:\n  jobs:\n    runs-on: x\n",
			after: "on: push\njobs:\n  jobs:\n    runs-on: y\n", entries: []string{"changed GHAJob jobs 3-4>3-4"}},
		{name: "tasks on one line", path: "Taskfile.yml", before: "version: '3'\ntasks: {a: x, b: y}\n",
			after: "version: '3'\ntasks: {a: x, b: z}\n", residuals: []string{"shared-lines 2/2"}, outside: true},
		{name: "repeated job name", path: flow, before: "on: push\njobs:\n  a:\n    runs-on: x\n  a:\n    runs-on: y\n",
			after:     "on: push\njobs:\n  a:\n    runs-on: z\n  a:\n    runs-on: y\n",
			residuals: []string{"partial-input 2/2"}},
		{name: "broken workflow", path: flow, before: workflow, after: workflow + "  x: [\n",
			residuals: []string{"partial-input 4/0"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries, residuals := blockDelta(t, tc.path, tc.before, tc.after)
			if !slices.Equal(entries, tc.entries) || !slices.Equal(residuals, tc.residuals) {
				t.Errorf("entries %q residuals %q, want %q %q", entries, residuals, tc.entries, tc.residuals)
			}
			if got := outsideBlocks(t, tc.path, tc.before, tc.after); got != tc.outside {
				t.Errorf("outside-blocks %v, want %v", got, tc.outside)
			}
		})
	}
}

func outsideBlocks(t *testing.T, path, before, after string) bool {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var results [2]lang.Result
	for i, src := range []string{before, after} {
		if results[i], err = reader.Extract(t.Context(), lang.File{Path: path, Src: []byte(src)}); err != nil {
			t.Fatal(err)
		}
	}
	doc := view.Delta(path, results[0], results[1], view.Sources{Before: []byte(before), After: []byte(after)})
	return slices.ContainsFunc(doc.Residuals, func(r view.DeltaDocResidual) bool { return r.Reason == "outside-blocks" })
}
