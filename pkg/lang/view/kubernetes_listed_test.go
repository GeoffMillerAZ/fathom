package view_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const k8sListedPods = `apiVersion: apps/v1
kind: Deployment
metadata: {name: web, namespace: d}
spec: {template: {metadata: {labels: {app: web, tier: fe, port: "1"}}}}
`

func k8sSelectRows(t *testing.T, service string) []string {
	t.Helper()
	var out []string
	for _, row := range k8sReadLinks(t, map[string]string{"s.yaml": service, "w.yaml": k8sListedPods}) {
		if row.Edge != "selects" {
			continue
		}
		to := "-"
		if row.To != nil {
			to = row.To.Path + "#" + row.To.Key
		}
		out = append(out, strings.Join([]string{row.From.Key, row.Strategy, row.Status, row.Reason, to}, " "))
	}
	return out
}

// A Service inside a List selects as the same Service on its own does.
func TestKubernetesListedServiceSelects(t *testing.T) {
	const head = "apiVersion: v1\nkind: Service\nmetadata: {name: s, namespace: d}\nspec: "
	for name, service := range map[string]string{
		"one pod":       head + "{selector: {app: web, tier: fe}}",
		"no pod":        head + "{selector: {app: other}}",
		"number":        head + "{selector: {port: 1}}",
		"no selector":   head + "{ports: []}",
		"empty":         head + "{selector: {}}",
		"external name": head + "{type: ExternalName, selector: {app: web}}",
		"expression":    head + `{selector: {app: "${APP}"}}`,
		"credential":    head + "{selector: {app-token: web}}",
		"no namespace":  "apiVersion: v1\nkind: Service\nmetadata: {name: s}\nspec: {selector: {app: web}}",
		"custom kind":   "apiVersion: serving.knative.dev/v1\nkind: Service\nmetadata: {name: s, namespace: d}\nspec: {selector: {app: web}}",
	} {
		t.Run(name, func(t *testing.T) {
			want := k8sSelectRows(t, service+"\n")
			item := "- " + strings.ReplaceAll(service, "\n", "\n  ") + "\n"
			for _, kind := range []string{"List", "ServiceList"} {
				if got := k8sSelectRows(t, "apiVersion: v1\nkind: "+kind+"\nitems:\n"+item); !slices.Equal(got, want) {
					t.Errorf("listed %q\nalone  %q", got, want)
				}
			}
			if name == "one pod" && !slices.Equal(want, []string{"s.Service/d/s label-selector linked  w.yaml#w.Deployment/d/web"}) {
				t.Errorf("alone %q", want)
			}
		})
	}
}

// A Service past the pairs the read allows is unknown, never absent.
func TestKubernetesListedServiceBudget(t *testing.T) {
	var data, list strings.Builder
	for i := range 900 {
		data.WriteString("\n  k" + strconv.Itoa(i) + ": 1")
	}
	list.WriteString("apiVersion: v1\nkind: List\nitems:\n")
	for i := range 120 {
		list.WriteString("- apiVersion: v1\n  kind: ConfigMap\n  metadata: {name: c" + strconv.Itoa(i) + "}" + data.String() + "\n")
	}
	list.WriteString("- {apiVersion: v1, kind: Service, metadata: {name: s, namespace: d}, spec: {selector: {app: web}}}\n")
	got := k8sSelectRows(t, list.String())
	if !slices.Equal(got, []string{"s.Service/d/s label-selector unknown unreadable -"}) {
		t.Fatalf("got %q", got)
	}
}

// The row names the line of the selector in the file, past earlier documents.
func TestKubernetesListedServiceLine(t *testing.T) {
	list := "# first\n---\nbad: [\n---\napiVersion: v1\nkind: List\nitems:\n" +
		"- apiVersion: v1\n  kind: Service\n  metadata: {name: s, namespace: d}\n  spec:\n    selector:\n      app: web\n"
	var lines []int
	for _, row := range k8sReadLinks(t, map[string]string{"s.yaml": list, "w.yaml": k8sListedPods}) {
		if row.Edge == "selects" {
			lines = append(lines, row.Line)
		}
	}
	if !slices.Equal(lines, []int{13}) {
		t.Fatalf("lines %v", lines)
	}
}

// A selector that is not a map of scalars is unknown, never absent.
func TestKubernetesListedServiceUnreadable(t *testing.T) {
	for _, selector := range []string{"[app]", "{app: {in: web}}", "web", "{app: web, app: other}"} {
		got := k8sSelectRows(t, "apiVersion: v1\nkind: List\nitems:\n- {apiVersion: v1, kind: Service, metadata: {name: s, namespace: d}, spec: {selector: "+selector+"}}\n")
		if !slices.Equal(got, []string{"s.Service/d/s label-selector unknown unreadable -"}) {
			t.Errorf("%s: %q", selector, got)
		}
	}
	if !view.NeedsSource("deploy/list.yaml") || !view.NeedsSource("list.json") {
		t.Error("the caller keeps no bytes for a manifest")
	}
}
