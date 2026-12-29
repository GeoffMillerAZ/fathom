package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCensus(t *testing.T) {
	d := t.TempDir()
	files := map[string]string{
		"a.tf": `variable "x" {}
resource "aws_thing" "a" {
 direct = var.x
 compound = var.x + 1
 indexed = aws_thing.b[0].id
 dynamic "setting" {
 for_each = var.x
 content {
 v = local.z
 }
}
}
module "a" { source = "./here" }
module "b" { source = "example/a/b" }
module "c" { source = var.x }
`,
		"b.tf": `locals { z = var.x }
resource "aws_thing" "b" {}
output "x" { value = aws_thing.a.id }
`,
	}
	for p, s := range files {
		if err := os.WriteFile(filepath.Join(d, p), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := census(d)
	if err != nil {
		t.Fatal(err)
	}
	if r.Modules["relative"] != 1 || r.Modules["nonlocal"] != 1 || r.Modules["nonliteral"] != 1 {
		t.Fatalf("modules: %#v", r.Modules)
	}
	expect := map[string]int{"resource|variable|plain|same": 1, "resource|variable|compound|same": 1, "resource|resource|indexed|cross": 1, "resource|local|dynamic|cross": 1, "locals|variable|plain|cross": 1, "output|resource|plain|cross": 1, "module|variable|plain|same": 1}
	for k, v := range expect {
		if r.References[k] != v {
			t.Errorf("%s got %d want %d; %#v", k, r.References[k], v, r.References)
		}
	}
}
func TestParseGapDoesNotImprove(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "broken.tf"), []byte("resource {"), 0600)
	r, e := census(d)
	if e != nil {
		t.Fatal(e)
	}
	if r.Gaps["parse"] != 1 {
		t.Fatalf("gaps %#v", r.Gaps)
	}
}

func TestAmbiguousAndIncompleteDirectories(t *testing.T) {
	d := t.TempDir()
	for name, body := range map[string]string{
		"a.tf": "variable \"x\" {}\noutput \"v\" { value = var.x }\n",
		"b.tf": "variable \"x\" {}\n",
	} {
		if err := os.WriteFile(filepath.Join(d, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := census(d)
	if err != nil {
		t.Fatal(err)
	}
	if r.References["output|variable|plain|ambiguous"] != 1 {
		t.Fatalf("ambiguous: %#v", r.References)
	}
	if err := os.WriteFile(filepath.Join(d, "broken.tf"), []byte("!"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err = census(d)
	if err != nil {
		t.Fatal(err)
	}
	if r.References["output|variable|plain|configuration-unknown"] != 1 || r.GapFiles["broken.tf"] != "parse" {
		t.Fatalf("incomplete: %#v %#v", r.References, r.GapFiles)
	}
}

func TestMissingRootFailsClosed(t *testing.T) {
	if _, err := census(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Fatal("missing corpus must fail, not return an empty result")
	}
}
