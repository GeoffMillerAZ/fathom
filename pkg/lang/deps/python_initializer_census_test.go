package deps

import (
	"cmp"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
)

// The check this one replaced: a search for substrings.
func pythonSubstringCheck(src []byte, _ string) bool {
	for _, token := range []string{"__path__", "__spec__", "__package__", "declare_namespace", "extend_path",
		"meta_path", "path_hooks", "__import__", "importlib", "exec", "eval", "getattr", "setattr", "globals", "sys"} {
		if strings.Contains(string(src), token) {
			return true
		}
	}
	return false
}

type pythonCensusImport struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Raw  string `json:"raw"`
}

type pythonCensusArc struct {
	pythonCensusImport
	To string `json:"to"`
}

// TestPythonInitializerCensus reads one checked-out project three times: with
// the substring check, with the check on names and with no check. It asks what
// only the check stops and lists the arcs of the imports that are not stopped.
func TestPythonInitializerCensus(t *testing.T) {
	root, output := os.Getenv("LP2137_PROJECT"), os.Getenv("LP2137_OUT")
	if root == "" || output == "" {
		t.Skip("set LP2137_PROJECT and LP2137_OUT")
	}
	repo := os.DirFS(root)
	var files []string
	if err := fs.WalkDir(repo, ".", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() && strings.HasSuffix(name, ".py") {
			files = append(files, name)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Sample: at most 1200 files of a project, every k-th in path order.
	step := (len(files) + 1199) / 1200
	sampled := files[:0:0]
	for i := 0; i < len(files); i += step {
		sampled = append(sampled, files[i])
	}
	files = sampled
	current := pythonInitializerCheck
	defer func() { pythonInitializerCheck = current }()
	read := func(check func([]byte, string) bool) (map[pythonCensusImport]bool, []pythonCensusArc) {
		pythonInitializerCheck = check
		stopped := map[pythonCensusImport]bool{}
		var arcs []pythonCensusArc
		reader := &Reader{}
		for _, name := range files {
			src, err := fs.ReadFile(repo, name)
			if err != nil {
				t.Fatal(err)
			}
			got, err := reader.ReadFile(context.Background(), repo, Input{Path: name}, src)
			if err != nil {
				t.Fatal(err)
			}
			for _, u := range got.Unknowns {
				if u.Code == UnknownMissingConfig && u.Raw != "" {
					stopped[pythonCensusImport{name, u.Line, u.Raw}] = true
				}
			}
			for _, e := range got.Edges {
				if e.Resolution == ResolvedFile && e.Raw != "" && e.Line > 0 {
					arcs = append(arcs, pythonCensusArc{pythonCensusImport{name, e.Line, e.Raw}, e.To})
				}
			}
		}
		return stopped, arcs
	}
	before, _ := read(pythonSubstringCheck)
	never, _ := read(func([]byte, string) bool { return false })
	after, arcs := read(current)
	report := struct {
		Files     int                  `json:"files"`
		Alone     int                  `json:"stopped_by_substrings_alone"`
		Freed     int                  `json:"no_longer_stopped"`
		NewStops  []pythonCensusImport `json:"newly_stopped"`
		StillStop []pythonCensusImport `json:"still_stopped"`
		Arcs      []pythonCensusArc    `json:"arcs"`
	}{Files: len(files)}
	for key := range before {
		if never[key] {
			continue
		}
		report.Alone++
		if after[key] {
			report.StillStop = append(report.StillStop, key)
		} else {
			report.Freed++
		}
	}
	for key := range after {
		if !before[key] {
			report.NewStops = append(report.NewStops, key)
		}
	}
	for _, arc := range arcs {
		if !after[arc.pythonCensusImport] {
			report.Arcs = append(report.Arcs, arc)
		}
	}
	order := func(a, b pythonCensusImport) int {
		return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Raw, b.Raw))
	}
	slices.SortFunc(report.NewStops, order)
	slices.SortFunc(report.StillStop, order)
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, data, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("files %d, alone %d, freed %d, new %d, arcs %d", report.Files, report.Alone, report.Freed, len(report.NewStops), len(report.Arcs))
}
