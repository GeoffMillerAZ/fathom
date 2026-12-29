package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func TestTreeDeltaGraph(t *testing.T) {
	oldRoot := deltaTree(t, map[string]string{
		"a.js":      "file:require('./b.js')\n",
		"b.js":      "file:",
		"c.js":      "file:require('./b.js')\n",
		"gone.js":   "file:require('./b.js')\n",
		"same.js":   "file:require('./b.js')\n",
		"unread.js": "file:require('./b.js')\n",
	})
	newRoot := deltaTree(t, map[string]string{
		"a.js":      "file:",
		"b.js":      "file:",
		"c.js":      "file:require(process.argv[2])\n",
		"new.js":    "file:require('./b.js')\n",
		"same.js":   "file:\n\nrequire('./b.js')\n",
		"unread.js": "link:b.js",
	})
	output := func(args ...string) string {
		var out, errw bytes.Buffer
		run(context.Background(), append([]string{"treedelta"}, args...), strings.NewReader(""), &out, &errw)
		return out.String()
	}
	section := func(out string) string {
		var report struct {
			Graph json.RawMessage `json:"graph"`
		}
		if err := json.Unmarshal([]byte(out), &report); err != nil {
			t.Fatal(err)
		}
		var compact bytes.Buffer
		if err := json.Compact(&compact, report.Graph); err != nil {
			t.Fatal(err)
		}
		return compact.String()
	}
	flagged, plain := output("-graph", oldRoot, newRoot), output(oldRoot, newRoot)
	checkDeltaSection(t, plain, flagged, "graph")
	if flagged != output("-graph", oldRoot, newRoot) {
		t.Error("the output is not the same on a second run")
	}
	arc := func(from, rest string) string {
		return `{"from":"f:` + from + `","to":"f:b.js","kind":"deps","detail":"import","line":1,` + rest + `}`
	}
	want := `{"nodes":[{"id":"f:gone.js","change":"removed","side":"old"},{"id":"f:new.js","change":"added","side":"new"}],"arcs":[` +
		arc("a.js", `"change":"removed","side":"old"`) + `,` +
		arc("c.js", `"change":"unknown","side":"old","reasons":["dynamic-import"]`) + `,` +
		arc("gone.js", `"change":"removed","side":"old"`) + `,` +
		arc("new.js", `"change":"added","side":"new"`) + `,` +
		arc("unread.js", `"change":"unknown","side":"old","reasons":["not-regular"]`) + `],"coverage":[` +
		`{"scope":"tree","family":"build-input","state":"unvouched","grounds":["dynamic-import","not-regular","unmeasured-reader"]},` +
		`{"scope":"tree","family":"embed","state":"unvouched","grounds":["dynamic-import","not-regular","unmeasured-reader"]},` +
		`{"scope":"tree","family":"import","state":"unvouched","grounds":["dynamic-import","not-regular"]}]}`
	if got := section(flagged); got != want {
		t.Errorf("\n got %s\nwant %s", got, want)
	}
	if got := section(output("-graph", oldRoot, oldRoot)); !strings.HasPrefix(got, `{"nodes":[],"arcs":[],"coverage":[`) {
		t.Errorf("a tree differs from itself: %s", got)
	}
	if got := section(output("-graph", oldRoot, newRoot+"-absent")); got != `{"unknown":"unreadable"}` {
		t.Errorf("a refused root: %s", got)
	}
}

// A flag adds only its own last section before the document identity.
// Removing that section must recover the exact bytes of the ordinary report.
func checkDeltaSection(t *testing.T, plain, flagged, key string) {
	t.Helper()
	checkOutputID(t, "treedelta", plain, true)
	checkOutputID(t, "treedelta", flagged, true)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(flagged), &fields); err != nil {
		t.Fatal(err)
	}
	section := ",\n  " + strconv.Quote(key) + ": " + string(fields[key])
	prefix, rest, found := strings.Cut(flagged, section)
	if !found || !strings.HasPrefix(rest, ",\n  \"schema\":") || prefix+rest != plain || strings.Contains(plain, strconv.Quote(key)) {
		t.Errorf("-%s changed bytes outside its section", key)
	}
}
