package view_test

import (
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// native.json lists every field of the Kubernetes API types that names a
// ConfigMap, Secret, ServiceAccount, claim or Service in a Pod, Deployment,
// StatefulSet, CronJob, Ingress or ServiceAccount, and objects.yaml holds one
// object per field. calibration/oracles/kubernetes/localrefs writes both.
func TestKubernetesReferencesCoverTheAPITypes(t *testing.T) {
	read := func(name string) []byte {
		data, err := os.ReadFile("testdata/k8srefs/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	var native []struct{ From, Kind, Name, Field string }
	if err := json.Unmarshal(read("native.json"), &native); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, row := range k8sReadLinks(t, map[string]string{"objects.yaml": string(read("objects.yaml"))}) {
		if row.Status == "linked" && row.To != nil {
			found[strings.TrimPrefix(row.From.Key, "objects.")+" "+strings.TrimPrefix(row.To.Key, "objects.")] = true
		}
	}
	missed := 0
	for _, ref := range native {
		if !found[ref.From+" "+ref.Kind+"/n/"+ref.Name] {
			missed++
			t.Errorf("%s: no link from %s to %s", ref.Field, ref.From, ref.Kind)
		}
	}
	if len(native) < 100 || len(found) != len(native) {
		t.Errorf("native %d, linked %d, missed %d", len(native), len(found), missed)
	}
}

// A backend of a Gateway API route is a Service unless it names another kind.
func TestKubernetesRouteBackends(t *testing.T) {
	links := k8sReadLinks(t, map[string]string{"r.yaml": `apiVersion: v1
kind: Service
metadata: {name: web, namespace: n}
---
apiVersion: v1
kind: Service
metadata: {name: api, namespace: other}
---
apiVersion: gateway.networking.k8s.io/v1
kind: HTTPRoute
metadata: {name: hr, namespace: n}
spec:
  rules:
  - backendRefs:
    - {name: web, port: 80}
    - {name: api, namespace: other}
    - {name: bucket, kind: Bucket, group: example.test}
    - {name: "${BACKEND}"}
    filters:
    - {type: RequestMirror, requestMirror: {backendRef: {name: web}}}
`})
	var got []string
	for _, row := range links {
		to := row.Reason
		if row.To != nil {
			to = row.To.Key
		}
		got = append(got, row.Edge+" "+row.Status+" "+to)
	}
	want := []string{
		"route-backend linked r.Service/n/web",
		"route-backend linked r.Service/other/api",
		"route-backend unknown needs-render",
		"route-backend linked r.Service/n/web",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got:\n%s", strings.Join(got, "\n"))
	}
}

// A List item is read by none of the declaration paths, so every one of its
// references comes from the source read.
func TestKubernetesListItemReferences(t *testing.T) {
	links := k8sReadLinks(t, map[string]string{"l.yaml": `apiVersion: v1
kind: List
items:
- apiVersion: apps/v1
  kind: Deployment
  metadata: {name: web, namespace: n}
  spec:
    template:
      spec:
        serviceAccountName: sa
        containers:
        - name: c
          image: a
          envFrom: [{configMapRef: {name: cm}}, {secretRef: {name: sec}}]
        volumes:
        - {name: v, configMap: {name: files}}
- apiVersion: apps/v1
  kind: Deployment
  metadata: {name: web, namespace: n}
  spec:
    template:
      spec:
        volumes:
        - {name: v, secret: {secretName: tls}}
`})
	var got []string
	for _, row := range links {
		got = append(got, row.Edge+" "+strconv.Itoa(row.Line))
	}
	slices.Sort(got)
	want := []string{"config_map_ref 14", "config_map_ref 16", "secret_ref 14", "secret_ref 24", "service_account 10"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}
