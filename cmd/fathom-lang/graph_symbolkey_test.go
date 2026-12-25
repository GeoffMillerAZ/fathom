package main

import (
	"strings"
	"testing"
)

func TestUnknownSymbolKeyExits2AndResolveNamesCandidates(t *testing.T) {
	dir := writeTree(t, map[string]string{"helpers.py": "def url_for():\n    pass\n"})
	for _, args := range [][]string{
		{"closure", "-root", dir, "-kinds", "order", "helpers.py#url_for"},
		{"stoppers", "-root", dir, "-kinds", "order", "helpers.py#url_for"},
		{"paths", "-root", dir, "-kinds", "order", "helpers.py#url_for", "helpers.py"},
	} {
		out, errw, code := runGraph(t, args...)
		if code != 2 || out != "" || !strings.Contains(errw, `no symbol "url_for" in helpers.py: keys with that last part are helpers.url_for`) {
			t.Errorf("%s: exit %d out %q: %s", args[0], code, out, errw)
		}
	}
	out, errw, code := runGraph(t, "resolve", "-root", dir, "-in-process", "helpers.py#url_for")
	if code != 1 || !strings.Contains(out, `"reason":"no-such-key"`) && !strings.Contains(out, `"reason": "no-such-key"`) ||
		!strings.Contains(out, "helpers.py#helpers.url_for") {
		t.Errorf("resolve: exit %d: %s%s", code, out, errw)
	}
}
