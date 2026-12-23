package view

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func helmFiles(values []string, templates map[string]string) []FileResult {
	var symbols []lang.Symbol
	for _, k := range values {
		symbols = append(symbols, lang.Symbol{Key: "values." + k, Kind: "HelmValue"})
	}
	files := []FileResult{
		{Path: "c/Chart.yaml", Result: lang.Result{Dialect: "helm"}},
		{Path: "c/values.yaml", Result: lang.Result{Dialect: "helm", Symbols: symbols}},
	}
	for name, src := range templates {
		files = append(files, FileResult{Path: "c/templates/" + name, Src: []byte(src)})
	}
	return files
}

// helmRows is each link as "line key status reason".
func helmRows(links []Link) []string {
	rows := []string{}
	for _, l := range links {
		rows = append(rows, strings.TrimSpace(fmt.Sprintf("%d %s %s %s", l.Line, l.From.Key, l.Status, l.Reason)))
	}
	return rows
}

func TestHelmValuesLinks(t *testing.T) {
	values := []string{"a", "a.b", "a.c", "l", "m", "on", "name", "a.x.y"}
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"field", "{{ .Values.a.b }}\n{{ $.Values.name | quote }}", []string{"1 values.a.b candidate", "2 values.name candidate"}},
		{"not declared", "{{ .Values.a.z }}{{ .Values.a.x.y }}", []string{"1 values.a.x.y unknown key-not-declared", "1 values.a.z unknown key-not-declared"}},
		{"other objects", "{{ .Release.Name }}{{ .Chart.Name }}", []string{}},
		{"with field", "{{ with .Values.a }}\n{{ .b }}\n{{ $.Values.name }}{{ else }}{{ .Values.on }}{{ end }}", []string{"2 values.a.b candidate", "3 values.name candidate", "3 values.on candidate"}},
		{"with dot", "{{ with .Values.a }}\n{{ toYaml . }}{{ end }}", []string{"2 values.a candidate"}},
		{"with unused", "{{ with .Values.on }}x{{ end }}", []string{"1 values.on candidate"}},
		{"range", "{{ range $k, $v := .Values.l }}\n{{ .name }}{{ $v.x }}{{ $.Values.name }}{{ end }}", []string{"1 values.l candidate", "2 values.name candidate"}},
		{"variable", "{{ $x := .Values.a }}{{ if true }}\n{{ $x.b }}{{ end }}", []string{"2 values.a.b candidate"}},
		{"reassigned", "{{ $x := .Values.a }}{{ $x = .Values.m }}\n{{ $x }}", []string{"2 values.m candidate"}},
		{"reassigned in if", "{{ $v := .Values.a }}{{ if .Values.on }}{{ $v = .Values.m }}{{ end }}\n{{ $v.b }}", []string{"1 values.on candidate", "2 variable unknown needs-render"}},
		{"reassigned in else", "{{ $v := .Values.a }}{{ if .Values.on }}{{ else }}{{ $v = .Values.m }}{{ end }}\n{{ $v }}", []string{"1 values.on candidate", "2 variable unknown needs-render"}},
		{"else starts before if", "{{ $v := .Values.a }}{{ if .Values.on }}{{ $v = .Values.m }}{{ else }}\n{{ $v.b }}{{ end }}", []string{"1 values.on candidate", "2 values.a.b candidate"}},
		{"both branches agree", "{{ $v := .Values.name }}{{ if .Values.on }}{{ $v = .Values.a }}{{ else }}{{ $v = .Values.a }}{{ end }}\n{{ $v.b }}", []string{"1 values.on candidate", "2 values.a.b candidate"}},
		{"reassigned in range", "{{ $v := .Values.a }}{{ range .Values.l }}\n{{ $v.b }}{{ $v = .Values.m }}{{ end }}", []string{"1 values.l candidate", "2 values.a.b candidate", "2 variable unknown needs-render"}},
		{"reassigned in with", "{{ $v := .Values.a }}{{ with .Values.on }}{{ $v = $.Values.m }}{{ end }}\n{{ $v }}", []string{"1 values.on candidate", "2 variable unknown needs-render"}},
		{"root variable", "{{ $r := . }}{{ with .Values.a }}{{ $r.Values.name }}{{ .c }}{{ end }}", []string{"1 values.a.c candidate", "1 values.name candidate"}},
		{"values variable", "{{ $v := .Values }}{{ $v.name }}", []string{"1 values.name candidate"}},
		{"include not found", "{{ include \"x\" . }}\n{{ template \"y\" .Values.name }}", []string{"1 include unknown target-not-in-tree", "2 template unknown needs-render", "2 values.name candidate"}},
		{"tpl", "{{ tpl .Values.name . }}", []string{"1 tpl unknown needs-render", "1 values.name candidate"}},
		{"index", "{{ index .Values \"a\" \"b\" }}\n{{ (index .Values.a \"c\") }}\n{{ index .Values.l 0 }}", []string{"1 values.a.b candidate", "2 values.a.c candidate", "3 values.l candidate"}},
		{"has key", "{{ if hasKey .Values.a \"b\" }}{{ end }}", []string{"1 values.a.b candidate"}},
		{"computed index", "{{ index .Values.a .Values.name }}", []string{"1 index unknown needs-render", "1 values.name candidate"}},
		{"whole values", "{{ toYaml .Values }}", []string{"1 values unknown needs-render"}},
		{"define", "{{ define \"d\" }}\n{{ .Values.name }}{{ .other }}{{ end }}", []string{"2 values.name candidate"}},
		{"parse error", "{{ if }}", []string{"1  unknown unreadable"}},
		{"no value text", "{{ \"SECRET\" }}{{/* SECRET */}}", []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			links := Links(helmFiles(values, map[string]string{"t.yaml": tc.src}))
			if got := helmRows(links); !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			for _, l := range links {
				if l.Family != "helm-values" || l.Edge != "reads" || l.From.Path != "c/templates/t.yaml" {
					t.Errorf("link %+v", l)
				}
				if l.Status == "candidate" && (l.To == nil || l.To.Path != "c/values.yaml" || l.To.Key != l.From.Key) {
					t.Errorf("target %+v", l.To)
				}
			}
		})
	}
}

