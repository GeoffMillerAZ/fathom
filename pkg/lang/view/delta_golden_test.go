package view_test

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var updateDeltaGoldens = flag.Bool("update-delta-goldens", false, "rewrite the ring 1 delta goldens")

func TestDeltaRingOneGoldens(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	for _, tc := range []struct{ dialect, path, source, old, new string }{
		{"go", "a.go", "package p\nfunc F() int { return 11 }\n", "11", "22"},
		{"java", "A.java", "class A {\n  int f() { return 11; }\n}\n", "11", "22"},
		{"c", "a.c", "int f(void) { return 11; }\n", "11", "22"},
		{"cpp", "a.cpp", "int f() { return 11; }\n", "11", "22"},
		{"csharp", "A.cs", "class A {\n  int F() { return 11; }\n}\n", "11", "22"},
		{"python", "a.py", "def f():\n    return 11\n", "11", "22"},
		{"javascript", "a.js", "export function f() { return 11; }\n", "11", "22"},
		{"typescript", "a.ts", "export function f(): number { return 11; }\n", "11", "22"},
		{"rust", "a.rs", "fn f() -> i32 { 11 }\n", "11", "22"},
		{"dockerfile", "Dockerfile", "FROM alpine:3.20 AS app\nRUN echo hello\n", "3.20", "3.21"},
		{"docker-compose", "compose.yaml", "services:\n  app:\n    image: alpine:3.20\n", "3.20", "3.21"},
		{"kubernetes", "app.yaml", "apiVersion: v1\nkind: Pod\nmetadata: {name: app}\nspec:\n  containers: [{name: app, image: 'alpine:3.20'}]\n", "3.20", "3.21"},
		{"helm", "Chart.yaml", "apiVersion: v2\nname: app\nversion: 0.1.0\n", "0.1.0", "0.2.0"},
		{"kustomize", "kustomization.yaml", "apiVersion: kustomize.config.k8s.io/v1beta1\nkind: Kustomization\nresources: [a.yaml]\n", "a.yaml", "b.yaml"},
		{"terraform", "main.tf", "variable \"value\" {\n  default = 11\n}\n", "11", "22"},
		{"cloudformation", "app.yaml", "AWSTemplateFormatVersion: '2010-09-09'\nResources:\n  Bucket:\n    Type: AWS::S3::Bucket\n    DeletionPolicy: Retain\n", "Retain", "Delete"},
		{"github-actions", ".github/workflows/a.yml", "name: build\non: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps: [{run: echo hello}]\n", "hello", "world"},
	} {
		t.Run(tc.dialect, func(t *testing.T) {
			sources := view.Sources{Before: []byte(tc.source), After: []byte(strings.Replace(tc.source, tc.old, tc.new, 1))}
			read := func(src []byte) lang.Result {
				r, err := reader.Extract(t.Context(), lang.File{Path: tc.path, Src: src})
				if err != nil || r.Dialect != tc.dialect || r.Skipped != "" {
					t.Fatalf("read %s: %+v (%v)", tc.path, r, err)
				}
				return r
			}
			delta := view.Delta(tc.path, read(sources.Before), read(sources.After), sources)
			got, err := json.MarshalIndent(delta, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, '\n')
			path := filepath.Join("testdata", "delta", tc.dialect+".json")
			if *updateDeltaGoldens {
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, got, 0600); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("delta golden %s differs (%v)\n--- want\n%s--- got\n%s", path, err, want, got)
			}
		})
	}
}
