package view

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func checkovRead(t *testing.T, files map[string]string) []FileResult {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var out []FileResult
	for path, src := range files {
		result, err := reader.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, FileResult{Path: path, Result: result})
	}
	return out
}

func checkovRows(links []Link) []string {
	var rows []string
	for _, l := range links {
		if l.Family != "checkov-resource" {
			continue
		}
		to := ""
		if l.To != nil {
			to = l.To.Key
		}
		_, id, _ := strings.Cut(l.From.Key, ".")
		rows = append(rows, strings.TrimSpace(id+" "+l.Status+" "+l.Reason+" "+to))
	}
	slices.Sort(rows)
	return rows
}

func checkovPy(id, base, types string) string {
	return "class C(" + base + "):\n    def __init__(self):\n        id = \"" + id + "\"\n        supported_resources = " + types +
		"\n        super().__init__(name=\"n\", id=id, supported_resources=supported_resources)\n"
}

func checkovYAML(id, types string) string {
	return "metadata:\n  id: " + id + "\ndefinition:\n  cond_type: attribute\n  resource_types: " + types +
		"\n  attribute: tags\n  operator: exists\n"
}

func checkovGroup(id, operator string) string {
	return "metadata:\n  id: " + id + "\ndefinition:\n  " + operator +
		":\n    - cond_type: attribute\n      resource_types: [aws_s3_bucket]\n      attribute: tags\n      operator: exists\n"
}

// Checkov calls a check on a count = 0 block too: a Python check returns
// UNKNOWN there and a graph check reports it, so the block is linked.
const checkovTF = `resource "aws_s3_bucket" "a" {
  count = 0
}
resource "aws_s3_bucket_policy" "p" {}
data "aws_s3_bucket" "d" {}
provider "aws" {}
`

func TestCheckovResourceLinks(t *testing.T) {
	got := checkovRows(Links(checkovRead(t, map[string]string{
		"main.tf":                      checkovTF,
		"checks/resource/exact.py":     checkovPy("EXACT", "BaseResourceCheck", `["aws_s3_bucket"]`),
		"checks/resource/prefix.py":    checkovPy("PREFIX", "BaseResourceCheck", `["aws_s3_*"]`),
		"checks/resource/star.py":      checkovPy("STAR", "BaseResourceValueCheck", `["*"]`),
		"checks/data/data.py":          checkovPy("DATA", "BaseDataCheck", `["aws_s3_bucket"]`),
		"checks/resource/none.py":      checkovPy("NONE", "BaseResourceCheck", `["aws_vpc"]`),
		"checks/resource/computed.py":  checkovPy("COMPUTED", "BaseResourceCheck", `TYPES + ["x"]`),
		"checks/resource/provider.py":  checkovPy("PROVIDER", "BaseProviderCheck", `["aws"]`),
		"checks/module/module.py":      checkovPy("MODULE", "Inherited", `["module"]`),
		"checks/graph_checks/y.yaml":   checkovYAML("YAML", "[aws_s3_bucket]"),
		"checks/graph_checks/all.yaml": checkovYAML("ALL", "all"),
		"checks/graph_checks/pre.yaml": checkovYAML("YPREFIX", `["aws_s3_*"]`),
		"checks/graph_checks/d.yaml":   checkovYAML("YDATA", "[data.aws_s3_bucket]"),
		"checks/graph_checks/res.yaml": checkovYAML("RESOURCE", "[provider.aws]"),
		"checks/graph_checks/one.yaml": checkovYAML("BOTH", "[aws_s3_bucket]"),
		"checks/graph_checks/two.yaml": checkovYAML("BOTH", "[aws_s3_bucket]"),
		"checks/graph_checks/or.yaml":  checkovGroup("YOR", "or"),
		"checks/graph_checks/not.yaml": checkovGroup("NEGATED", "not"),
		"checks/graph_checks/con.yaml": "metadata:\n  id: CONNECT\ndefinition:\n  cond_type: connection\n  resource_types: [aws_s3_bucket]\n  connected_resource_types: [aws_s3_bucket_policy]\n  operator: exists\n",
		"checks/graph_checks/al.yaml":  "metadata:\n  id: ALLOW\ndefinition:\n  cond_type: resource\n  resource_types: [aws_s3_bucket]\n  operator: exists\n",
		"checks/graph_checks/fil.yaml": "metadata:\n  id: FILTER\ndefinition:\n  and:\n    - cond_type: filter\n      attribute: resource_type\n      operator: within\n      value: [aws_s3_bucket]\n    - cond_type: attribute\n      resource_types: [aws_s3_bucket]\n      attribute: tags\n      operator: exists\n",
		"checks/resource/constant.py":  "ID = \"X\"\n",
		"checks/resource/__init__.py":  "",
	})))
	want := []string{
		"ALL unknown catalog-types",
		"ALLOW unknown allowlist",
		"BOTH unknown duplicate-id",
		"BOTH unknown duplicate-id",
		"COMPUTED unknown computed-types",
		"CONNECT unknown connection-condition",
		"DATA linked  main.data.aws_s3_bucket.d",
		"EXACT linked  main.aws_s3_bucket.a",
		"FILTER candidate  main.aws_s3_bucket.a",
		"MODULE unknown not-read",
		"NEGATED unknown not-condition",
		"NONE unmatched",
		"PREFIX linked  main.aws_s3_bucket.a",
		"PREFIX linked  main.aws_s3_bucket_policy.p",
		"PROVIDER unknown not-read",
		"RESOURCE unknown not-read",
		"STAR linked  main.aws_s3_bucket.a",
		"STAR linked  main.aws_s3_bucket_policy.p",
		"YAML linked  main.aws_s3_bucket.a",
		"YDATA linked  main.data.aws_s3_bucket.d",
		"YOR unknown or-condition",
		"YPREFIX unmatched",
		"unknown no-check-read",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got:\n%s", strings.Join(got, "\n"))
	}
}

func TestCheckovResourceLinksWithAnUnreadFile(t *testing.T) {
	files := checkovRead(t, map[string]string{
		"main.tf":                  checkovTF,
		"checks/resource/exact.py": checkovPy("EXACT", "BaseResourceCheck", `["aws_s3_bucket"]`),
		"checks/resource/none.py":  checkovPy("NONE", "BaseResourceCheck", `["aws_vpc"]`),
	})
	files = append(files, FileResult{Path: "big.tf", Err: "size-limit"}, FileResult{Path: "checks/resource/lost.py", Err: "size-limit"})
	got := checkovRows(Links(files))
	want := []string{
		"EXACT linked  main.aws_s3_bucket.a",
		"EXACT unknown unreadable",
		"NONE unknown unreadable",
		"unknown unreadable",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got:\n%s", strings.Join(got, "\n"))
	}
}
