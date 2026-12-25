package extractor

import (
	"fmt"
	"slices"
	"testing"
)

func matchFacts(t *testing.T, dialect, doc string) []string {
	t.Helper()
	x, err := NewDocDialectExtractor(dialect)
	if err != nil {
		t.Fatal(err)
	}
	res, err := x.ExtractDoc("s", "p.yaml", []byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range res.Facts {
		got = append(got, fmt.Sprintf("%s %s=%s", f.Entity, f.Key, f.Value))
	}
	slices.Sort(got)
	return got
}

func TestKyvernoMatchFacts(t *testing.T) {
	got := matchFacts(t, "kyverno", `apiVersion: kyverno.io/v1
kind: ClusterPolicy
metadata: {name: p}
spec:
  rules:
  - name: plain
    match: {any: [{resources: {kinds: [Pod, apps/v1/Deployment], namespaces: [prod], operations: [CREATE]}}]}
  - name: computed
    match:
      all:
      - resources: {kinds: ["*", "{{ k }}"], selector: {matchLabels: {a: b}}}
      - resources: {names: ["x-?"]}
    exclude: {resources: {kinds: [Pod]}}
  - name: paired
    match: {any: [{resources: {kinds: [Pod], namespaces: [a]}}, {resources: {kinds: [Service]}}]}
---
apiVersion: policies.kyverno.io/v1
kind: ValidatingPolicy
metadata: {name: v}
spec:
  matchConstraints:
    resourceRules: [{apiGroups: [apps], apiVersions: [v1], resources: [deployments], operations: [CREATE]}]
  matchConditions: [{name: c, expression: "true"}]
`)
	want := []string{
		"ValidatingPolicy/v match.api_groups=apps",
		"ValidatingPolicy/v match.api_versions=v1",
		"ValidatingPolicy/v match.computed=condition",
		"ValidatingPolicy/v match.operations=CREATE",
		"ValidatingPolicy/v match.resources=deployments",
		"computed match.computed=conjunction",
		"computed match.computed=exclude",
		"computed match.computed=selector",
		"computed match.computed=unrestricted",
		"computed match.computed=variable",
		"computed match.computed=wildcard",
		"paired match.computed=alternatives",
		"paired match.computed=autogen",
		"paired match.kinds=Pod",
		"paired match.kinds=Service",
		"paired match.namespaces=a",
		"plain match.computed=autogen",
		"plain match.kinds=Pod",
		"plain match.kinds=apps/v1/Deployment",
		"plain match.namespaces=prod",
		"plain match.operations=CREATE",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestGatekeeperMatchFacts(t *testing.T) {
	got := matchFacts(t, "gatekeeper", `apiVersion: constraints.gatekeeper.sh/v1beta1
kind: K8sX
metadata: {name: c}
spec:
  match:
    kinds: [{apiGroups: [""], kinds: [Pod]}, {apiGroups: [apps, extensions], kinds: [Deployment]}]
    excludedNamespaces: [kube-system]
---
apiVersion: constraints.gatekeeper.sh/v1
kind: K8sY
metadata: {name: any}
spec:
  match:
    kinds: [{apiGroups: ["*"], kinds: ["*"]}]
    namespaces: ["team-*"]
    labelSelector: {matchLabels: {a: b}}
---
apiVersion: constraints.gatekeeper.sh/v1
kind: K8sZ
metadata: {name: bare}
`)
	want := []string{
		"K8sX/c match.computed=exclude",
		"K8sX/c match.kinds=/Pod",
		"K8sX/c match.kinds=apps/Deployment",
		"K8sX/c match.kinds=extensions/Deployment",
		"K8sY/any match.computed=selector",
		"K8sY/any match.computed=wildcard",
		"K8sZ/bare match.computed=unrestricted",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// Every way of writing no target says so: a missing match.kinds never reads
// as a complete answer.
func TestMatchFactsNeverSilent(t *testing.T) {
	const kyverno = "apiVersion: kyverno.io/v1\nkind: ClusterPolicy\nmetadata: {name: p}\nspec:\n  rules:\n  - name: r\n    "
	const cel = "apiVersion: policies.kyverno.io/v1\nkind: ValidatingPolicy\nmetadata: {name: v}\nspec: "
	const gate = "apiVersion: constraints.gatekeeper.sh/v1\nkind: K\nmetadata: {name: c}\nspec: {match: {kinds: "
	const r, v, c = "r match.computed=", "ValidatingPolicy/v match.computed=", "K/c match.computed="
	for _, tc := range []struct {
		dialect, doc string
		want         []string
	}{
		{"kyverno", kyverno + "validate: {}", []string{r + "unsupported"}},
		{"kyverno", kyverno + "match: {any: x}", []string{r + "unsupported"}},
		{"kyverno", kyverno + "match: {any: []}", []string{r + "unsupported"}},
		{"kyverno", kyverno + "match: {any: [{}]}", []string{r + "unrestricted"}},
		{"kyverno", kyverno + "match: {resources: {kinds: []}}", []string{r + "unrestricted"}},
		{"kyverno", kyverno + "match: {resources: {names: [a]}}", []string{r + "unrestricted", "r match.names=a"}},
		{"kyverno", cel + "{}", []string{v + "unsupported"}},
		{"kyverno", cel + "{matchConstraints: {resourceRules: []}}", []string{v + "unsupported"}},
		{"kyverno", cel + "{matchConstraints: {resourceRules: [{resources: []}]}}", []string{v + "unrestricted"}},
		{"kyverno", cel + "{matchConstraints: {resourceRules: [{resources: [pods]}]}}", []string{v + "autogen", "ValidatingPolicy/v match.resources=pods"}},
		{"gatekeeper", gate + "[]}}", []string{c + "unrestricted"}},
		{"gatekeeper", gate + "[{apiGroups: [], kinds: [Pod]}]}}", []string{c + "unsupported"}},
		{"gatekeeper", gate + "[{apiGroups: [apps], kinds: []}]}}", []string{c + "unsupported"}},
	} {
		if got := matchFacts(t, tc.dialect, tc.doc); !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.doc, got, tc.want)
		}
	}
}

// A namespaced policy applies in its own namespace only.
func TestKyvernoNamespacedMatchFacts(t *testing.T) {
	const rule = "apiVersion: kyverno.io/v1\nkind: Policy\nmetadata: {name: p, namespace: team-a}\nspec: {rules: [{name: r, match: {any: [{resources: {kinds: [ConfigMap]%s}}]}}]}"
	const cel = "apiVersion: policies.kyverno.io/v1\nkind: NamespacedValidatingPolicy\nmetadata: {name: v%s}\nspec: {matchConstraints: {resourceRules: [{resources: [configmaps]}]}}"
	const v = "NamespacedValidatingPolicy/"
	for _, tc := range []struct {
		doc  string
		want []string
	}{
		{fmt.Sprintf(rule, ""), []string{"r match.kinds=ConfigMap", "r match.namespaces=team-a"}},
		{fmt.Sprintf(rule, ", namespaces: [team-b]"), []string{"r match.computed=conjunction", "r match.kinds=ConfigMap", "r match.namespaces=team-a", "r match.namespaces=team-b"}},
		{"apiVersion: kyverno.io/v1\nkind: Policy\nmetadata: {name: p, namespace: team-a}\nspec: {rules: [{name: r, match: {any: []}}]}", []string{"r match.computed=unsupported", "r match.namespaces=team-a"}},
		{"apiVersion: kyverno.io/v1\nkind: Policy\nmetadata: {name: p, namespace: team-a}\nspec: {rules: [{name: r, match: {all: []}}]}", []string{"r match.computed=unsupported", "r match.namespaces=team-a"}},
		{fmt.Sprintf(cel, ", namespace: team-a"), []string{v + "team-a/v match.namespaces=team-a", v + "team-a/v match.resources=configmaps"}},
		{fmt.Sprintf(cel, ""), []string{v + "v match.computed=unsupported", v + "v match.resources=configmaps"}},
	} {
		if got := matchFacts(t, "kyverno", tc.doc); !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %q, want %q", tc.doc, got, tc.want)
		}
	}
}
