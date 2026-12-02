package main

import "testing"

func TestKubernetesLinksJSONGolden(t *testing.T) {
	const root = "testdata/links-kubernetes"
	out, stderr, code := runCmd(t, "links", "-root", root, "-family", "kubernetes")
	if code != 0 || stderr != "" {
		t.Fatalf("links exit %d: %s", code, stderr)
	}
	checkGolden(t, "links-kubernetes.json", []byte(out))
	schema, stderr, code := runCmd(t, "schema", "links")
	if code != 0 {
		t.Fatalf("schema exit %d: %s", code, stderr)
	}
	if err := schemaChecker(t, "links", []byte(schema))([]byte(out)); err != nil {
		t.Fatal(err)
	}
}
