package view_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// LP2-172: delta names the Kubernetes resources and Terraform blocks that were added, removed or changed. Each edit
// is seeded at lines written here, so no other entry may be listed, and a change outside every block is a residual.
func TestDeltaManifestBlocksAgreeWithSeededEdits(t *testing.T) {
	const web = "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n  namespace: prod\nspec:\n  replicas: 2\n" +
		"  template:\n    spec:\n      containers:\n        - name: c\n          image: a\n"
	const conf = "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: conf\ndata:\n  k: v\n"
	const two = web + "---\n" + conf
	const tf = "resource \"aws_s3_bucket\" \"b\" {\n  bucket = \"x\"\n}\n\ndata \"aws_region\" \"r\" {}\n\nmodule \"m\" {\n" +
		"  source = \"./m\"\n}\n\nvariable \"v\" {}\n\noutput \"o\" {\n  value = 1\n}\n\nlocals {\n  one = 1\n  two = {\n    a = 2 * 3\n  }\n}\n"
	edit := func(src, old, new string) string {
		if !strings.Contains(src, old) {
			t.Fatalf("no %q to edit", old)
		}
		return strings.Replace(src, old, new, 1)
	}
	for _, tc := range []struct {
		name, path, before, after string
		entries, residuals        []string
		outside                   bool
	}{
		{name: "changed replicas", path: "k.yaml", before: two, after: edit(two, "replicas: 2", "replicas: 3"),
			entries: []string{"changed K8sWorkload Deployment/prod/web 1-12>1-12"}},
		{name: "renamed ConfigMap", path: "k.yaml", before: two, after: edit(two, "name: conf", "name: other"),
			entries: []string{"added K8sWorkload ConfigMap/other ->14-19", "removed K8sWorkload ConfigMap/conf 14-19>-"}},
		{name: "added document", path: "k.yaml", before: web, after: two,
			entries: []string{"added K8sWorkload ConfigMap/conf ->14-19"}, outside: true},
		{name: "comment between documents", path: "k.yaml", before: two, after: edit(two, "---\n", "# why\n---\n"), outside: true},
		{name: "marker added above", path: "k.yaml", before: two, after: "---\n" + two, outside: true},
		{name: "line ends", path: "k.yaml", before: two, after: strings.ReplaceAll(two, "\n", "\r\n")},
		{name: "documents swapped", path: "k.yaml", before: two, after: conf + "---\n" + web, outside: true},
		{name: "repeated identity", path: "k.yaml", before: two + "---\n" + conf, after: two + "---\n" + edit(conf, "k: v", "k: w"),
			residuals: []string{"repeated-identity 2/2"}},
		{name: "templated manifest", path: "k.yaml", before: conf, after: edit(conf, "name: conf", "name: {{ .n }}"),
			residuals: []string{"partial-input 1/0"}},
		{name: "alias across documents", path: "k.yaml", before: two, after: edit(edit(two, "spec:\n  replicas", "spec: &s\n  replicas"), "data:\n  k: v", "data: *s"),
			residuals: []string{"partial-input 5/4"}},
		{name: "renamed resource", path: "main.tf", before: tf, after: edit(tf, `"b" {`, `"c" {`),
			entries: []string{"added TerraformResource aws_s3_bucket.c ->1-3", "removed TerraformResource aws_s3_bucket.b 1-3>-"}},
		{name: "edited locals attribute", path: "main.tf", before: tf, after: edit(tf, "a = 2 * 3", "a = 2 *4"),
			entries: []string{"changed TerraformLocal local.two 19-21>19-21"}},
		{name: "every block kind", path: "main.tf", before: tf,
			after: edit(edit(edit(edit(tf, "{}\n\nmodule", "{ }\n\nmodule"), "./m", "./n"), "\"v\" {}", "\"v\" { }"), "value = 1", "value = 2"),
			entries: []string{"changed TerraformData data.aws_region.r 5-5>5-5", "changed TerraformModule module.m 7-9>7-9",
				"changed TerraformOutput output.o 13-15>13-15", "changed TerraformVariable var.v 11-11>11-11"}},
		{name: "outside every block", path: "main.tf", before: tf, after: "# why\n" + tf, outside: true},
		{name: "repeated resource", path: "main.tf", before: tf + "variable \"v\" {}\n", after: tf + "variable \"v\" { }\n",
			residuals: []string{"repeated-identity 2/2"}},
		{name: "syntax error", path: "main.tf", before: "variable \"v\" {}\n", after: "variable \"v\" {\n",
			residuals: []string{"partial-input 1/1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entries, residuals := blockDelta(t, tc.path, tc.before, tc.after)
			if !slices.Equal(entries, tc.entries) || !slices.Equal(residuals, tc.residuals) {
				t.Fatalf("entries %q residuals %q, want %q %q", entries, residuals, tc.entries, tc.residuals)
			}
			if got := manifestOutside(t, tc.path, tc.before, tc.after); got != tc.outside {
				t.Fatalf("outside-blocks %t, want %t", got, tc.outside)
			}
		})
	}
}

func manifestOutside(t *testing.T, path, before, after string) bool {
	t.Helper()
	doc := manifestDelta(t, path, before, after)
	return slices.ContainsFunc(doc.Residuals, func(r view.DeltaDocResidual) bool { return r.Reason == "outside-blocks" })
}

func manifestDelta(t *testing.T, path, before, after string) view.DeltaDoc {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var results [2]lang.Result
	for i, src := range []string{before, after} {
		if results[i], err = reader.Extract(t.Context(), lang.File{Path: path, Src: []byte(src)}); err != nil {
			t.Fatal(err)
		}
	}
	return view.Delta(path, results[0], results[1], view.Sources{Before: []byte(before), After: []byte(after)})
}

func TestDeltaManifestPrintsNoValue(t *testing.T) {
	secret := "apiVersion: v1\nkind: Secret\nmetadata:\n  name: s # note-marker\ndata:\n  k: value-marker\n"
	module := "# note-marker\nmodule \"m\" {\n  source = \"./value-marker\"\n}\n"
	for path, src := range map[string]string{"k.yaml": secret, "main.tf": module} {
		doc := manifestDelta(t, path, src, strings.Replace(src, "value-marker", "value-marker2", 1))
		out, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if len(doc.Entries) != 1 || strings.Contains(string(out), "-marker") {
			t.Errorf("%s: %s", path, out)
		}
	}
}
