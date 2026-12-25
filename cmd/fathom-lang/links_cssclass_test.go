package main

import (
	"strings"
	"testing"
)

func TestLinksCSSClassIsOptIn(t *testing.T) {
	root := writeTree(t, map[string]string{
		"a.css":  ".used {}\n.idle {}\n",
		"a.html": "<link rel=stylesheet href=a.css><p class=used>\n",
	})
	for _, args := range [][]string{{"links", "-root", root}, {"links", "-broken", "-root", root}} {
		out, errw, code := runCmd(t, args...)
		if code != 0 || strings.Contains(out, "css-class") {
			t.Fatalf("%v exit %d: %s%s", args, code, out, errw)
		}
	}
	out, errw, code := runCmd(t, "links", "-root", root, "-family", "css-class")
	if code != 0 || !strings.Contains(out, `"linked"`) || !strings.Contains(out, `"unmatched"`) {
		t.Fatalf("family exit %d: %s%s", code, out, errw)
	}
	schema, _, _ := runCmd(t, "schema", "links")
	if err := schemaChecker(t, "links", []byte(schema))([]byte(out)); err != nil {
		t.Fatal(err)
	}
}
