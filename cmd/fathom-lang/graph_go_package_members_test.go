package main

import (
	"encoding/json"
	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type goPackageClosureFixture struct {
	Name         string
	Files        map[string]string
	Expand       bool
	ImporterStop string `json:"importer_stop"`
	Kinds        string
	MemberPaths  []string `json:"member_paths"`
}

func goPackageClosureFixtures(t *testing.T) []goPackageClosureFixture {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", "go-package-members.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []goPackageClosureFixture
	if err := json.Unmarshal(body, &fixtures); err != nil {
		t.Fatal(err)
	}
	return fixtures
}

func TestClosureExpandsUnconditionalGoPackages(t *testing.T) {
	for _, fixture := range goPackageClosureFixtures(t) {
		if fixture.Name == "pack reference also names directory" || fixture.Name == "supplied resolver" {
			// Covered through the graph adapter, which can accept these readers.
			continue
		}
		t.Run(fixture.Name, func(t *testing.T) {
			root := writeTree(t, fixture.Files)
			args := []string{"closure", "-root", root}
			if fixture.Kinds != "" {
				args = append(args, "-deps-kinds", fixture.Kinds)
			}
			wire, stderr, code := runGraph(t, append(args, "p.go")...)
			if code != 0 || stderr != "" {
				t.Fatalf("closure exited %d: %s", code, stderr)
			}
			var report closureReport
			if err := json.Unmarshal([]byte(wire), &report); err != nil {
				t.Fatal(err)
			}
			var expanded []string
			for _, arc := range report.Arcs {
				if arc.Detail == "package-member" {
					if arc.From != "d:dep/" || arc.Kind != "deps" || arc.Line != 0 {
						t.Errorf("unattributed package member: %+v", arc)
					}
					expanded = append(expanded, arc.To[2:])
				}
			}
			slices.Sort(expanded)
			if !slices.Equal(expanded, fixture.MemberPaths) {
				t.Errorf("package-member targets %v, want %v", expanded, fixture.MemberPaths)
			}
			if fixture.ImporterStop != "" && !slices.ContainsFunc(report.Stoppers, func(stopper compose.StopperOut) bool {
				return stopper.ID == "f:p.go" && stopper.Class == "may" && slices.ContainsFunc(stopper.Stops, func(stop compose.StopOut) bool {
					return stop.Code == fixture.ImporterStop
				})
			}) {
				t.Errorf("importer has no %q may stop: %+v", fixture.ImporterStop, report.Stoppers)
			}
			if fixture.Kinds == "embed" || fixture.Name == "nested module" {
				return
			}
			if report.Complete != fixture.Expand {
				t.Errorf("complete = %v, want %v; stoppers %+v", report.Complete, fixture.Expand, report.Stoppers)
			}
			if !fixture.Expand && !slices.ContainsFunc(report.Stoppers, func(stopper compose.StopperOut) bool {
				return stopper.ID == "d:dep/" && stopper.Class == "may" && slices.ContainsFunc(stopper.Stops, func(stop compose.StopOut) bool {
					return stop.Code == "directory-dependency"
				})
			}) {
				t.Errorf("directory stopper missing: %+v", report.Stoppers)
			}
		})
	}
}
