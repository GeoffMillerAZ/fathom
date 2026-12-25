package main

import (
	"strings"
	"testing"
)

func TestLinksAnsible(t *testing.T) {
	root := writeTree(t, map[string]string{
		"site.yml":                 "- hosts: all\n  roles:\n    - web\n  tasks:\n    - include_tasks: more.yml\n    - import_tasks: gone.yml\n",
		"more.yml":                 "- include_vars: v.yml\n",
		"v.yml":                    "a: 1\n",
		"roles/web/tasks/main.yml": "- debug: {}\n",
	})
	out, errOut, code := runGraph(t, "links", "-root", root, "-family", "ansible")
	if code != 0 {
		t.Fatal(code, errOut)
	}
	for _, want := range []string{"more.yml", "v.yml", "roles/web/tasks/main.yml", "gone.yml"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
}
