package main

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// discloseJSONManifest marks a JSON Kubernetes manifest whose environment slots
// the generic-json reader does not read.
func discloseJSONManifest(result *lang.Result, src []byte) {
	if result.Dialect != "generic-json" {
		return
	}
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(src, []byte("\ufeff"))))
	for {
		var document any
		if decoder.Decode(&document) != nil {
			return
		}
		if holdsK8sEnvironment(document) {
			result.Unresolved = append(result.Unresolved, lang.Unresolved{Edge: "k8s.env", Reason: "manifest-format-unread", Line: 1})
			result.Incomplete = true
			return
		}
	}
}

// holdsK8sEnvironment reports whether an object, or a List item, has a
// container with env or envFrom, or a container list of another shape.
func holdsK8sEnvironment(document any) bool {
	object, _ := document.(map[string]any)
	kind, _ := object["kind"].(string)
	if version, _ := object["apiVersion"].(string); version == "" || kind == "" {
		return false
	}
	if items, ok := object["items"].([]any); ok && strings.HasSuffix(kind, "List") {
		for _, item := range items {
			if holdsK8sEnvironment(item) {
				return true
			}
		}
		return false
	}
	for _, path := range []string{"spec", "spec.template.spec", "spec.jobTemplate.spec.template.spec", "template.spec"} {
		pod := object
		for _, key := range strings.Split(path, ".") {
			pod, _ = pod[key].(map[string]any)
		}
		for _, list := range []string{"initContainers", "containers"} {
			containers, ok := pod[list].([]any)
			if !ok && pod[list] != nil {
				return true
			}
			for _, item := range containers {
				container, ok := item.(map[string]any)
				if !ok || container["env"] != nil || container["envFrom"] != nil {
					return true
				}
			}
		}
	}
	return false
}
