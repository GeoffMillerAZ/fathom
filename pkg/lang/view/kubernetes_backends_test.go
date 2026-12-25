package view_test

import "testing"

// Only the API group that defines a backend gives it its meaning.
func TestKubernetesBackendsNeedTheirAPIGroup(t *testing.T) {
	const service = "apiVersion: v1\nkind: Service\nmetadata: {name: web, namespace: d}\nspec: {ports: [{port: 80}]}\n"
	const ingress = "\nkind: Ingress\nmetadata: {name: i, namespace: d}\nspec: {defaultBackend: {service: {name: web, port: {number: 80}}}}\n"
	const route = "\nkind: HTTPRoute\nmetadata: {name: r, namespace: d}\nspec: {rules: [{backendRefs: [{name: web, port: 80}]}]}\n"
	for _, c := range []struct{ edge, version, body, status, reason string }{
		{"ingress-backend", "networking.k8s.io/v1", ingress, "linked", ""},
		{"ingress-backend", "example.com/v1", ingress, "unknown", "not-read"},
		{"route-backend", "gateway.networking.k8s.io/v1", route, "linked", ""},
		{"route-backend", "example.com/v1", route, "unknown", "not-read"},
	} {
		row := k8sEdgeRow(t, k8sReadLinks(t, map[string]string{"s.yaml": service, "b.yaml": "apiVersion: " + c.version + c.body}), c.edge)
		if row.Status != c.status || row.Reason != c.reason {
			t.Errorf("%s of %s: %s %s", c.edge, c.version, row.Status, row.Reason)
		}
	}
}
