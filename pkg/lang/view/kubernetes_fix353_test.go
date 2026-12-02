package view_test

import (
	"strings"
	"testing"
)

// k8sMixedNamespacePolicy is a Namespace prod with a Pod web, a Pod web in
// staging whose Namespace is not in the tree, and a policy whose peer selects
// pods app=web in namespaces matching namespaceLabels.
func k8sMixedNamespacePolicy(namespaceLabels string) string {
	return `---
apiVersion: v1
kind: Namespace
metadata: {name: prod, labels: {env: prod}}
---
apiVersion: v1
kind: Pod
metadata: {name: web, namespace: prod, labels: {app: web}}
---
apiVersion: v1
kind: Pod
metadata: {name: web, namespace: staging, labels: {app: web}}
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: allow-web, namespace: default}
spec:
  podSelector: {}
  ingress:
  - from:
    - podSelector: {matchLabels: {app: web}}
      namespaceSelector: {matchLabels: {` + namespaceLabels + `}}
`
}

// #353 item 1: a selected pod in a namespace with no Namespace object in the
// tree does not drop a link already found. A selector on the automatic name
// label alone is settled by the namespace name.
func TestKubernetesPeerSelectorKeepsLinkBesideNamespaceNotInTree(t *testing.T) {
	for _, labels := range []string{"kubernetes.io/metadata.name: prod", "env: prod"} {
		links := k8sReadLinks(t, map[string]string{"policy-pods.yaml": k8sMixedNamespacePolicy(labels)})
		row := k8sEdgeRow(t, links, "network-policy-ingress-pod-selector")
		if row.Status != "linked" || row.Reason != "" || row.To == nil ||
			!strings.HasSuffix(row.To.Key, "Pod/prod/web") {
			t.Fatalf("%s: link beside a pod whose Namespace is not in the tree: %+v to=%+v", labels, row, row.To)
		}
	}
}
