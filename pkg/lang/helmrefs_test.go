package lang_test

import (
	"bytes"
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestHelmReferenceLines(t *testing.T) {
	r := newReader(t)
	const src = "{{/* {{ include \"comment\" . }} */}}\n" +
		"{{- define \"wrapper\" -}}\n" +
		"{{ if (include \"test\" .) }}{{ include \"two\" . }}{{ include \"two\" . }}\n" +
		"{{ else }}{{ template\n \"branch\" (include \"nested\" .) }}{{ end }}\n" +
		"{{- end }}\n" +
		"{{ include\n \"wrapper\" . | indent 2 }}\n" +
		"{{ include (printf \"%s-secret\" .Name) . }}\n" +
		"{{ block \"fallback\" . }}{{ include \"body\" . }}{{ end }}\n" +
		"{{ \"include \\\"string\\\" .\" }}"
	for _, text := range []string{src, strings.ReplaceAll(src, "\n", "\r\n")} {
		got := extract(t, r, "demo/templates/_helpers.tpl", text, "demo/Chart.yaml")
		if got.Dialect != "helm" || got.Incomplete {
			t.Fatalf("read %s incomplete=%t %v", got.Dialect, got.Incomplete, got.Notes)
		}
		type site struct {
			owner, edge, name string
			line              int
		}
		want := map[site]int{
			{"wrapper", "include", "test", 3}:    1,
			{"wrapper", "include", "two", 3}:     2,
			{"wrapper", "template", "branch", 5}: 1,
			{"wrapper", "include", "nested", 5}:  1,
			{"", "include", "wrapper", 8}:        1,
			{"fallback", "include", "body", 10}:  1,
		}
		seen := map[site]int{}
		for i, ref := range got.References {
			if ref.Strategy != "template-name" || ref.ToKey != "" || got.Joins.ReferenceTo[i] != -1 || ref.Raw != "" {
				t.Errorf("a written name cannot bind before a render: %+v", ref)
			}
			owner := ""
			if pos := got.Joins.ReferenceFrom[i]; pos >= 0 {
				sym := got.Symbols[pos]
				if sym.Kind != "HelmTemplate" || ref.From != sym.Key {
					t.Fatalf("wrong owner: %+v %+v", sym, ref)
				}
				owner = sym.Name
			} else if ref.From != "" {
				t.Errorf("unjoined owner %q", ref.From)
			}
			seen[site{owner, ref.Edge, ref.To, ref.Line}]++
		}
		if !reflect.DeepEqual(seen, want) {
			t.Errorf("sites = %v, want %v", seen, want)
		}
		if len(got.Unresolved) != 1 {
			t.Fatalf("dynamic names: %+v", got.Unresolved)
		}
		if u := got.Unresolved[0]; u.Line != 9 || u.Reason != "needs-render" || u.Edge != "include" || u.Raw != "" {
			t.Errorf("dynamic name leaked or moved: %+v", u)
		}
	}
}

func TestHelmReferenceLinesKeepManifest(t *testing.T) {
	r := newReader(t)
	const source = "apiVersion: v1\nkind: Service\nmetadata:\n  name: example\n  labels:\n    team: {{ include \"app.labels\" . }}\n    id: {{ .Values.id }}\n"
	got := extract(t, r, "demo/templates/sub/service.yaml", source, "demo/Chart.yaml")
	if got.Dialect != "helm" || len(got.References) != 1 || got.References[0].Line != 6 || got.References[0].To != "app.labels" || got.References[0].From != "" {
		t.Errorf("chart reference: %s %+v", got.Dialect, got.References)
	}
	kinds := map[string]bool{}
	for _, sym := range got.Symbols {
		kinds[sym.Kind] = true
	}
	if !kinds["K8sWorkload"] || !kinds["HelmValueRef"] {
		t.Fatalf("lost incumbent symbols: %+v", got.Symbols)
	}
	alone := extract(t, r, "demo/templates/sub/service.yaml", source)
	if alone.Dialect == "helm" || len(alone.References) != 0 {
		t.Errorf("without chart: %s %+v", alone.Dialect, alone.References)
	}
	bad := extract(t, r, "demo/templates/_bad.tpl", "{{ include \"false\" . }}{{ if }}", "demo/Chart.yaml")
	if !bad.Incomplete || len(bad.References) != 0 {
		t.Errorf("failed parse published a site or looked complete: %+v", bad)
	}
}

// One and four callers of the same Reader must see the same result, even
// with several named bodies, repeated lines and withheld userinfo.
func TestHelmReferenceJSON(t *testing.T) {
	const secret = "sentinel98dc"
	const src = "{{ define \"a\" }}{{ range .Values.items }}{{ template \"b\" . }}{{ end }}{{ end }}\n" +
		"{{ define \"b\" }}{{ with (include \"c\" .) }}{{ include . . }}{{ end }}{{ end }}\n" +
		"{{ include \"https://reader:" + secret + "@example.test/app\" . }}"
	r := newReader(t)
	file := lang.File{Path: "chart/templates/_helpers.tpl", Src: []byte(src), Siblings: []string{"chart/Chart.yaml"}}
	read := func() []byte {
		got, err := r.Extract(context.Background(), file)
		if err != nil || len(got.References) != 3 || len(got.Unresolved) != 1 {
			t.Errorf("read: %v, %d calls, %d dynamic", err, len(got.References), len(got.Unresolved))
			return nil
		}
		b, err := json.Marshal(got)
		if err != nil || bytes.Contains(b, []byte(secret)) || !bytes.Contains(b, []byte("example.test/app")) {
			t.Errorf("template URL redaction or encoding failed: %v", err)
		}
		return b
	}
	want := read()
	results := make(chan []byte, 4)
	for range cap(results) {
		go func() { results <- read() }()
	}
	for range cap(results) {
		if !bytes.Equal(want, <-results) {
			t.Error("concurrent template extraction changed JSON")
		}
	}
}
