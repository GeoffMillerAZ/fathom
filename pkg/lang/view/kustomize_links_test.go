package view

import (
	"cmp"
	"reflect"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestKustomizeResourceLinks(t *testing.T) {
	overlay := lx23Kustomization("overlays/prod/kustomization.yaml",
		lang.Fact{Key: "kustomize.bases.0.path", Value: "../../base", Line: 4},
		lang.Fact{Key: "kustomize.components.0.path", Value: "../../component", Line: 6},
		lang.Fact{Key: "kustomize.resources.0.path", Value: "multi.yaml", Line: 8},
		lang.Fact{Key: "kustomize.resources.1.path", Value: "absent.yaml", Line: 9},
		lang.Fact{Key: "kustomize.resources.2.path", Value: "unreadable/thing.yaml", Line: 10},
		lang.Fact{Key: "kustomize.resources.3.path", Value: "../../../outside", Line: 11},
		lang.Fact{Key: "kustomize.resources.5.path", Value: "../../ambiguous", Line: 13},
		lang.Fact{Key: "kustomize.patches.0.path", Value: "replicas.yaml", Line: 14},
	)
	overlay.Result.Unresolved = []lang.Unresolved{{Edge: "kustomize.resources.4", Line: 12, Reason: "remote"}}
	files := []FileResult{overlay,
		lx23Kustomization("base/kustomization.yaml"),
		lx23Kustomization("component/kustomization.yaml", lang.Fact{Key: "kustomize.component", Value: "true"}),
		lx23Kustomization("ambiguous/kustomization.yaml"),
		lx23Kustomization("ambiguous/kustomization.yml"),
		{Path: "overlays/prod/multi.yaml", Result: lang.Result{Dialect: "kubernetes", Symbols: []lang.Symbol{
			{Kind: "K8sWorkload", Name: "ConfigMap/declarations", Key: "config"},
			{Kind: "K8sWorkload", Name: "Secret/opaque", Key: "opaque"},
		}}},
		{Path: "overlays/prod/replicas.yaml", Result: lang.Result{Dialect: "generic-yaml"}},
		{Path: "overlays/prod/unreadable", Err: "inventory unavailable"},
	}
	links := Links(files)
	slices.Reverse(files)
	if !reflect.DeepEqual(links, Links(files)) {
		t.Fatal("joining in a different input order changed output")
	}
	type row struct {
		edge, path, key, reason string
		line                    int
	}
	want := []row{
		{"base", "base/kustomization.yaml", "configuration", "", 4},
		{"component", "component/kustomization.yaml", "configuration", "", 6},
		{"resource", "overlays/prod/multi.yaml", "", "", 8},
		{"resource", "", "", "target-not-in-tree", 9},
		{"resource", "", "", "unreadable", 10},
		{"resource", "", "", "outside-tree", 11},
		{"resource", "", "", "remote", 12},
		{"resource", "", "", "ambiguous", 13},
		{"patch", "overlays/prod/replicas.yaml", "", "", 14},
	}
	got := []row{}
	for _, l := range links {
		if l.Family != "kustomize" || l.From.Path != overlay.Path || l.From.Key != "configuration" || l.Strategy != "repo-path" {
			t.Fatalf("unexpected link metadata: %+v", l)
		}
		r := row{edge: l.Edge, reason: l.Reason, line: l.Line}
		if l.To != nil {
			r.path, r.key = l.To.Path, l.To.Key
			if l.Status != "linked" || l.Reason != "" {
				t.Fatalf("invalid linked row: %+v", l)
			}
		} else if want := map[int]string{9: "missing"}[l.Line]; l.Status != cmp.Or(want, "unknown") || l.Reason == "" {
			t.Fatalf("invalid unknown row: %+v", l)
		}
		got = append(got, r)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("links = %+v, want %+v", got, want)
	}
}

func lx23Kustomization(path string, facts ...lang.Fact) FileResult {
	return FileResult{Path: path, Result: lang.Result{
		Dialect: "kustomize",
		Symbols: []lang.Symbol{{Kind: "Kustomization", Key: "configuration"}},
		Facts:   facts,
	}}
}

func TestKustomizeLeavesObjectSelectorsUnknown(t *testing.T) {
	overlay := lx23Kustomization("overlay/kustomization.yaml",
		lang.Fact{Key: "kustomize.resources.0.path", Value: "../base", Line: 4},
		lang.Fact{Key: "kustomize.transform.namePrefix", Value: "ready-", Line: 5},
		lang.Fact{Key: "kustomize.transform.nameSuffix", Value: "-v2", Line: 6},
		lang.Fact{Key: "kustomize.patches.0.target.kind", Value: "Deployment", Line: 9},
		lang.Fact{Key: "kustomize.patches.0.target.name", Value: "demo", Line: 10},
		lang.Fact{Key: "kustomize.patches.0.identity-preserving", Value: "true", Line: 11},
		lang.Fact{Key: "kustomize.replacements.0.source.kind", Value: "Deployment", Line: 16},
		lang.Fact{Key: "kustomize.replacements.0.source.name", Value: "ready-demo-v2", Line: 17},
		lang.Fact{Key: "kustomize.replacements.0.targets.0.select.kind", Value: "Service", Line: 19},
		lang.Fact{Key: "kustomize.replacements.0.targets.0.select.name", Value: "ready-demo-v2", Line: 20},
	)
	base := lx23Kustomization("base/kustomization.yaml", lang.Fact{Key: "kustomize.resources.0.path", Value: "objects.yaml", Line: 4})
	manifests := FileResult{Path: "base/objects.yaml", Result: lang.Result{
		Dialect: "kubernetes",
		Symbols: []lang.Symbol{
			{Kind: "K8sWorkload", Name: "Deployment/demo", Key: "deployment"},
			{Kind: "K8sWorkload", Name: "Service/demo", Key: "service"},
		},
	}}
	type binding struct {
		edge, key, reason string
		line              int
	}
	pick := func(links []Link) []binding {
		t.Helper()
		out := []binding{}
		for _, l := range links {
			if l.Strategy != "resource-selector" {
				continue
			}
			r := binding{edge: l.Edge, reason: l.Reason, line: l.Line}
			if l.To != nil {
				if l.To.Path != manifests.Path || l.Status != "linked" {
					t.Fatalf("selector endpoint outside proof scope: %+v", l)
				}
				r.key = l.To.Key
			}
			out = append(out, r)
		}
		return out
	}
	want := []binding{
		{"patch-target", "", "needs-render", 9},
		{"replacement-source", "", "needs-render", 16},
		{"replacement-target", "", "needs-render", 19},
	}
	files := []FileResult{overlay, base, manifests}
	actual := pick(Links(files))
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("selector links = %+v, want %+v", actual, want)
	}

	overlay.Result.Facts = append(overlay.Result.Facts,
		lang.Fact{Key: "kustomize.patches.0.target.group", Value: "apps", Line: 8})
	files[0] = overlay
	want[0] = binding{"patch-target", "", "needs-render", 8}
	actual = pick(Links(files))
	if !reflect.DeepEqual(actual, want) {
		t.Fatalf("qualified selector links = %+v, want %+v", actual, want)
	}
}

