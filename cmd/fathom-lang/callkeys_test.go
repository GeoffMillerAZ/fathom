package main

import "testing"

func TestCallKeysVerb(t *testing.T) {
	root := writeTree(t, map[string]string{
		"m.go":      "package m\n\nimport \"os\"\n\nfunc f(k string) { os.Getenv(\"PORT\"); os.Getenv(k); os.Environ() }\n",
		"README.md": "guide\n",
		"m.ts":      "const { A, ...rest } = process.env;\nprocess.env.B;\n",
	})
	out, stderr, code := runCmd(t, "callkeys", "-table", "env", "-root", root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validator(t, "callkeys")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	if again, _, _ := runCmd(t, "callkeys", "-table", "env", "-root", root); again != out {
		t.Fatal("output differs on rerun")
	}
	broken := writeTree(t, map[string]string{"bad.go": "package m\nfunc {"})
	out, _, code = runCmd(t, "callkeys", "-table", "env", "-root", broken)
	if code != 1 {
		t.Fatalf("unread file exit %d", code)
	}
	if err := validator(t, "callkeys")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"callkeys"}, {"callkeys", "-table", "x"}, {"callkeys", "-table", "env", "m.go"}} {
		if _, _, code := runCmd(t, args...); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
	}
}
