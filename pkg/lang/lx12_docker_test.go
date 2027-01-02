package lang_test

import (
	"reflect"
	"testing"
)

// The standalone reader renames colliding stages and rebuilds ARG and
// ENV symbols. Tag sites must stay with their source instruction.
func TestLX12DockerTagLocations(t *testing.T) {
	r := newReader(t)
	for _, tc := range []struct {
		name, src string
		want      []int
	}{
		{"same base twice", "ARG VERSION=3\nFROM alpine:$VERSION AS build\nENV TEST=yes\nFROM alpine:3 AS final\n", []int{2, 4}},
		{"stage order", "FROM debian AS base\nARG K=value\nFROM base AS final\n", []int{1, 3}},
		{"continued image", "FROM --platform=linux/amd64 \\\n  alpine:3 AS build\n", []int{2}},
		{"continued alias", "FROM alpine:3 \\\n  AS build\n", []int{1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := extract(t, r, "Dockerfile", tc.src)
			checkJoins(t, res)
			var lines []int
			for _, ref := range res.References {
				if ref.Edge == "call" {
					lines = append(lines, ref.Line)
					if len(ref.Lines) > 0 {
						t.Errorf("document reference has code lines: %+v", ref)
					}
				}
			}
			if !reflect.DeepEqual(lines, tc.want) {
				t.Fatalf("tag lines %v, want %v: %+v", lines, tc.want, res.References)
			}
		})
	}
}
