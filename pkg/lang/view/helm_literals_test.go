package view_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const helmLiteralSeed = `apiVersion: apps/v1
kind: Deployment
spec:
  template:
    spec:
      initContainers:
        {{- include "x.init" . | nindent 8 }}
      containers:
        - name: web
          image: redis:7.2
          env:
            - name: API_ADDR
              value: {{ .Values.addr }}
            {{- if .Values.debug }}
            - name: "DEBUG_FLAG" # note
              valueFrom:
                secretKeyRef:
                  name: not-an-env
                  key: k
            {{- end }}
            - value: x
              name: LATE_NAME
            - name: {{ .Values.key }}
            {{- toYaml .Values.env | nindent 12 }}
          resources:
            {{- toYaml .Values.resources | nindent 12 }}
        - name: side
          image: "{{ .Values.image }}:1"
          {{- with .Values.extra }}
          env:
            {{- toYaml . | nindent 12 }}
          {{- end }}
          envFrom:
            - configMapRef:
                name: c
{{/*
          image: commented:1
*/}}
`

func helmLiteralTree() fstest.MapFS {
	return fstest.MapFS{
		"chart/Chart.yaml":            {Data: []byte("apiVersion: v2\nname: x\nversion: 0.1.0\n")},
		"chart/templates/web.yaml":    {Data: []byte(helmLiteralSeed)},
		"chart/templates/_h.tpl":      {Data: []byte("image: helper:1\n")},
		"chart/templates/NOTES.txt":   {Data: []byte("image: notes:1\n")},
		"chart/templates/common.yaml": {Data: []byte("{{- include \"lib.deployment\" . }}\n")},
		"main.go":                     {Data: []byte("package main\nimport \"os\"\nfunc main() { os.Getenv(\"API_ADDR\"); os.Getenv(\"NOWHERE\") }\n")},
	}
}

func TestHelmTemplateLiteralsAreReadOrCounted(t *testing.T) {
	got := envJoin(t, helmLiteralTree())
	answers := envAnswers(got)
	for key, want := range map[string]string{
		"API_ADDR": "unknown program-not-linked", "DEBUG_FLAG": "unknown image-not-built", "LATE_NAME": "unknown image-not-built",
		"NOWHERE": "unknown helm-template",
	} {
		if answers[key] != want {
			t.Errorf("%s: %q, want %q", key, answers[key], want)
		}
	}
	if len(answers) != 4 {
		t.Errorf("keys: %v", answers)
	}
	var gaps []string
	for _, gap := range got.Gaps {
		gaps = append(gaps, fmt.Sprintf("%s:%d %s %s", strings.TrimPrefix(gap.Path, "chart/templates/"), gap.Line, gap.Side, gap.Reason))
	}
	want := []string{
		"common.yaml:1 manifest helm-template",
		"web.yaml:7 manifest helm-template",
		"web.yaml:23 manifest helm-template",
		"web.yaml:24 manifest helm-template",
		"web.yaml:28 manifest helm-template",
		"web.yaml:31 manifest helm-template",
		"web.yaml:33 manifest helm-template",
	}
	if !slices.Equal(gaps, want) {
		t.Errorf("gaps:\n%s", strings.Join(gaps, "\n"))
	}

	tree := view.ReadEnvTree(t.Context(), helmLiteralTree(), view.TreeOptions{})
	var images []string
	for _, e := range view.Inventory(tree.Files) {
		images = append(images, fmt.Sprintf("%s:%d %s %q", strings.TrimPrefix(e.Source.Path, "chart/templates/"), e.Source.Line, e.PinClass, e.Reference))
	}
	want = []string{
		`common.yaml:1 unknown ""`,
		`web.yaml:7 unknown ""`,
		`web.yaml:10 tag "redis:7.2"`,
		`web.yaml:28 unknown ""`,
	}
	if !slices.Equal(images, want) {
		t.Errorf("images:\n%s", strings.Join(images, "\n"))
	}
}

// A site the line indent or a later line hides is still a gap.
func TestHelmTemplateHiddenSitesAreCounted(t *testing.T) {
	const head = "kind: Pod\nspec:\n  containers:\n    - name: c\n"
	for name, c := range map[string]struct {
		body string
		line int
	}{
		"helper after a mapping key":       {"      resources:\n        limits: {}\n    {{ include \"x.sidecars\" . }}\n", 7},
		"helper after an env value":        {"      env:\n        - name: A\n          value: b\n        {{ include \"x.env\" . }}\n", 8},
		"helper at column 0":               {"      env:\n        - name: A\n          value: b\n{{- include \"x.env\" . }}\n", 8},
		"indented helper beside a mapping": {"      resources:\n        limits: {}\n      {{- include \"x.env\" . | nindent 6 }}\n", 7},
		"flow value on the next line":      {"      env: # list\n        [{name: Z}]\n", 6},
		"list filling a key at its column": {"      volumeMounts:\n      {{- toYaml .Values.m | nindent 6 }}\n", 0},
		"list at the column of its key":    {"      env:\n      - name: A\n      {{- toYaml .Values.env | nindent 6 }}\n", 7},
	} {
		got := envJoin(t, fstest.MapFS{
			"c/Chart.yaml":       {Data: []byte("apiVersion: v2\nname: x\nversion: 0.1.0\n")},
			"c/templates/p.yaml": {Data: []byte(head + c.body)},
		})
		var lines []int
		for _, gap := range got.Gaps {
			lines = append(lines, gap.Line)
		}
		want := []int{c.line}
		if c.line == 0 {
			want = nil
		}
		if !slices.Equal(lines, want) {
			t.Errorf("%s: gap lines %v, want %v", name, lines, want)
		}
	}
}
