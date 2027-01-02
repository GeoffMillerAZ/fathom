package lang_test

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
)

func TestKubernetesEmbeddedReferenceLines(t *testing.T) {
	const dashboard = `apiVersion: v1
kind: ConfigMap
metadata: {name: charts}
data:
  latency.json: |
    {
      "schemaVersion": 36, "uid": "latency",
      "templating": {"list": [{"name": "zone"}]},
      "panels": [
        {"id": 3, "type": "stat",
         "title": "Latency in $zone"}
      ]
    }
`
	const alerts = `apiVersion: v1
kind: ConfigMap
metadata: {name: REGION}
data:
  alertmanager.yaml: |
    route:
      receiver: pager
    receivers:
      - name: pager
`
	src := dashboard + "---\n" + strings.ReplaceAll(alerts, "REGION", "east") +
		"---\n" + strings.ReplaceAll(alerts, "REGION", "west")
	type site struct {
		from, to, edge string
		line           int
	}
	want := []site{
		{"stack.east/alertmanager.yaml/route", "east/alertmanager.yaml/pager", "receiver", 21},
		{"stack.latency.json/panel/3", "latency.json/zone", "uses_variable", 11},
		{"stack.west/alertmanager.yaml/route", "west/alertmanager.yaml/pager", "receiver", 31},
	}
	r := newReader(t)
	for _, input := range []string{src, strings.ReplaceAll(src, "\n", "\r\n")} {
		res := extract(t, r, "stack.yaml", input)
		if res.Dialect != "kubernetes" || res.Incomplete || res.Skipped != "" {
			t.Fatalf("read as %q, incomplete %t, skipped %q: %v", res.Dialect, res.Incomplete, res.Skipped, res.Notes)
		}
		var got []site
		for _, ref := range res.References {
			got = append(got, site{ref.From, ref.To, ref.Edge, ref.Line})
			if ref.ToKey != "stack."+ref.To {
				t.Errorf("target key %q, want qualified %q", ref.ToKey, ref.To)
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("embedded sites = %v, want %v", got, want)
		}
	}
}

func TestKubernetesEmbeddedReferenceOnEncodedValue(t *testing.T) {
	const config = "route:\n  receiver: pager\nreceivers:\n  - name: pager\n"
	src := "apiVersion: v1\nkind: Secret\nmetadata: {name: alerts}\ndata:\n  alertmanager.yaml: " +
		base64.StdEncoding.EncodeToString([]byte(config)) + "\n"
	res := extract(t, newReader(t), "notice.yaml", src)
	if res.Incomplete || len(res.References) != 1 || res.References[0].Edge != "receiver" ||
		res.References[0].Line != 5 || res.References[0].Raw != "" {
		t.Errorf("encoded local reference should point at the scalar without its payload: %+v", res.References)
	}
}

// Distinct namespaces can reuse the same object and data names. Pair a
// reference with its own declaration even when both qualified keys match.
func TestKubernetesEmbeddedReferenceRepeatedNames(t *testing.T) {
	const config = `apiVersion: v1
kind: ConfigMap
metadata: {name: alerts, namespace: PLACE}
data:
  alertmanager.yaml: |
    route:
      receiver: pager
    receivers:
      - name: pager
`
	src := strings.ReplaceAll(config, "PLACE", "east") + "---\n" + strings.ReplaceAll(config, "PLACE", "west")
	res := extract(t, newReader(t), "multi.yaml", src)
	var lines []int
	for _, ref := range res.References {
		lines = append(lines, ref.Line)
	}
	if res.Incomplete || !reflect.DeepEqual(lines, []int{7, 17}) {
		t.Errorf("repeated names produced reference lines %v, want [7 17]", lines)
	}
}

// A folded scalar can collapse several physical lines into one decoded
// line. Reporting the beginning of that line as the use would miscite it.
func TestKubernetesEmbeddedReferenceFolded(t *testing.T) {
	const src = `apiVersion: v1
kind: ConfigMap
metadata: {name: metrics}
data:
  metrics.json: >-
    {"schemaVersion": 36,
    "templating": {"list":[{"name":"zone"}]},
    "panels": [{"id": 1, "type": "stat",
    "title": "$zone"}]}
`
	res := extract(t, newReader(t), "folded.yaml", src)
	if len(res.References) != 1 || res.References[0].Edge != "uses_variable" || res.References[0].Line != 0 {
		t.Errorf("folded value without a source map needs an unlocated typed reference: %+v", res.References)
	}
}
