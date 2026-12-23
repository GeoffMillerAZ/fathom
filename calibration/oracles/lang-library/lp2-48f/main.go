// Command lp2-48f records the scaling bounds the Kubernetes typed field types
// read from a multi-document manifest. It covers the autoscaling v1 and v2
// HorizontalPodAutoscaler and the policy v1 PodDisruptionBudget. Each field is
// decoded alone into its Kubernetes type, so one unreadable field does not hide
// the others. An expression is not a value and is absent. A beta version is not
// decoded at all because fathom withholds it.
//
// Usage: go run . <manifest.yaml> > bounds.json
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"k8s.io/apimachinery/pkg/util/intstr"
	"sigs.k8s.io/yaml"
)

type entry struct {
	Type   string         `json:"type"`
	Name   string         `json:"name"`
	Bounds map[string]any `json:"bounds"`
}

type object struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Metadata   struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Spec map[string]json.RawMessage `json:"spec"`
}

// intField decodes one int32 field. A missing, null or unreadable field has no value.
func intField(raw json.RawMessage) (any, bool) {
	var v *int32
	if json.Unmarshal(raw, &v) != nil || v == nil {
		return nil, false
	}
	return *v, true
}

// intOrStringField decodes one int-or-string field. An expression has no value.
func intOrStringField(raw json.RawMessage) (any, bool) {
	var v *intstr.IntOrString
	if json.Unmarshal(raw, &v) != nil || v == nil {
		return nil, false
	}
	if v.Type == intstr.Int {
		return v.IntVal, true
	}
	if strings.Contains(v.StrVal, "${") || strings.Contains(v.StrVal, "$(") || strings.Contains(v.StrVal, "{{") {
		return nil, false
	}
	return v.StrVal, true
}

func bounds(typ string, spec map[string]json.RawMessage) map[string]any {
	out := map[string]any{}
	add := func(path string, value any, ok bool) {
		if ok {
			out[path] = value
		}
	}
	switch typ {
	case "autoscaling/v1/HorizontalPodAutoscaler", "autoscaling/v2/HorizontalPodAutoscaler":
		v, ok := intField(spec["minReplicas"])
		add("spec.minReplicas", v, ok)
		v, ok = intField(spec["maxReplicas"])
		add("spec.maxReplicas", v, ok)
	case "policy/v1/PodDisruptionBudget":
		v, ok := intOrStringField(spec["minAvailable"])
		add("spec.minAvailable", v, ok)
		v, ok = intOrStringField(spec["maxUnavailable"])
		add("spec.maxUnavailable", v, ok)
	default:
		return nil
	}
	return out
}

func main() {
	src, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "read:", err)
		os.Exit(1)
	}
	var out []entry
	for _, doc := range strings.Split(string(src), "\n---\n") {
		js, err := yaml.YAMLToJSON([]byte(doc))
		if err != nil {
			fmt.Fprintln(os.Stderr, "skip document: not YAML")
			continue
		}
		var o object
		if err := json.Unmarshal(js, &o); err != nil {
			fmt.Fprintln(os.Stderr, "skip document: not an object")
			continue
		}
		typ := o.APIVersion + "/" + o.Kind
		if b := bounds(typ, o.Spec); b != nil {
			out = append(out, entry{Type: typ, Name: o.Metadata.Name, Bounds: b})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Type != out[j].Type {
			return out[i].Type < out[j].Type
		}
		return out[i].Name < out[j].Name
	})
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "encode:", err)
		os.Exit(1)
	}
	os.Stdout.Write(append(data, '\n'))
}
