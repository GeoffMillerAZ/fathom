package extractor

import (
	"fmt"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/core"
)

func dockerDoor(t *testing.T, src string) DocResult {
	t.Helper()
	x, err := NewDockerfileExtractor()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = x.Close() })
	res, err := x.ExtractDoorDoc("svc", "Dockerfile", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if res.Incomplete != "" {
		t.Fatalf("read incomplete: %s", res.Incomplete)
	}
	return res
}

func dockerSymbols(res DocResult, kind core.SourceKind) []string {
	var got []string
	for _, n := range res.Nodes {
		if n.Kind == kind {
			got = append(got, fmt.Sprintf("%s %d-%d", n.Name, n.Line, n.EndLine))
		}
	}
	slices.Sort(got)
	return got
}

// One FROM instruction is one stage, under its alias where it has one.
func TestDockerfileOneStageForEachFrom(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
		fromStage string
	}{
		{name: "one image", src: "FROM alpine\n", want: []string{"alpine 1-1"}},
		{name: "repeated image", src: "FROM alpine\nFROM alpine\n", want: []string{"stage[0] 1-1", "stage[1] 2-2"}},
		{name: "alias used as a base", src: "FROM golang AS build\nFROM build\n", want: []string{"build 1-1", "stage[1] 2-2"},
			fromStage: "stage[1]>build"},
		{name: "argument named like an alias", src: "ARG build=1\nFROM golang AS build\nFROM build\n",
			want: []string{"stage[0] 2-2", "stage[1] 3-3"}, fromStage: "stage[1]>stage[0]"},
		{name: "a later stage named like an earlier image", src: "FROM golang\nFROM alpine AS golang\n",
			want: []string{"golang 2-2", "stage[0] 1-1"}},
		{name: "argument named like the image", src: "ARG alpine=1\nFROM alpine\n", want: []string{"stage[0] 2-2"}},
		{name: "continued FROM", src: "FROM \\\n  alpine AS a\n", want: []string{"a 1-2"}},
		{name: "backtick escape", src: "# escape=`\nFROM alpine AS a\nRUN echo `\n  hi\nFROM a AS z\n",
			want: []string{"a 2-2", "z 5-5"}, fromStage: "z>a"},
		{name: "shell RUN that starts with a bracket", src: "FROM alpine AS a\nRUN [ \"a\" ] || true\nFROM a AS b\n",
			want: []string{"a 1-1", "b 3-3"}, fromStage: "b>a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := dockerDoor(t, tc.src)
			if got := dockerSymbols(res, core.KindDockerStage); !slices.Equal(got, tc.want) {
				t.Errorf("stages = %q, want %q", got, tc.want)
			}
			for _, f := range res.Facts {
				if f.Key == "docker.stage.index" && !slices.ContainsFunc(res.Nodes, func(n core.SymbolNode) bool {
					return n.Kind == core.KindDockerStage && n.Name == f.Entity && n.Line == f.Line
				}) {
					t.Errorf("a stage fact on no stage: %+v", f)
				}
			}
			got := ""
			for _, r := range res.Refs {
				// A call resolves by name, so it may only name a symbol that is the stage the FROM builds on.
				if r.Edge == "call" && r.From != r.To && tc.fromStage == "" &&
					slices.ContainsFunc(res.Nodes, func(n core.SymbolNode) bool { return n.Name == r.To }) {
					t.Errorf("a base image resolves to a symbol: %+v", r)
				}
				if r.Edge == "docker.from_stage" {
					got = r.From + ">" + r.To
				}
				if !slices.ContainsFunc(res.Nodes, func(n core.SymbolNode) bool { return n.Name == r.From }) {
					t.Errorf("a reference from no symbol: %+v", r)
				}
			}
			if got != tc.fromStage {
				t.Errorf("stage edge = %q, want %q", got, tc.fromStage)
			}
		})
	}
}
