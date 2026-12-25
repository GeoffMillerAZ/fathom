package main

import "testing"

func TestCheckovLinksJSONGolden(t *testing.T) {
	check := func(id, types string) string {
		return "metadata:\n  id: " + id + "\ndefinition:\n  cond_type: attribute\n  resource_types: " + types +
			"\n  attribute: tags\n  operator: exists\n"
	}
	root := writeTree(t, map[string]string{
		"main.tf":                       "resource \"aws_s3_bucket\" \"a\" {}\n",
		"checks/graph_checks/one.yaml":  check("ONE", "[aws_s3_bucket]"),
		"checks/graph_checks/none.yaml": check("NONE", "[aws_vpc]"),
		"checks/graph_checks/all.yaml":  check("ALL", "all"),
		"checks/graph_checks/prov.yaml": check("PROVIDER", "[provider.aws]"),
	})
	out, errw, code := runCmd(t, "links", "-root", root, "-family", "checkov-resource")
	if code != 0 || errw != "" {
		t.Fatalf("links exit %d: %s", code, errw)
	}
	checkGolden(t, "links-checkov.json", []byte(out))
	schema, stderr, code := runCmd(t, "schema", "links")
	if code != 0 {
		t.Fatalf("schema exit %d: %s", code, stderr)
	}
	if err := schemaChecker(t, "links", []byte(schema))([]byte(out)); err != nil {
		t.Fatal(err)
	}
}
