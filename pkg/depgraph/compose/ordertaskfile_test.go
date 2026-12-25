package compose

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

const orderTasks = "version: '3'\ntasks:\n  gen:\n    cmds: [a]\n  build:\n    deps: [gen]\n    cmds: [a]\n  test:\n    deps:\n      - task: build\n        vars: {V: 1}\n    cmds: [a]\n"

// The arcs are the dependencies task --summary reports for this hand-written
// file. Every seeded dangling name reads incomplete.
func TestTaskfileOrderAgreesWithGoTask(t *testing.T) {
	const seed = "Taskfile.yml#Taskfile.gen"
	got := orderAnswer(t, map[string]string{"Taskfile.yml": orderTasks}, seed, true)
	var arcs []string
	for _, a := range got.Arcs {
		if a.Kind == "order" {
			_, from, _ := strings.Cut(a.From, "#Taskfile.")
			_, to, _ := strings.Cut(a.To, "#Taskfile.")
			arcs = append(arcs, from+">"+to)
		}
	}
	if want := []string{"build>gen", "test>build"}; !got.Complete || !slices.Equal(arcs, want) {
		t.Errorf("complete %v arcs %v: %+v", got.Complete, arcs, got.Stoppers)
	}
	forward := orderAnswer(t, map[string]string{"Taskfile.yml": orderTasks}, "Taskfile.yml#Taskfile.test", false)
	arcs = nil
	for _, a := range forward.Arcs {
		if a.Kind == "order" {
			_, from, _ := strings.Cut(a.From, "#Taskfile.")
			_, to, _ := strings.Cut(a.To, "#Taskfile.")
			arcs = append(arcs, from+">"+to)
		}
	}
	if want := []string{"build>gen", "test>build"}; !forward.Complete || !slices.Equal(arcs, want) {
		t.Errorf("forward: complete %v arcs %v: %+v", forward.Complete, arcs, forward.Stoppers)
	}
	called := orderTasks + "  call:\n    cmds: [{task: gen}]\n  top:\n    deps: [call]\n"
	if orderAnswer(t, map[string]string{"Taskfile.yml": called}, "Taskfile.yml#Taskfile.top", false).Complete {
		t.Error("forward closure that reaches a task: call reads complete")
	}
	for i := range 30 {
		body := orderTasks + fmt.Sprintf("  j%d:\n    deps: [gone%d]\n", i, i)
		for _, reverse := range []bool{true, false} {
			from := seed
			if !reverse {
				from = fmt.Sprintf("Taskfile.yml#Taskfile.j%d", i)
			}
			if orderAnswer(t, map[string]string{"Taskfile.yml": body}, from, reverse).Complete {
				t.Errorf("dangling name %d reads complete (reverse %v)", i, reverse)
			}
		}
	}
}

func TestTaskfileOrderClosureComplete(t *testing.T) {
	const seed = "Taskfile.yml#Taskfile.gen"
	one := func(more string) map[string]string { return map[string]string{"Taskfile.yml": orderTasks + more} }
	two := func(path, body string) map[string]string {
		return map[string]string{"Taskfile.yml": orderTasks, path: body}
	}
	const other = "version: '3'\ntasks:\n  x:\n    cmds: [a]\n"
	include := func(target string) string { return "version: '3'\nincludes:\n  i: " + target + "\ntasks: {}\n" }
	for _, c := range []struct {
		name  string
		files map[string]string
		seed  string
		want  bool
	}{
		{"chain", one(""), seed, true},
		{"unrelated taskfile", two("sub/Taskfile.yml", other+"  y:\n    deps: [gone]\n    cmds: [{task: x}]\n"), seed, true},
		{"unrelated include", two("sub/Taskfile.yml", include("./deeper")), seed, true},
		{"remote include", two("sub/Taskfile.yml", include("https://example.com/Taskfile.yml")), seed, true},
		{"dangling dep", one("  d:\n    deps: [gone]\n"), seed, false},
		{"templated dep", one("  d:\n    deps: ['{{.X}}']\n"), seed, false},
		{"call", one("  d:\n    cmds: [{task: gen}]\n"), seed, false},
		{"shorthand call", one("  d:\n    - task: gen\n"), seed, false},
		{"deferred call", one("  d:\n    cmds: [{defer: {task: gen}}]\n"), seed, false},
		{"templated call", one("  d:\n    cmds: [{task: '{{.X}}'}]\n"), seed, false},
		{"singular cmd call", one("  d:\n    cmd: {task: gen}\n"), seed, false},
		{"cmd call in a dist file", map[string]string{"Taskfile.dist.yml": "version: '3'\ntasks:\n  gen: {}\n  d:\n    cmd: {task: gen}\n"}, "Taskfile.dist.yml#Taskfile.dist.gen", false},
		{"aliased call", one("  d: &d\n    cmds: [{task: gen}]\n  e: *d\n"), seed, false},
		{"merged task", one("  d: &d\n    deps: [gen]\n  e:\n    <<: *d\n"), seed, false},
		{"merged tasks", map[string]string{"Taskfile.yml": "version: '3'\nx-t: &t\n  d:\n    deps: [gen]\ntasks:\n  <<: *t\n  gen: {}\n"}, seed, false},
		{"loop over sources", one("  o: {}\n  d:\n    deps: [{for: sources, task: o}]\n"), seed, false},
		{"loop over a list", one("  o: {}\n  d:\n    deps: [{for: [a], task: o}]\n"), seed, true},
		{"mapping deps", one("  d:\n    deps: {a: b}\n"), seed, false},
		{"dep without a name", one("  d:\n    deps: [{vars: {V: 1}}]\n"), seed, false},
		{"seed includes", map[string]string{"Taskfile.yml": orderTasks + "includes:\n  i: ./sub\n", "sub/Taskfile.yml": other}, seed, false},
		{"namespaced dep in an included file", map[string]string{"Taskfile.yml": include("./sub"), "sub/Taskfile.yml": other + "  y:\n    deps: [':gen']\n"}, "sub/Taskfile.yml#Taskfile.x", false},
		{"included by folder", two("top/Taskfile.yml", include("..")), seed, false},
		{"included by path", two("top/Taskfile.yml", include("{taskfile: ../Taskfile.yml}")), seed, false},
		{"computed include", two("top/Taskfile.yml", include("'{{.D}}'")), seed, false},
		{"unread includer", two("top/Taskfile.yml", "version: '3'\nincludes: [\n"), seed, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := orderAnswer(t, c.files, c.seed, true)
			if got.Complete != c.want {
				t.Errorf("complete %v, want %v: %+v", got.Complete, c.want, got.Stoppers)
			}
		})
	}
}
