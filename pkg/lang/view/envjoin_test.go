package view_test

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func envJoin(t *testing.T, fsys fs.FS) view.EnvJoinResult {
	t.Helper()
	tree := view.ReadEnvTree(t.Context(), fsys, view.TreeOptions{})
	reads, err := view.ReadCallKeys(t.Context(), fsys, "env", view.TreeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return view.JoinEnvKeys(tree, reads, envPrograms(t, fsys, tree))
}

// envAnswers maps each key to its outcome and reasons.
func envAnswers(got view.EnvJoinResult) map[string]string {
	out := map[string]string{}
	for _, key := range got.Keys {
		out[key.Key] = strings.TrimSpace(key.Outcome + " " + strings.Join(key.Reasons, ","))
	}
	return out
}

func envFixture(t *testing.T) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	root := os.DirFS("testdata/envjoin/tree")
	err := fs.WalkDir(root, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(root, name)
		out[name] = &fstest.MapFile{Data: data}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// native.json is the join input a separate reader of each format wrote down.
func TestEnvKeyJoinAgreesWithNativeRecords(t *testing.T) {
	type record struct {
		Path string
		Line int
		Key  string
	}
	var native struct{ Writers, Readers []record }
	data, err := os.ReadFile("testdata/envjoin/native.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &native); err != nil {
		t.Fatal(err)
	}
	sides := map[string][2]bool{}
	var want []string
	for side, records := range [][]record{native.Writers, native.Readers} {
		for _, r := range records {
			has := sides[r.Key]
			has[side] = true
			sides[r.Key] = has
			want = append(want, fmt.Sprintf("%d %s:%d %s", side, r.Path, r.Line, r.Key))
		}
	}
	got := envJoin(t, envFixture(t))
	var sites []string
	for _, key := range got.Keys {
		outcome := view.EnvKeyUnknown
		if !sides[key.Key][0] {
			outcome = view.EnvKeyReadUnmatched
		}
		if key.Outcome != outcome {
			t.Errorf("%s: %s %v, want %s", key.Key, key.Outcome, key.Reasons, outcome)
		}
		if len(key.Candidates) != len(key.Writers)*len(key.Readers) {
			t.Errorf("%s: %d candidates", key.Key, len(key.Candidates))
		}
		for _, w := range key.Writers {
			sites = append(sites, fmt.Sprintf("0 %s:%d %s", w.Path, w.Line, key.Key))
		}
		for _, r := range key.Readers {
			sites = append(sites, fmt.Sprintf("1 %s:%d %s", r.Path, r.Range.Line, key.Key))
		}
	}
	slices.Sort(want)
	slices.Sort(sites)
	if !slices.Equal(sites, want) {
		t.Errorf("sites:\n%s\nwant:\n%s", strings.Join(sites, "\n"), strings.Join(want, "\n"))
	}
	first, _ := json.Marshal(got)
	second, _ := json.Marshal(envJoin(t, envFixture(t)))
	if string(first) != string(second) {
		t.Error("output differs on rerun")
	}
}

func TestJoinEnvKeysUnknowns(t *testing.T) {
	cases := []struct {
		name, path, data, key, want string
	}{
		{"shell script", "app/run.sh", "echo\n", "UNREAD_FLAG", "unknown source-no-reader"},
		{"script by first line", "app/run", "#!/bin/sh\necho\n", "UNREAD_FLAG", "unknown source-no-reader"},
		{"broken source", "app/bad.go", "package m\nfunc {", "UNREAD_FLAG", "unknown source-unread"},
		{"computed read", "app/x.py", "import os\nos.getenv(k)\n", "UNREAD_FLAG", "unknown computed-read"},
		{"whole read", "app/x.go", "package m\nimport \"os\"\nvar e = os.Environ()\n", "UNREAD_FLAG", "unknown whole-read"},
		{"go settings", "app/x.go", "package m\nimport _ \"github.com/spf13/viper\"\n", "UNREAD_FLAG", "unknown settings-library"},
		{"python settings", "app/x.py", "from decouple import config\n", "UNREAD_FLAG", "unknown settings-library"},
		{"script settings", "app/x.js", "const e = require(\"envalid\");\n", "UNREAD_FLAG", "unknown settings-library"},
		{"image not built", "other.yaml", "services:\n  db:\n    image: example/db\n    environment:\n      - DB_NAME=x\n", "DB_NAME", "unknown image-not-built"},
		{"templated manifest", "templates/p.yaml", "apiVersion: v1\nkind: Pod\nmetadata:\n  name: {{ .n }}\n", "DATABASE_URL", "unknown manifest-unread"},
		{"env file", "other.yaml", "services:\n  db:\n    env_file: .env\n", "DATABASE_URL", "unknown set-unread"},
		{"missing set", "other.yaml", "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n  containers:\n    - name: c\n      envFrom:\n        - secretRef:\n            name: absent\n", "DATABASE_URL", "unknown set-unread"},
		{"withheld name", "other.yaml", "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n  containers:\n    - name: c\n      env:\n        - name: \"{{ x }}\"\n", "DATABASE_URL", "unknown set-unread"},
		{"prefixed set", "deploy/more.yaml", "apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\nspec:\n  containers:\n    - name: c\n      image: example/web:1\n      envFrom:\n        - prefix: A_\n          configMapRef:\n            name: web-config\n", "DATABASE_URL", "unknown set-unread"},
		{"suffixed Dockerfile", "Dockerfile.base", "FROM alpine\nCOPY . .\nENV DATABASE_URL=x\n", "DATABASE_URL", joined},
		{"unclaimed yaml", "notes.yaml", "a: 1\n", "DATABASE_URL", "read-unmatched"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fsys := envFixture(t)
			fsys[c.path] = &fstest.MapFile{Data: []byte(c.data)}
			if got := envAnswers(envJoin(t, fsys))[c.key]; got != c.want {
				t.Errorf("%s: %q, want %q", c.key, got, c.want)
			}
		})
	}
}

func TestJoinEnvKeysDeletionAndRename(t *testing.T) {
	// The withdrawn outcomes read alike, so the listed sites tell them apart.
	sites := func(fsys fs.FS) map[string]string {
		got := envJoin(t, fsys)
		out := envAnswers(got)
		for _, key := range got.Keys {
			out[key.Key] += fmt.Sprintf(" %d %d", len(key.Writers), len(key.Readers))
		}
		return out
	}
	base := sites(envFixture(t))
	for name := range envFixture(t) {
		fsys := envFixture(t)
		delete(fsys, name)
		if maps.Equal(base, sites(fsys)) {
			t.Errorf("deleting %s changes nothing", name)
		}
	}
	fsys := envFixture(t)
	fsys["app/main.go"] = &fstest.MapFile{Data: []byte(strings.Replace(string(fsys["app/main.go"].Data), `"REGION"`, `"REGION_X"`, 1))}
	got := envAnswers(envJoin(t, fsys))
	if got["REGION_X"] != view.EnvKeyReadUnmatched || got["REGION"] != joined {
		t.Errorf("renamed: %q, %q", got["REGION_X"], got["REGION"])
	}
}

// A file that a definite answer rests on from elsewhere must show when it goes.
func TestJoinEnvKeysVouchedInputs(t *testing.T) {
	tree := func() fstest.MapFS {
		return fstest.MapFS{
			"pod.yaml": {Data: []byte("apiVersion: v1\nkind: Pod\nmetadata:\n  name: p\n  namespace: n\nspec:\n  containers:\n" +
				"    - name: c\n      image: example/web:1\n      env:\n        - name: UNREAD_FLAG\n          value: x\n" +
				"      envFrom:\n        - configMapRef:\n            name: set\n")},
			"set.yaml":     {Data: []byte("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: set\n  namespace: n\ndata:\n  REGION: x\n")},
			"compose.yaml": {Data: []byte("services:\n  web:\n    image: example/web:1\n    build: .\n")},
			"Dockerfile":   {Data: []byte("FROM golang\nCOPY . .\n")},
			"main.go":      {Data: []byte("package main\nimport \"os\"\nvar a, b = os.Getenv(\"REGION\"), os.Getenv(\"ABSENT\")\n")},
		}
	}
	base := envAnswers(envJoin(t, tree()))
	if base["UNREAD_FLAG"] != joined || base["REGION"] != joined || base["ABSENT"] != "read-unmatched" {
		t.Fatalf("base: %v", base)
	}
	for _, c := range []struct{ file, key, want string }{
		{"compose.yaml", "UNREAD_FLAG", "unknown image-not-built"},
		{"set.yaml", "ABSENT", "unknown set-unread"},
	} {
		fsys := tree()
		delete(fsys, c.file)
		if got := envAnswers(envJoin(t, fsys))[c.key]; got != c.want {
			t.Errorf("without %s, %s: %q, want %q", c.file, c.key, got, c.want)
		}
	}
}
