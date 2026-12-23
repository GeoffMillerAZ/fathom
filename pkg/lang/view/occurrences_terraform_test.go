package view

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/fstest"
)

const terraformReads = `# module.net.vpc_id and var.region are read below
variable "region" {
  type = string
}
locals {
  name = "a-${var.region}"
  ids  = module.net[*].vpc_id
  one  = module.net["a"].vpc_id
  all  = values(module.net)[*].vpc_id
  note = "var.region"
}
resource "aws_s3_bucket" "b" {
  bucket     = var.region
  depends_on = [module.net]
  tags       = { for k, v in var.tags : k => v if k != var.region }
}
output "net" {
  value = module.net
}
output "bucket" {
  value = var.m[var.region].arn
}
`

func terraformRows(t *testing.T, name, src string) string {
	t.Helper()
	got := ReadOccurrences(context.Background(), fstest.MapFS{"m/main.tf": {Data: []byte(src)}}, name, TreeOptions{})
	var out []string
	for _, f := range got.Files {
		if f.Dialect != "terraform" {
			t.Fatalf("dialect = %q", f.Dialect)
		}
		for _, r := range f.Ranges {
			out = append(out, src[r.StartByte:r.EndByte]+"@"+fmt.Sprint(r.Line))
		}
		for _, u := range f.Unknown {
			out = append(out, "?"+u.Reason+" "+src[u.Range.StartByte:u.Range.EndByte]+"@"+fmt.Sprint(u.Range.Line))
		}
		out = append(out, fmt.Sprintf("c%d s%d", f.CommentMatches, f.StringMatches))
	}
	for _, s := range got.Skipped {
		out = append(out, "skip "+s.Reason)
	}
	return strings.Join(out, "; ")
}

func TestTerraformOccurrencesReadReferences(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"var.region", "var.region@6; var.region@13; var.region@15; var.region@21; c1 s1"},
		// An instance key or a splat does not hide the output. The whole module may hide it.
		{"module.net.vpc_id", `module.net[*].vpc_id@7; module.net["a"].vpc_id@8; ?whole-value module.net@9; ?whole-value module.net@18; c1 s0`},
		{"module.net", `module.net@7; module.net@8; module.net@9; module.net@14; module.net@18; c1 s0`},
		{"var.tags", "var.tags@15; c0 s0"},
		{"var.reg", "c0 s0"},
		// A declaration writes its name as a label, so it is a string match and no read.
		{"region", "region@6; region@13; region@15; region@21; c1 s2"},
	} {
		if got := terraformRows(t, tc.name, terraformReads); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
}

const terraformKeys = `resource "aws_instance" "web" {
  provisioner "local-exec" {
    command = "echo ${self.private_ip}"
  }
}
locals {
  a = local.o["k"].sub
  b = local.o[var.x].sub
  c = var.subnets[count.index].id
  d = module.m["k"].out
}
moved {
  from = aws_instance.old
  to   = aws_instance.web
}
import {
  to = aws_instance.web
  id = var.id
}
removed {
  from = aws_instance.web
}
`

func TestTerraformOccurrencesReadSelfAndKeys(t *testing.T) {
	for _, tc := range []struct{ name, want string }{
		{"aws_instance.web.private_ip", "self.private_ip@3; c0 s0"},
		// moved, import and removed name state addresses and read nothing.
		{"aws_instance.web", "self@3; c0 s0"},
		{"aws_instance.old", "c0 s0"},
		{"var.id", "var.id@18; c0 s0"},
		{"local.o.k.sub", `local.o["k"].sub@7; ?computed-access local.o[var.x].sub@8; c0 s0`},
		{"local.o.sub", "local.o[var.x].sub@8; c0 s0"},
		{"var.subnets.id", "var.subnets[count.index].id@9; c0 s0"},
		{"module.m.out", `module.m["k"].out@10; c0 s0`},
	} {
		if got := terraformRows(t, tc.name, terraformKeys); got != tc.want {
			t.Errorf("%s:\n got %s\nwant %s", tc.name, got, tc.want)
		}
	}
}

func TestTerraformOccurrencesRefuseUnreadSource(t *testing.T) {
	for _, src := range []string{"a = var.x +\n", "resource \"a\" {\n b = var.x\n"} {
		if got, want := terraformRows(t, "var.x", src), "skip syntax-errors"; got != want {
			t.Errorf("%q: got %s, want %s", src, got, want)
		}
	}
}
