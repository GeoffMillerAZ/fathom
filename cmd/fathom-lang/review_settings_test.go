package main

import (
	"fmt"
	"strings"
	"testing"
)

// settingRows renders each settings row as path, key, readers and reason.
func settingRows(rep reviewReport) string {
	var b strings.Builder
	for _, s := range rep.Settings {
		fmt.Fprintf(&b, "%s %s", s.Path, s.Key)
		for _, r := range s.Readers {
			fmt.Fprintf(&b, " %s:%d", r.Path, r.Line)
		}
		if s.Unknown != "" {
			fmt.Fprintf(&b, " ?%s", s.Unknown)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func TestReviewNamesReadersOfChangedSettings(t *testing.T) {
	chart := map[string]string{
		"c/Chart.yaml":          "apiVersion: v2\nname: c\nversion: 1.0.0\n",
		"c/values.yaml":         "replicas: 2\nres:\n  cpu: secretold\nunused: 1\n",
		"c/values-prod.yaml":    "replicas: 3\n",
		"c/templates/dep.yaml":  "a: {{ .Values.replicas }}\nb: {{ toYaml .Values.res }}\n",
		"c/templates/more.yaml": "{{ with .Values.res }}\nc: {{ .cpu }}\n{{ end }}\n",
		"t/main.tf":             "variable \"ha\" {\n  type = bool\n}\nvariable \"size\" {\n  default = 1\n}\nresource \"x\" \"y\" {\n  count = var.ha ? 1 : 0\n  n     = \"${var.size}\"\n}\n",
		"t/terraform.tfvars":    "ha = false\nother = 1\n",
	}
	edit := func(changes map[string]string) map[string]string {
		next := map[string]string{}
		for k, v := range chart {
			next[k] = v
		}
		for k, v := range changes {
			next[k] = v
		}
		return next
	}
	next := edit(map[string]string{
		"c/values.yaml":      "replicas: 0\nres:\n  cpu: secretnew\nunused: 2\n",
		"c/values-prod.yaml": "replicas: 4\n",
		"t/terraform.tfvars": "ha = true # why\nother =   1\n",
		"t/main.tf":          strings.Replace(chart["t/main.tf"], "default = 1", "default = 2", 1),
	})
	rep, raw, _ := runReview(t, chart, next)
	want := `c/values-prod.yaml replicas c/templates/dep.yaml:1
c/values.yaml replicas c/templates/dep.yaml:1
c/values.yaml res.cpu c/templates/dep.yaml:2 c/templates/more.yaml:2
c/values.yaml unused
t/main.tf size t/main.tf:9
t/terraform.tfvars ha t/main.tf:8
`
	if got := settingRows(rep); got != want {
		t.Errorf("settings:\n%s\nwant:\n%s", got, want)
	}
	if strings.Contains(string(raw), "secret") {
		t.Error("a value is printed")
	}

	// A variables file beside no declaration of its names is used elsewhere.
	apart := map[string]string{"e/backend.tf": "terraform {}\n", "e/prod.tfvars": "ha = false\n"}
	rep, _, _ = runReview(t, apart, map[string]string{"e/backend.tf": apart["e/backend.tf"], "e/prod.tfvars": "ha = true\n"})
	if got, want := settingRows(rep), "e/prod.tfvars ha ?module-not-found\n"; got != want {
		t.Errorf("settings:\n%s\nwant:\n%s", got, want)
	}

	for name, tc := range map[string]struct {
		file, src, reason string
	}{
		"root":       {"c/templates/w.yaml", "{{ toYaml . }}\n", "whole-value"},
		"included":   {"c/templates/w.yaml", "{{ define \"d\" }}{{ toYaml . }}{{ end }}{{ include \"d\" $ }}\n", "whole-value"},
		"whole":      {"c/templates/w.yaml", "{{ toYaml .Values }}\n", "whole-value"},
		"computed":   {"c/templates/w.yaml", "{{ index .Values .Release.Name }}\n", "computed-access"},
		"include":    {"c/templates/w.yaml", "{{ include .Values.n . }}\n", "needs-render"},
		"unparsed":   {"c/templates/w.yaml", "{{ if }}\n", "unreadable"},
		"rewritten":  {"c/templates/w.yaml", "{{ $_ := set .Values \"replicas\" 1 }}\n", "values-rewritten"},
		"passed":     {"m/main.tf", "resource \"helm_release\" \"r\" {\n  values = [file(\"../c/values.yaml\")]\n}\n", "file-passed-elsewhere"},
		"dependency": {"c/Chart.yaml", chart["c/Chart.yaml"] + "dependencies:\n  - name: d\n    condition: replicas\n", "dependency-condition"},
	} {
		t.Run(name, func(t *testing.T) {
			before := edit(map[string]string{tc.file: tc.src})
			after := map[string]string{}
			for k, v := range before {
				after[k] = v
			}
			after["c/values.yaml"] = strings.Replace(chart["c/values.yaml"], "replicas: 2", "replicas: 0", 1)
			rep, _, _ := runReview(t, before, after)
			if len(rep.Settings) != 1 || rep.Settings[0].Unknown != tc.reason {
				t.Errorf("settings %+v, want %s", rep.Settings, tc.reason)
			}
		})
	}
}
