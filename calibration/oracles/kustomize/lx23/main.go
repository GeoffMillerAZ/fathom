// Command lx23 inventories typed Kustomize declarations and scalar node spans.
package main

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"

	kyaml "sigs.k8s.io/kustomize/kyaml/yaml"

	"sigs.k8s.io/kustomize/api/types"
)

type declaredPath struct {
	Field string
	Index int
	Name  string
	Line  int
}

type declaredSelector struct {
	Prefix string
	Fields map[string]string
}

type projection struct {
	Decoded              bool
	Inputs               []declaredInput
	Entries              map[string]int
	ScalarResourceSpans  []declaredPath
	Transforms           map[string]string
	PatchSelectors       []declaredSelector
	ResourceSpanUngraded int
}

func main() {
	out := make([]projection, 0, len(os.Args)-1)
	for _, name := range os.Args[1:] {
		raw, err := os.ReadFile(name)
		if err != nil {
			panic(err)
		}
		var k types.Kustomization
		if k.Unmarshal(raw) != nil {
			out = append(out, projection{})
			continue
		}
		n := map[string]int{
			"resources": len(k.Resources), "bases": len(k.Bases), "components": len(k.Components),
			"patches": len(k.Patches), "patchesJson6902": len(k.PatchesJson6902),
			"patchesStrategicMerge": len(k.PatchesStrategicMerge), "labels": len(k.Labels),
			"replacements": len(k.Replacements), "transformers": len(k.Transformers),
			"generators": len(k.Generators), "helmCharts": len(k.HelmCharts),
			"configMapGenerator": len(k.ConfigMapGenerator), "secretGenerator": len(k.SecretGenerator),
		}
		transforms := map[string]string{}
		for field, value := range map[string]string{"namePrefix": k.NamePrefix, "nameSuffix": k.NameSuffix, "namespace": k.Namespace} {
			if value != "" {
				transforms[field] = value
			}
		}
		n["identity-transforms"] = len(transforms)
		spans, ungraded := resourceSpans(raw)
		out = append(out, projection{Decoded: true, Inputs: writtenInputs(raw, k), Entries: n, ScalarResourceSpans: spans, Transforms: transforms, PatchSelectors: patchSelectors(k.Patches), ResourceSpanUngraded: ungraded})
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}

func resourceSpans(src []byte) ([]declaredPath, int) {
	root, err := kyaml.Parse(string(src))
	if err != nil {
		panic(err)
	}
	result := []declaredPath{}
	ungraded := 0
	for _, field := range []string{"resources", "bases", "components"} {
		entry := root.Field(field)
		if entry == nil {
			continue
		}
		values, err := entry.Value.Elements()
		if err != nil {
			continue
		}
		for index, value := range values {
			n := value.YNode()
			if n.Kind != kyaml.ScalarNode || n.Style&(kyaml.LiteralStyle|kyaml.FoldedStyle) != 0 || strings.ContainsAny(n.Value, "\r\n") {
				ungraded++
				continue
			}
			result = append(result, declaredPath{field, index, n.Value, n.Line})
		}
	}
	return result, ungraded
}

func patchSelectors(patches []types.Patch) []declaredSelector {
	selectors := []declaredSelector{}
	for index, patch := range patches {
		if patch.Target == nil {
			continue
		}
		target := patch.Target
		fields := map[string]string{}
		for key, value := range map[string]string{
			"group": target.Gvk.Group, "version": target.Gvk.Version, "kind": target.Gvk.Kind,
			"name": target.Name, "namespace": target.Namespace,
			"labelSelector": target.LabelSelector, "annotationSelector": target.AnnotationSelector,
		} {
			if value != "" {
				fields[key] = value
			}
		}
		selectors = append(selectors, declaredSelector{"kustomize.patches." + strconv.Itoa(index) + ".target", fields})
	}
	return selectors
}
