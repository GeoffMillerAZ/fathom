package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// B7 fixtures for LX-43a, labelled by hand before the reading: 25 pairs for
// signature_text and 25 for external_inputs. Each label is the true answer a
// reader of the two files would give; the bar is zero false yes, and a
// definite answer must also equal its label.
type reviewLabel struct {
	name     string
	old, new map[string]string
	want     string
}

func goFile(body string) map[string]string { return map[string]string{"p.go": "package p\n\n" + body} }

var signatureTextFixtures = []reviewLabel{
	{"body literal", goFile("func A() int { return 1 }\n"), goFile("func A() int { return 2 }\n"), "yes"},
	{"body statement added", goFile("func A() {}\n"), goFile("func A() { println() }\n"), "yes"},
	{"body comment only", goFile("func A() {\n}\n"), goFile("func A() {\n\t// note\n}\n"), "yes"},
	{"body of one of two", goFile("func A() {}\nfunc B() int { return 1 }\n"), goFile("func A() {}\nfunc B() int { return 3 }\n"), "yes"},
	{"method body", goFile("type T struct{}\nfunc (T) M() int { return 1 }\n"), goFile("type T struct{}\nfunc (T) M() int { return 9 }\n"), "yes"},
	{"function added", goFile("func A() {}\n"), goFile("func A() {}\nfunc B() {}\n"), "yes"},
	{"function removed", goFile("func A() {}\nfunc B() {}\n"), goFile("func A() {}\n"), "yes"},
	{"body if", goFile("func A(x int) int { return x }\n"), goFile("func A(x int) int { if x > 0 { return 1 }; return x }\n"), "yes"},
	{"body loop", goFile("func A(n int) int { return n }\n"), goFile("func A(n int) int { for n > 1 { n-- }; return n }\n"), "yes"},
	{"body defer", goFile("func A() {}\n"), goFile("func A() { defer println() }\n"), "yes"},
	{"parameter added", goFile("func A(a int) {}\n"), goFile("func A(a, b int) {}\n"), "no"},
	{"parameter type", goFile("func A(a int) {}\n"), goFile("func A(a int64) {}\n"), "no"},
	{"result added", goFile("func A() {}\n"), goFile("func A() error { return nil }\n"), "no"},
	{"result type", goFile("func A() int { return 0 }\n"), goFile("func A() uint { return 0 }\n"), "no"},
	{"parameter renamed", goFile("func A(a int) {}\n"), goFile("func A(b int) {}\n"), "no"},
	{"receiver renamed", goFile("type T struct{}\nfunc (t T) M() {}\n"), goFile("type T struct{}\nfunc (x T) M() {}\n"), "no"},
	{"variadic", goFile("func A(a []int) {}\n"), goFile("func A(a ...int) {}\n"), "no"},
	{"type parameter", goFile("func A(a int) {}\n"), goFile("func A[T any](a T) {}\n"), "no"},
	{"signature and body", goFile("func A() int { return 1 }\n"), goFile("func A() int64 { return 2 }\n"), "no"},
	{"python body", map[string]string{"m.py": "def a():\n    return 1\n"}, map[string]string{"m.py": "def a():\n    return 2\n"}, "unknown"},
	{"typescript param", map[string]string{"m.ts": "export function a(x: number) {}\n"}, map[string]string{"m.ts": "export function a(x: string) {}\n"}, "unknown"},
	{"go and python", map[string]string{"p.go": "package p\n\nfunc A() {}\n", "m.py": "x = 1\n"}, map[string]string{"p.go": "package p\n\nfunc A() { println() }\n", "m.py": "x = 2\n"}, "unknown"},
	{"iota group", goFile("const (\n\tA = iota\n\tB\n)\n"), goFile("const (\n\tA = iota\n\tB\n\tC\n)\n"), "yes"},
	{"build constraint file", map[string]string{"p.go": "//go:build linux\n\npackage p\n\nfunc A() {}\n"}, map[string]string{"p.go": "//go:build linux\n\npackage p\n\nfunc A(x int) {}\n"}, "no"},
	{"symlink beside go", map[string]string{"p.go": "package p\n\nfunc A() {}\n", "l": "->p.go"}, map[string]string{"p.go": "package p\n\nfunc A() { println() }\n", "l": "->q.go"}, "unknown"},
}

