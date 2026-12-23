package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// review -graph adds the graph diff and changes nothing else in the document.
func TestReviewGraph(t *testing.T) {
	oldRoot := deltaTree(t, map[string]string{"a.js": "file:", "b.js": "file:"})
	newRoot := deltaTree(t, map[string]string{"a.js": "file:require('./b.js')\n", "b.js": "file:"})
	output := func(args ...string) (string, int) {
		var out, errw bytes.Buffer
		code := run(context.Background(), append([]string{"review"}, args...), strings.NewReader(""), &out, &errw)
		return out.String(), code
	}
	keys := func(out string) map[string]json.RawMessage {
		var doc map[string]json.RawMessage
		if err := json.Unmarshal([]byte(out), &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	plain, plainCode := output(oldRoot, newRoot)
	flagged, code := output("-graph", oldRoot, newRoot)
	if again, _ := output("-graph", oldRoot, newRoot); again != flagged {
		t.Error("the output is not the same on a second run")
	}
	with, without := keys(flagged), keys(plain)
	if code != plainCode || without["graph"] != nil {
		t.Errorf("exit %d and %d, plain graph %s", code, plainCode, without["graph"])
	}
	var section bytes.Buffer
	if err := json.Compact(&section, with["graph"]); err != nil {
		t.Fatal(err)
	}
	arc := `{"from":"f:a.js","to":"f:b.js","kind":"deps","detail":"import","line":1,"change":"added","side":"new"}`
	if !strings.Contains(section.String(), arc) {
		t.Errorf("graph = %s", section.String())
	}
	delete(with, "graph")
	delete(with, "provenance")
	delete(without, "provenance")
	a, _ := json.Marshal(with)
	b, _ := json.Marshal(without)
	if !bytes.Equal(a, b) {
		t.Errorf("the flag changed the review:\n%s\n%s", a, b)
	}
	schema, err := os.ReadFile("schemas/review.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := keys(string(schema))["properties"]; !ok || !bytes.Contains(schema, []byte(`"graph": { "$ref": "#/$defs/Graph" }`)) {
		t.Error("the schema does not declare graph")
	}

	refused, code := output("-graph", oldRoot, filepath.Join(newRoot, "absent"))
	section.Reset()
	if err := json.Compact(&section, keys(refused)["graph"]); err != nil {
		t.Fatal(err)
	}
	if code != 1 || section.String() != `{"unknown":"unreadable"}` {
		t.Errorf("a refused root: exit %d, %s", code, section.String())
	}
	for _, args := range [][]string{{"-graph", "-sarif", oldRoot, newRoot}, {"-graph", "-base", oldRoot, "-diff", "x"}} {
		if out, code := output(args...); code != 2 || out != "" {
			t.Errorf("%v: exit %d, %q", args, code, out)
		}
	}
}
