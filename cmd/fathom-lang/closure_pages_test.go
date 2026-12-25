package main

import (
	"encoding/json"
	"slices"
	"testing"
)

// LP2-118: the reverse closure of a script or a sheet names the pages that load it.
func TestClosurePages(t *testing.T) {
	root := writeTree(t, map[string]string{
		"a.html":   "<script src=\"a.js\"></script>\n<link rel=\"stylesheet\" href=\"a.css\">\n",
		"b.html":   "<script type=\"module\">import \"./a.js\";</script>\n",
		"c.html":   "<link rel=\"stylesheet\" href=\"a.css\">\n",
		"a.js":     "export {}\n",
		"a.css":    "@import \"leaf.css\";\n",
		"leaf.css": "p {}\n",
	})
	for leaf, want := range map[string][]string{
		"a.js":     {"f:a.html", "f:a.js", "f:b.html"},
		"leaf.css": {"f:a.css", "f:a.html", "f:c.html", "f:leaf.css"},
	} {
		stdout, stderr, _ := runGraph(t, "closure", "-root", root, "-reverse", leaf)
		var report struct {
			Complete bool `json:"complete"`
			Nodes    []struct {
				ID string `json:"id"`
			} `json:"nodes"`
		}
		if err := json.Unmarshal([]byte(stdout), &report); err != nil {
			t.Fatalf("closure -reverse %s: %v %s", leaf, err, stderr)
		}
		var got []string
		for _, n := range report.Nodes {
			got = append(got, n.ID)
		}
		slices.Sort(got)
		// Neither dialect is measured, so no walk through a page is complete.
		if !slices.Equal(got, want) || report.Complete {
			t.Errorf("closure -reverse %s: complete=%t nodes %v, want %v", leaf, report.Complete, got, want)
		}
	}
}
