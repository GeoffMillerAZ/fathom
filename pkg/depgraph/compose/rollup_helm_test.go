package compose

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"
)

func TestRollupHelmChartLocations(t *testing.T) {
	// Repeated names and a loader refusal cannot merge or erase locations.
	root := writeRollupTree(t, map[string]string{
		"outer/Chart.yaml":  "apiVersion: v2\nname: repeat\nversion: 1.0.0\n",
		"outer/.helmignore": "ignored.txt\n", "outer/ignored.txt": "body",
		"outer/templates/a.yaml": "kind: Pod", "outer/values.yaml": "x: 1",
		"outer/charts/sub/Chart.yaml":       "apiVersion: v99\nname: repeat\nversion: 1.0.0\n",
		"outer/charts/sub/templates/a.yaml": "",
		"other/Chart.yaml":                  "{", "other/README.md": "refused",
		"naked/values.yaml": "x: 1", "naked/templates/b.txt": "", "naked/chart.yml": "",
	})
	if err := os.Symlink("values.yaml", filepath.Join(root, "outer/link")); err != nil {
		t.Fatal(err)
	}
	report := runRollupTest(t, root, "-max-files", "1", "-dependents", "helm-chart:outer")
	expected := map[string][]string{
		"outer":            {"outer/.helmignore", "outer/Chart.yaml", "outer/ignored.txt", "outer/templates/a.yaml", "outer/values.yaml"},
		"outer/charts/sub": {"outer/charts/sub/Chart.yaml", "outer/charts/sub/templates/a.yaml"},
		"other":            {"other/Chart.yaml", "other/README.md"},
	}
	if len(report.Units) != len(expected) || len(report.Edges) != 0 {
		t.Fatalf("got %v, edges %v", rollupIDs(report), report.Edges)
	}
	for _, u := range report.Units {
		want, ok := expected[u.Dir]
		if !ok || u.Kind != "helm-chart" || u.Key != u.Dir || u.ID != "helm-chart:"+u.Dir || !slices.Equal(u.Members, want) || u.Complete || !rollupHasCause(u, "chart-loads-not-read") {
			t.Errorf("%+v", u)
		}
	}
	d := report.Dependents
	if d.Complete || len(d.Units) != 0 || d.IncompleteUnits != 3 || !slices.Equal(d.Incomplete, []RollupCause{{Code: "chart-loads-not-read"}}) {
		t.Errorf("dependents %+v", d)
	}
	if !slices.Equal(report.Skipped, []RollupSkip{{Path: "outer/link", Reason: "symlink"}}) {
		t.Errorf("skipped %+v", report.Skipped)
	}
}

func TestRollupHelmRootPreservesOtherGraphs(t *testing.T) {
	files := map[string]string{
		"go.mod": "module example.org/app\n", "main.go": "package app\n",
		"package.json": `{"workspaces":["packages/*"]}`, "packages/a/package.json": `{"name":"a"}`,
		"packages/a/app.ts": "export const a=1", "values.yaml": "enabled: true\n",
	}
	before := runRollupTest(t, writeRollupTree(t, files), "-trust-unmeasured", "go")
	files["Chart.yaml"] = "apiVersion: v2\nname: x\nversion: 1.0.0\n"
	after := runRollupTest(t, writeRollupTree(t, files), "-trust-unmeasured", "go")
	got := rollupUnitByID(t, after, "helm-chart:.")
	if got.Dir != "." || !slices.Equal(got.Members, []string{"Chart.yaml", "go.mod", "main.go", "package.json", "packages/a/app.ts", "packages/a/package.json", "values.yaml"}) {
		t.Errorf("root %+v", got)
	}
	for _, u := range before.Units {
		a, b := RollupDependents(before, u.ID), RollupDependents(after, u.ID)
		if a.Complete != b.Complete || a.IncompleteUnits != b.IncompleteUnits || !slices.Equal(a.Units, b.Units) {
			t.Errorf("%s dependents changed from %+v to %+v", u.ID, a, b)
		}
	}
	if !slices.Equal(after.Edges, before.Edges) {
		t.Errorf("edges changed %v vs %v", before.Edges, after.Edges)
	}
}

func TestRollupHelmSkippedBoundary(t *testing.T) {
	inv := rollupInventory{
		Files:   []string{"Chart.yaml", "a.yaml", "nested/template.yaml", "other/Chart.yaml", "other/values.yaml"},
		Skipped: []RollupSkip{{Path: "nested/Chart.yaml", Reason: "symlink"}},
	}
	doc := planRollup(inv).roll(nil)
	if !slices.Equal(rollupUnitByID(t, doc, "helm-chart:.").Members, []string{"Chart.yaml", "a.yaml"}) || len(doc.Units) != 2 {
		t.Fatalf("crossed a skipped chart boundary: %v", doc.Units)
	}
	inv.Skipped = append(inv.Skipped, RollupSkip{Path: ".", Reason: "entry-limit", Subtree: true})
	doc = planRollup(inv).roll(nil)
	for _, dir := range []string{".", "other"} {
		u := rollupUnitByID(t, doc, "helm-chart:"+dir)
		if !slices.Equal(u.Members, []string{path.Join(dir, "Chart.yaml")}) || !rollupHasCause(u, "entry-limit") {
			t.Fatalf("truncated walk %+v", u)
		}
	}
}
