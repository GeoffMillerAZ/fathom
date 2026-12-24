package main

import (
	"strings"
	"testing"
)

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

func TestCallKeysCallerTable(t *testing.T) {
	root := writeTree(t, map[string]string{
		"m.go": "package m\n\nimport \"os\"\n\nfunc f() { os.Getenv(\"PORT\") }\n",
		"m.ts": "import { join } from 'path';\njoin(d, 'src');\n",
	})
	out, stderr, code := runCmd(t, "callkeys", "-tables", "testdata/callkeys-table.json", "-root", root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validator(t, "callkeys")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"measured": false`, `"table_digest": "sha256:`, `"key": "PORT"`, `"key": "src"`} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s in %s", want, out)
		}
	}
	bad := writeTree(t, map[string]string{"t.json": `[{"zzsecret":1}]`})
	for _, args := range [][]string{
		{"callkeys", "-tables", bad + "/t.json"}, {"callkeys", "-tables", bad + "/none.json"}, {"callkeys", "-tables", bad},
		{"callkeys", "-table", "env", "-tables", bad + "/t.json"},
	} {
		out, stderr, code := runCmd(t, args...)
		if code != 2 || out != "" || strings.Contains(stderr, "zzsecret") || strings.Contains(stderr, bad) {
			t.Errorf("exit %d: %s", code, stderr)
		}
	}
}
