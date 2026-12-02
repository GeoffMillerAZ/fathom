package main

import "testing"

func TestKustomizeLinksJSONGolden(t *testing.T) {
	const root = "../../internal/extractor/dialects/kustomize/testdata/lx23-control"
	out, errw, code := runCmd(t, "links", "-root", root, "-family", "kustomize")
	if code != 0 || errw != "" {
		t.Fatalf("links exit %d: %s", code, errw)
	}
	checkGolden(t, "links-kustomize.json", []byte(out))
	schema, stderr, code := runCmd(t, "schema", "links")
	if code != 0 {
		t.Fatalf("schema exit %d: %s", code, stderr)
	}
	if err := schemaChecker(t, "links", []byte(schema))([]byte(out)); err != nil {
		t.Fatal(err)
	}
}