func TestKustomizeDoesNotGuessAnUnresolvedSelector(t *testing.T) {
	overlay := lx23Kustomization("kustomization.yaml",
		lang.Fact{Key: "kustomize.resources.0.path", Value: "app.yaml", Line: 3},
		lang.Fact{Key: "kustomize.patches.0.target.kind", Value: "Deployment", Line: 5},
	)
	overlay.Result.Unresolved = []lang.Unresolved{{
		Edge: "kustomize.patches.0.target.name", Reason: "needs-render", Line: 6,
	}}
	manifest := FileResult{Path: "app.yaml", Result: lang.Result{
		Dialect: "kubernetes",
		Symbols: []lang.Symbol{{Kind: "K8sWorkload", Name: "Deployment/demo", Key: "demo"}},
	}}
	links := Links([]FileResult{overlay, manifest})
	if len(links) != 2 || links[1].Edge != "patch-target" || links[1].Status != "unknown" ||
		links[1].Reason != "needs-render" || links[1].To != nil {
		t.Fatalf("unresolved selector became a guessed edge: %+v", links)
	}
}

// A5: each child's namespace transform makes same-named objects distinct, so
// the root selector must not call them ambiguous.
func TestKustomizeChildNamespaceTransformIsNotAmbiguous(t *testing.T) {
	root := lx23Kustomization("kustomization.yaml",
		lang.Fact{Key: "kustomize.resources.0.path", Value: "team-a", Line: 2},
		lang.Fact{Key: "kustomize.resources.1.path", Value: "team-b", Line: 3},
		lang.Fact{Key: "kustomize.patches.0.target.kind", Value: "Deployment", Line: 6},
		lang.Fact{Key: "kustomize.patches.0.target.name", Value: "web", Line: 7},
		lang.Fact{Key: "kustomize.patches.0.identity-preserving", Value: "true", Line: 8},
	)
	files := []FileResult{root}
	for _, team := range []string{"a", "b"} {
		files = append(files,
			lx23Kustomization("team-"+team+"/kustomization.yaml",
				lang.Fact{Key: "kustomize.transform.namespace", Value: team, Line: 1},
				lang.Fact{Key: "kustomize.resources.0.path", Value: "deploy.yaml", Line: 3},
			),
			FileResult{Path: "team-" + team + "/deploy.yaml", Result: lang.Result{
				Dialect: "kubernetes",
				Symbols: []lang.Symbol{{Kind: "K8sWorkload", Name: "Deployment/web", Key: "web"}},
			}},
		)
	}
	for _, l := range Links(files) {
		if l.Strategy != "resource-selector" {
			continue
		}
		if l.Status != "unknown" || l.Reason != "needs-render" || l.To != nil {
			t.Fatalf("namespaced children selector = %+v, want unknown needs-render", l)
		}
		return
	}
	t.Fatal("no selector link")
}