func workflow(ref, comment string) map[string]string {
	return map[string]string{".github/workflows/ci.yml": "on: push\n" + comment + "jobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@" + ref + "\n"}
}

var sha40 = strings.Repeat("a", 40)
var sha40b = strings.Repeat("b", 40)
var digest = "sha256:" + strings.Repeat("c", 64)

func tf(body string) map[string]string { return map[string]string{"main.tf": body} }

var externalInputsFixtures = []reviewLabel{
	{"workflow comment, commit pin", workflow(sha40, ""), workflow(sha40, "# note\n"), "yes"},
	{"workflow commit to commit", workflow(sha40, ""), workflow(sha40b, ""), "yes"},
	{"workflow commit to tag", workflow(sha40, ""), workflow("v4", ""), "unknown"},
	{"workflow tag to commit", workflow("v4", ""), workflow(sha40, ""), "unknown"},
	{"workflow step added", workflow(sha40, ""), map[string]string{".github/workflows/ci.yml": "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@" + sha40 + "\n      - uses: actions/setup-go@" + sha40b + "\n"}, "no"},
	{"dockerfile comment, digest pin", map[string]string{"Dockerfile": "FROM alpine@" + digest + "\n"}, map[string]string{"Dockerfile": "# base\nFROM alpine@" + digest + "\n"}, "yes"},
	{"dockerfile digest to tag", map[string]string{"Dockerfile": "FROM alpine@" + digest + "\n"}, map[string]string{"Dockerfile": "FROM alpine:3.20\n"}, "no"},
	{"dockerfile stage added", map[string]string{"Dockerfile": "FROM alpine@" + digest + "\n"}, map[string]string{"Dockerfile": "FROM golang@" + digest + " AS b\nFROM alpine@" + digest + "\n"}, "no"},
	{"dockerfile run edit", map[string]string{"Dockerfile": "FROM alpine@" + digest + "\nRUN echo a\n"}, map[string]string{"Dockerfile": "FROM alpine@" + digest + "\nRUN echo b\n"}, "yes"},
	{"dockerfile tag to tag", map[string]string{"Dockerfile": "FROM alpine:3.19\n"}, map[string]string{"Dockerfile": "FROM alpine:3.20\n"}, "no"},
	{"compose image changed", map[string]string{"compose.yaml": "services:\n  web:\n    image: nginx@" + digest + "\n"}, map[string]string{"compose.yaml": "services:\n  web:\n    image: nginx:1\n"}, "no"},
	{"compose port edit", map[string]string{"compose.yaml": "services:\n  web:\n    image: nginx@" + digest + "\n    ports: [\"80:80\"]\n"}, map[string]string{"compose.yaml": "services:\n  web:\n    image: nginx@" + digest + "\n    ports: [\"81:80\"]\n"}, "yes"},
	{"go file only", goFile("func A() {}\n"), goFile("func A() { println() }\n"), "yes"},
	{"readme only", map[string]string{"README.md": "# a\n"}, map[string]string{"README.md": "# b\n"}, "yes"},
	{"terraform literal to variable", tf("resource \"aws_s3_bucket\" \"b\" {\n  bucket = \"x\"\n}\n"), tf("resource \"aws_s3_bucket\" \"b\" {\n  bucket = var.name\n}\n"), "no"},
	{"terraform literal value edit", tf("resource \"aws_s3_bucket\" \"b\" {\n  bucket = \"x\"\n}\n"), tf("resource \"aws_s3_bucket\" \"b\" {\n  bucket = \"y\"\n}\n"), "yes"},
	{"terraform reference to literal", tf("resource \"aws_s3_bucket\" \"b\" {\n  bucket = aws_s3_bucket.a.id\n}\n"), tf("resource \"aws_s3_bucket\" \"b\" {\n  bucket = \"x\"\n}\n"), "no"},
	{"terraform module added", tf(""), tf("module \"m\" {\n  source  = \"org/m/aws\"\n  version = \"1.0.0\"\n}\n"), "no"},
	{"terraform module version edit", tf("module \"m\" {\n  source  = \"org/m/aws\"\n  version = \"1.0.0\"\n}\n"), tf("module \"m\" {\n  source  = \"org/m/aws\"\n  version = \"2.0.0\"\n}\n"), "yes"},
	{"terraform module loses version", tf("module \"m\" {\n  source  = \"org/m/aws\"\n  version = \"1.0.0\"\n}\n"), tf("module \"m\" {\n  source  = \"org/m/aws\"\n}\n"), "no"},
	{"terraform comment", tf("resource \"aws_s3_bucket\" \"b\" {\n  bucket = \"x\"\n}\n"), tf("# c\nresource \"aws_s3_bucket\" \"b\" {\n  bucket = \"x\"\n}\n"), "yes"},
	{"terraform syntax error", tf("resource \"aws_s3_bucket\" \"b\" {\n  bucket = \"x\"\n}\n"), tf("resource \"aws_s3_bucket\" \"b\" {\n  bucket = \n"), "unknown"},
	{"terraform expression edit", tf("resource \"a\" \"b\" {\n  x = upper(\"a\")\n}\n"), tf("resource \"a\" \"b\" {\n  x = lower(\"a\")\n}\n"), "yes"},
	{"symlink beside dockerfile", map[string]string{"Dockerfile": "FROM alpine@" + digest + "\n", "l": "->Dockerfile"}, map[string]string{"Dockerfile": "FROM alpine@" + digest + "\n", "l": "->x"}, "unknown"},
	{"workflow added", map[string]string{"README.md": "a\n"}, map[string]string{"README.md": "a\n", ".github/workflows/ci.yml": workflow(sha40, "")[".github/workflows/ci.yml"]}, "no"},
}

