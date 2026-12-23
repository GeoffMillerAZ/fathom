package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// The verb hands each template its bytes, which the join reads.
func TestLinksHelmValues(t *testing.T) {
	root := writeTree(t, map[string]string{
		"c/Chart.yaml":          "apiVersion: v2\nname: c\nversion: 1.0.0\n",
		"c/values.yaml":         "name: SECRET\n",
		"c/templates/cm.yaml":   "kind: ConfigMap\nmetadata:\n  name: {{ .Values.name }}\n  labels: {{ .Values.gone }}\n",
		"c/templates/_h.tpl":    "{{ define \"h\" }}{{ .Values.name }}{{ end }}\n",
		"c/templates/NOTES.txt": "{{ .Values.name }}\n",
	})
	schema, stderr, code := runCmd(t, "schema", "links")
	if code != 0 {
		t.Fatalf("schema exit %d: %s", code, stderr)
	}
	out, stderr, code := runCmd(t, "links", "-root", root, "-family", "helm-values")
	if code != 0 {
		t.Fatalf("links exit %d: %s", code, stderr)
	}
	if err := schemaChecker(t, "links", []byte(schema))([]byte(out)); err != nil {
		t.Fatal(err)
	}
	var report linksReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if len(report.Links) != 4 || strings.Contains(out, "SECRET") {
		t.Fatalf("links %s", out)
	}
}