func TestHelmValuesLinksChartScope(t *testing.T) {
	src := []byte("{{ .Values.a }}")
	sub := FileResult{Path: "c/charts/s/templates/t.yaml", Src: src}
	for _, tc := range []struct {
		name  string
		files []FileResult
		want  []string
	}{
		{"subchart without values", []FileResult{sub, {Path: "c/charts/s/Chart.yaml"}, {Path: "c/values.yaml"}}, []string{"1 values.a unknown target-not-in-tree"}},
		{"unreadable values", []FileResult{sub, {Path: "c/charts/s/Chart.yaml"}, {Path: "c/charts/s/values.yaml", Result: lang.Result{Incomplete: true}}}, []string{"1 values.a unknown unreadable"}},
		{"unread template", []FileResult{{Path: "c/templates/t.yaml", Err: "byte-limit"}, {Path: "c/Chart.yaml"}}, []string{"0  unknown unreadable"}},
		{"no chart", []FileResult{sub}, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := helmRows(Links(tc.files)); !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHelmValuesLinksInclude(t *testing.T) {
	values := []string{"a", "a.b", "name"}
	helpers := `{{ define "name" }}{{ .Values.name }}{{ end }}
{{ define "sub" }}{{ .b }}{{ end }}
{{ define "outer" }}{{ include "name" . }}{{ end }}
{{ define "loop" }}{{ include "loop" . }}{{ end }}
{{ define "gone" }}{{ .Values.gone }}{{ end }}
{{ define "twice" }}{{ end }}`
	for i := 1; i <= 9; i++ {
		helpers += fmt.Sprintf(`{{ define "d%d" }}{{ include "d%d" . }}{{ end }}`, i, i+1)
	}
	helpers += `{{ define "d10" }}{{ .Values.name }}{{ end }}`
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"root", "\n{{ include \"name\" . | quote }}", []string{"2 values.name candidate"}},
		{"nested", "{{ include \"outer\" $ }}", []string{"1 values.name candidate"}},
		{"path dot", "{{ include \"sub\" .Values.a }}", []string{"1 values.a.b candidate"}},
		{"with", "{{ with .Values.a }}{{ include \"sub\" . }}{{ end }}", []string{"1 values.a.b candidate"}},
		{"not declared", "{{ include \"gone\" . }}", []string{"1 values.gone unknown key-not-declared"}},
		{"dependency", "{{ include \"dep\" . }}", []string{"1 values.name candidate"}},
		{"computed name", "{{ include (print \"na\" \"me\") . }}", []string{"1 include unknown needs-render"}},
		{"built argument", "{{ include \"name\" (dict \"x\" .Values.a) }}", []string{"1 include unknown needs-render", "1 values.a candidate"}},
		{"defined twice", "{{ include \"twice\" . }}", []string{"1 include unknown ambiguous"}},
		{"cycle", "{{ include \"loop\" . }}", []string{"1 include unknown needs-render"}},
		{"depth", "{{ include \"d1\" . }}", []string{"1 include unknown needs-render"}},
		{"within depth", "{{ include \"d3\" . }}", []string{"1 values.name candidate"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := helmFiles(values, map[string]string{"t.yaml": tc.src, "_h.tpl": helpers, "_o.tpl": `{{ define "twice" }}x{{ end }}`})
			files = append(files, FileResult{Path: "c/charts/s/templates/_d.tpl", Src: []byte(`{{ define "dep" }}{{ .Values.name }}{{ end }}`)})
			links := slices.DeleteFunc(Links(files), func(l Link) bool { return l.From.Path != "c/templates/t.yaml" })
			if got := helmRows(links); !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}
