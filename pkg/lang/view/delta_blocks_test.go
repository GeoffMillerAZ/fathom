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
