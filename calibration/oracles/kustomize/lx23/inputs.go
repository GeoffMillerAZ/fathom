package main

import (
	"regexp"

	"sigs.k8s.io/kustomize/api/types"
	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"
)

// Use typed declarations for content and kyaml for positions. This oracle
// reads the pinned files only. Never expand a remote, chart or generator.
type declaredInput struct {
	Field  string
	Line   int
	Image  *types.Image `json:",omitempty"`
	Chart  string       `json:",omitempty"`
	Remote bool         `json:",omitempty"`
}

var remoteSource = regexp.MustCompile(`(?i)^(?:[a-z][a-z0-9+.-]*::|[a-z][a-z0-9+.-]*://|[^/@:]+@[^/:]+:|git@|github[.]com[/:]|gitlab[.]com[/:]|bitbucket[.]org[/:])`)

func writtenInputs(src []byte, k types.Kustomization) []declaredInput {
	root, err := kyaml.Parse(string(src))
	if err != nil {
		panic(err)
	}
	rows := []declaredInput{}
	// A missing position must fail the comparison, never shrink its denominator.
	add := func(field string, n int, at func(int) declaredInput) {
		if n == 0 {
			return
		}
		entry := root.Field(field)
		if entry == nil {
			panic("missing list: " + field)
		}
		values, err := entry.Value.Elements()
		if err != nil || len(values) != n {
			panic("ambiguous list: " + field)
		}
		for i, v := range values {
			row := at(i)
			if !row.Remote && row.Image == nil && field != "helmCharts" && field != "helmChartInflationGenerator" {
				continue
			}
			if row.Remote && v.YNode().Kind == kyaml.MappingNode {
				v = v.Field("path").Value
			}
			row.Field = field
			row.Line = v.YNode().Line
			rows = append(rows, row)
		}
	}
	remote := func(path string) declaredInput { return declaredInput{Remote: remoteSource.MatchString(path)} }
	add("images", len(k.Images), func(i int) declaredInput { return declaredInput{Image: &k.Images[i]} })
	add("imageTags", len(k.ImageTags), func(i int) declaredInput { return declaredInput{Image: &k.ImageTags[i]} })
	add("helmCharts", len(k.HelmCharts), func(i int) declaredInput { return declaredInput{Chart: k.HelmCharts[i].Name} })
	add("helmChartInflationGenerator", len(k.HelmChartInflationGenerator), func(i int) declaredInput { return declaredInput{Chart: k.HelmChartInflationGenerator[i].ChartName} })
	for _, group := range []struct {
		field string
		paths []string
	}{
		{"resources", k.Resources}, {"bases", k.Bases}, {"components", k.Components},
		{"generators", k.Generators}, {"transformers", k.Transformers},
	} {
		add(group.field, len(group.paths), func(i int) declaredInput { return remote(group.paths[i]) })
	}
	add("patches", len(k.Patches), func(i int) declaredInput { return remote(k.Patches[i].Path) })
	add("patchesJson6902", len(k.PatchesJson6902), func(i int) declaredInput { return remote(k.PatchesJson6902[i].Path) })
	add("patchesStrategicMerge", len(k.PatchesStrategicMerge), func(i int) declaredInput { return remote(string(k.PatchesStrategicMerge[i])) })
	add("replacements", len(k.Replacements), func(i int) declaredInput { return remote(k.Replacements[i].Path) })
	return rows
}
