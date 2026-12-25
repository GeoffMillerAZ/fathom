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

func TestCallKeysRoutes(t *testing.T) {
	root := writeTree(t, map[string]string{
		"m.go": "package m\n\nimport \"net/http\"\n\nfunc f(m *http.ServeMux, r router, p string) {\n" +
			"\tm.HandleFunc(\"GET /a/{id}\", nil)\n\tm.Handle(p, nil)\n\tr.Handle(\"/zzother\", nil)\n}\n",
		"m.ts": "app.get('/b');\n",
	})
	out, stderr, code := runCmd(t, "callkeys", "-table", "routes", "-root", root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validator(t, "callkeys")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	if again, _, _ := runCmd(t, "callkeys", "-table", "routes", "-root", root); again != out {
		t.Fatal("output differs on rerun")
	}
	for _, want := range []string{`"key": "GET /a/{id}"`, `"method": "GET"`, `"class": "computed"`, `"class": "unresolved"`, `"reason": "unmeasured-dialect"`} {
		if strings.Count(out, want) != 1 {
			t.Errorf("want one %s in %s", want, out)
		}
	}
	if strings.Contains(out, "zzother") {
		t.Errorf("a pattern of another router is printed: %s", out)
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

func TestCallKeysCrypto(t *testing.T) {
	root := writeTree(t, map[string]string{
		"m.go": "package m\n\nimport (\n\t\"crypto/md5\"\n\t\"crypto/rsa\"\n)\n\nfunc f() { md5.New(); rsa.GenerateKey(nil, 2048) }\n",
		"m.py": "import hashlib\nhashlib.new(\"zzsecretliteral\")\n",
	})
	out, stderr, code := runCmd(t, "callkeys", "-table", "crypto", "-root", root)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if err := validator(t, "callkeys")([]byte(out)); err != nil {
		t.Fatal(err)
	}
	if again, _, _ := runCmd(t, "callkeys", "-table", "crypto", "-root", root); again != out {
		t.Fatal("output differs on rerun")
	}
	for _, want := range []string{`"algorithm": "md5"`, `"key_size": 2048`, `"class": "withheld"`, `"crypto/md5",`} {
		if strings.Count(out, want) != 1 {
			t.Errorf("want one %s in %s", want, out)
		}
	}
	if strings.Contains(out, "zzsecretliteral") {
		t.Errorf("an unlisted literal is printed: %s", out)
	}
}