func TestReviewB7LabelledFixtures(t *testing.T) {
	if len(signatureTextFixtures) != 25 || len(externalInputsFixtures) != 25 {
		t.Fatalf("B7 needs 25 + 25 fixtures, have %d + %d", len(signatureTextFixtures), len(externalInputsFixtures))
	}
	for _, set := range []struct {
		property string
		cases    []reviewLabel
		get      func(reviewReport) string
	}{
		{"signature_text", signatureTextFixtures, func(r reviewReport) string { return r.Properties.SignatureText }},
		{"external_inputs", externalInputsFixtures, func(r reviewReport) string { return r.Properties.ExternalInputs }},
	} {
		for _, c := range set.cases {
			rep, _, _ := runReview(t, c.old, c.new)
			got := set.get(rep)
			switch {
			case got == "yes" && c.want != "yes":
				t.Errorf("%s %q: false yes (label %s)", set.property, c.name, c.want)
			case got != "unknown" && got != c.want:
				t.Errorf("%s %q: %s, label %s", set.property, c.name, got, c.want)
			case got != c.want:
				t.Logf("%s %q: unknown, label %s (withheld)", set.property, c.name, c.want)
			}
		}
	}
}

// F85 uses the prospectively labelled T37 controls as committed before LX-43d.
func TestReviewGoContextPreregisteredProperties(t *testing.T) {
	data, err := os.ReadFile("../../calibration/oracles/lang-library/lx43c-review/labels.json")
	if err != nil {
		t.Fatal(err)
	}
	var labels []struct {
		ID            string `json:"id"`
		Before        string `json:"before"`
		After         string `json:"after"`
		SymbolSet     string `json:"symbol_set"`
		SignatureText string `json:"signature_text"`
	}
	if err := json.Unmarshal(data, &labels); err != nil {
		t.Fatal(err)
	}
	if len(labels) != 10 {
		t.Fatalf("got %d preregistered pairs, want 10", len(labels))
	}
	for _, label := range labels {
		t.Run(label.ID, func(t *testing.T) {
			root := t.TempDir()
			oldDir, newDir := filepath.Join(root, "old"), filepath.Join(root, "new")
			writeReviewTree(t, oldDir, map[string]string{"p.go": label.Before})
			writeReviewTree(t, newDir, map[string]string{"p.go": label.After})
			ctx := context.Background()
			doc, err := review(ctx, oldDir, newDir, "old", "new", 0)
			if err != nil {
				t.Fatal(err)
			}
			if got := doc.Properties.SymbolSet; got != label.SymbolSet {
				t.Errorf("symbol_set = %q, want %q", got, label.SymbolSet)
			}
			if got := doc.Properties.SignatureText; got != label.SignatureText {
				t.Errorf("signature_text = %q, want %q", got, label.SignatureText)
			}
			if problems := reviewSourceMismatches(ctx, doc, oldDir, newDir); len(problems) != 0 {
				t.Fatal(problems)
			}
		})
	}
}
