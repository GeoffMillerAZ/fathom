package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path"
	"slices"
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
	for _, slot := range []string{"spec", "spec.template.spec", "spec.jobTemplate.spec.template.spec", "template.spec"} {
		pod := object
		for _, key := range strings.Split(slot, ".") {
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

// mayHoldJSONManifest reports whether a .json file holds a Kubernetes object at any depth. No resource reader reads
// one. A generic-json file that does not decode may hold one too.
func mayHoldJSONManifest(name, dialect string, src []byte) bool {
	if !strings.EqualFold(path.Ext(name), ".json") {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(src, []byte("\ufeff"))))
	for {
		var document any
		if err := decoder.Decode(&document); err != nil {
			return dialect == "generic-json" && !errors.Is(err, io.EOF)
		}
		if holdsK8sObject(document) {
			return true
		}
	}
}

func holdsK8sObject(value any) bool {
	switch value := value.(type) {
	case []any:
		return slices.ContainsFunc(value, holdsK8sObject)
	case map[string]any:
		version, _ := value["apiVersion"].(string)
		kind, _ := value["kind"].(string)
		if version != "" && kind != "" {
			return true
		}
		for _, item := range value {
			if holdsK8sObject(item) {
				return true
			}
		}
	}
	return false
}
