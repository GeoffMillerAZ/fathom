package main

import (
	"strings"
	"testing"
)

func TestCallFit(t *testing.T) {
	old := writeTree(t, map[string]string{"m.py": "def f(a):\n    pass\n"})
	root := writeTree(t, map[string]string{
		"m.py": "def f(a, b):\n    pass\n",
		"u.py": "from m import f\nf('SECRETVALUE')\nf(*x)\n",
	})
	out, stderr, code := runCmd(t, "callfit", old, root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validator(t, "callfit")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"missing-argument"`, `"fitted_old": true`, `"star-args"`, `"m.py#f"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	if strings.Contains(out, "SECRETVALUE") {
		t.Error("argument text is printed")
	}
	if again, _, _ := runCmd(t, "callfit", old, root); again != out {
		t.Fatal("output differs on rerun")
	}
	broken := writeTree(t, map[string]string{"bad.py": "def (:\n"})
	out, _, code = runCmd(t, "callfit", old, broken)
	if code != 1 {
		t.Fatalf("unread file exit %d", code)
	}
	if err := validator(t, "callfit")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	if _, _, code := runCmd(t, "callfit", old); code != 2 {
		t.Errorf("one argument: exit %d", code)
	}
}

func TestCallFitTerraformModules(t *testing.T) {
	const call = "module \"m\" {\n  source = \"./mod\"\n}\noutput \"r\" {\n  value = module.m.out\n}\n"
	old := writeTree(t, map[string]string{"main.tf": call, "mod/a.tf": "output \"out\" {\n  value = 1\n}\n"})
	root := writeTree(t, map[string]string{
		"main.tf":  call + "module \"far\" {\n  source = \"example/SECRETVALUE/y\"\n}\n",
		"mod/a.tf": "variable \"b\" {}\n",
	})
	out, stderr, code := runCmd(t, "callfit", old, root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validator(t, "callfit")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"missing-input"`, `"missing-output"`, `"remote-source"`, `"files_read": 4`, `"rows": []`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	if strings.Contains(out, "SECRETVALUE") {
		t.Error("source text is printed")
	}
	if again, _, _ := runCmd(t, "callfit", old, root); again != out {
		t.Fatal("output differs on rerun")
	}
	broken := writeTree(t, map[string]string{"main.tf": "locals {"})
	if out, _, code := runCmd(t, "callfit", old, broken); code != 1 || validator(t, "callfit")([]byte(out)) != nil {
		t.Errorf("unread file exit %d: %s", code, out)
	}
}
