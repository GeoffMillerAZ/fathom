package main

import (
	"strings"
	"testing"
)

// A JSON manifest is read as generic-json, so its environment slots are an
// unknown, never an empty answer.
func TestExtractAndFactsDiscloseAnUnreadJSONEnvironment(t *testing.T) {
	root := t.TempDir()
	write(t, root, "pod.json", `{"apiVersion":"v1","kind":"Pod","metadata":{"name":"p"},"spec":{"containers":[{"name":"c","env":[{"name":"A","value":"WITHHELD"}]}]}}`)
	write(t, root, "list.json", `{"apiVersion":"v1","kind":"List","items":[{"apiVersion":"apps/v1","kind":"Deployment","spec":{"template":{"spec":{"containers":"WITHHELD"}}}}]}`)
	write(t, root, "plain.json", `{"apiVersion":"v1","kind":"Pod","spec":{"containers":[{"name":"c"}]}}`)
	write(t, root, "other.json", `{"spec":{"containers":[{"env":[]}]}}`)
	for _, args := range [][]string{
		{"facts", "-root", root},
		{"extract", "-root", root, "list.json", "other.json", "plain.json", "pod.json"},
	} {
		out, stderr, code := runCmd(t, args...)
		if code == 2 {
			t.Fatalf("%s exit %d: %s", args[0], code, stderr)
		}
		if got := strings.Count(out, "manifest-format-unread"); got != 2 {
			t.Errorf("%s: %d unknowns, want 2: %s", args[0], got, out)
		}
		if strings.Contains(out, "WITHHELD") {
			t.Errorf("%s printed a value", args[0])
		}
	}
}
