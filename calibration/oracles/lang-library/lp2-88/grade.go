package main

import (
	"encoding/json"
	"os"
	"path"
	"slices"
	"strings"
)

type link struct {
	Family, Edge, Status, Reason string
	From                         struct{ Path, Key string }
	To                           *struct{ Path, Key string }
}

type score struct {
	Linked     int            `json:"kustomize_linked"`
	IntoRoot   map[string]int `json:"into_a_refused_root"`
	FromRoot   map[string]int `json:"from_a_refused_root"`
	Into       []string       `json:"into_edges"`
	References map[string]int `json:"generator_references"`
}

// grade scores one tree's link rows against its recorded roots.
func grade(rootsFile, linksFile string) score {
	var recorded []root
	var report struct{ Links []link }
	for name, into := range map[string]any{rootsFile: &recorded, linksFile: &report} {
		data, err := os.ReadFile(name)
		check(err)
		check(json.Unmarshal(data, into))
	}
	refused := map[string]string{}
	for _, r := range recorded {
		if r.Outcome == "refused" {
			refused[r.Root] = r.Class
		}
	}
	out := score{IntoRoot: map[string]int{}, FromRoot: map[string]int{}, Into: []string{}, References: map[string]int{}}
	for _, l := range report.Links {
		if l.Family != "kustomize" || l.To == nil {
			continue
		}
		out.Linked++
		if to := path.Dir(l.To.Path); kustomization(path.Base(l.To.Path)) && refused[to] != "" {
			out.IntoRoot[refused[to]]++
			out.Into = append(out.Into, l.From.Path+" "+l.To.Path)
		}
		if class := refused[path.Dir(l.From.Path)]; class != "" {
			out.FromRoot[class]++
		}
	}
	slices.Sort(out.Into)
	seen := map[ref]bool{}
	for _, r := range recorded {
		for _, want := range r.Refs {
			if seen[want] {
				continue
			}
			seen[want] = true
			result := "no-row"
			for _, l := range report.Links {
				if l.From.Path != want.From || l.Edge != want.Edge || !strings.HasSuffix(l.From.Key, "/"+want.Object[strings.LastIndex(want.Object, "/")+1:]) {
					continue
				}
				switch {
				case l.To != nil && l.To.Path == want.Kustomization:
					result = "linked"
				case l.Status == "unknown" && result != "linked":
					result = "unknown"
				case result == "no-row":
					result = "other-target"
				}
			}
			// A patch writes some references, and the row is then in its file.
			if result != "linked" && slices.ContainsFunc(report.Links, func(l link) bool {
				return l.From.Path != want.From && l.Edge == want.Edge && l.To != nil && l.To.Path == want.Kustomization &&
					strings.HasSuffix(l.From.Key, "/"+want.Object[strings.LastIndex(want.Object, "/")+1:])
			}) {
				result = "linked-in-a-patch"
			}
			out.References[result]++
		}
	}
	return out
}
