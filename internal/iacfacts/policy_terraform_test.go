package iacfacts

import (
	"slices"
	"strings"
	"testing"
)

func readTF(t *testing.T, name, src string) *PolicySet {
	t.Helper()
	set, err := ReadPolicyFile(name, []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func classes(m []PolicyMember) string {
	out := []string{}
	for _, v := range m {
		out = append(out, strings.TrimSpace(v.Type+" "+v.Class+" "+v.Pattern))
	}
	return strings.Join(out, ",")
}

func reasons(g []PolicyGap) []string {
	out := []string{}
	for _, v := range g {
		out = append(out, v.Member+" "+v.Reason)
	}
	slices.Sort(out)
	return out
}

func TestReadTerraformPoliciesDataSource(t *testing.T) {
	set := readTF(t, "main.tf", `data "aws_iam_policy_document" "d" {
  statement {
    actions   = ["s3:GetObject"]
    resources = [aws_s3_bucket.b.arn, "arn:aws:s3:::b/&{aws:username}"]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "StringEquals"
      variable = "aws:PrincipalTag/team"
      values   = ["v"]
    }
  }
  statement {
    effect        = "Deny"
    not_actions   = ["iam:*"]
    not_resources = var.arns
    not_principals {
      type        = "AWS"
      identifiers = ["arn:aws:iam::123456789012:root", var.role]
    }
  }
}
`)
	if !set.Complete || len(set.Statements) != 2 {
		t.Fatalf("set %+v", set)
	}
	a, b := set.Statements[0], set.Statements[1]
	if !a.Complete || a.Effect != "Allow" || a.Resource != "data.aws_iam_policy_document.d" || a.Span.StartLine != 2 ||
		classes(a.Resources) != "pattern,reference" || classes(a.Principals) != "all" ||
		a.Conditions[0].Operator != "StringEquals" || !a.Conditions[0].Keys[0].Cut {
		t.Fatalf("a %+v", a)
	}
	if b.Complete || b.Effect != "Deny" || b.ActionElement != "NotAction" || b.ResourceElement != "NotResource" ||
		classes(b.Principals) != "AWS exact,AWS reference" || !slices.Equal(reasons(b.Incomplete), []string{"resource reference"}) {
		t.Fatalf("b %+v", b)
	}
}

func TestReadTerraformPoliciesNeverShorter(t *testing.T) {
	set := readTF(t, "main.tf", `data "aws_iam_policy_document" "d" {
  source_policy_documents = [data.aws_iam_policy_document.x.json]
  statement { actions = ["s3:GetObject"] }
  dynamic "statement" {
    for_each = var.l
    content {}
  }
}
resource "aws_iam_role_policy" "p" {
  policy = jsonencode({
    Statement = concat([], var.more)
  })
}
resource "aws_iam_role_policy" "q" {
  policy = jsonencode({ Statement = [
    { Effect = "Allow", Action = "s3:GetObject", Resource = "${aws_s3_bucket.b.arn}/*" },
    { Effect = "Allow", Action = var.a, Resource = var.list },
    { Effect = "Allow", Action = "s3:GetObject", Resource = [for x in var.l : x], (var.k) = 1 },
    { Effect = "Allow", Action = "s3:GetObject", Resource = format("%s", "x"), Principal = var.p },
    { Effect = "Allow", Action = "s3:GetObject", Condition = { StringEquals = { (var.k) = "v" } } },
    var.statement,
  ] })
}
resource "aws_iam_role_policy" "f" {
  policy = file("p.json")
}
`)
	want := []string{"document function-call", "document merged-document", "statement dynamic-block",
		"statement function-call", "statement reference"}
	if set.Complete || !slices.Equal(reasons(set.Unread), want) {
		t.Fatalf("unread %v", reasons(set.Unread))
	}
	wantStatements := [][]string{
		{"statement merged-document"},
		{"resource interpolation"},
		{"action reference", "resource reference-list"},
		{"resource for", "statement computed-key"},
		{"principal reference", "resource function-call"},
		{"condition computed-key"},
	}
	if len(set.Statements) != len(wantStatements) {
		t.Fatalf("statements %+v", set.Statements)
	}
	for i, s := range set.Statements {
		if got := reasons(s.Incomplete); s.Complete || !slices.Equal(got, wantStatements[i]) {
			t.Errorf("statement %d: %v, want %v", i, got, wantStatements[i])
		}
	}
}

func TestReadTerraformPoliciesJSONForms(t *testing.T) {
	set := readTF(t, "main.tofu", `resource "aws_iam_role" "r" {
  assume_role_policy = <<-DOC
    {"Statement": [
      {"Effect": "Allow", "Action": "sts:AssumeRole", "Principal": {"Service": "ec2.amazonaws.com"}},
      {"Action": "sts:TagSession", "Resource": "arn:x:$${aws:username}"}
    ]}
  DOC
  inline_policy {
    policy = jsonencode({ Statement = { Effect = "Allow", Action = "s3:*", Resource = [var.a, aws_x.y[0].arn] } })
  }
}
locals {
  t = <<DOC
{"Statement":[{"Effect":"Allow","Action":"${var.a}"}]}
DOC
}
`)
	if len(set.Statements) != 3 || !slices.Equal(reasons(set.Unread), []string{"document interpolation"}) {
		t.Fatalf("set %+v", set)
	}
	a, b, c := set.Statements[0], set.Statements[1], set.Statements[2]
	if !a.Complete || a.Span.StartLine != 4 || a.Property != "assume_role_policy" || classes(a.Principals) != "Service exact" {
		t.Fatalf("a %+v", a)
	}
	if b.Complete || b.Effect != "" || classes(b.Resources) != "pattern" {
		t.Fatalf("b %+v", b)
	}
	if !c.Complete || c.Property != "inline_policy.policy" || classes(c.Resources) != "reference,reference" {
		t.Fatalf("c %+v", c)
	}
	over := readTF(t, "x_override.tf", `data "aws_iam_policy_document" "d" {
  statement { actions = ["s3:*"] }
}`)
	if over.Complete || len(over.Statements) != 0 || over.Unread[0].Reason != "override-file" {
		t.Fatalf("override %+v", over)
	}
}

func TestReadTerraformPoliciesInterpolatedDocumentIsNamed(t *testing.T) {
	for name, src := range map[string]string{
		"statement list": "locals {\n  p = <<DOC\n{\"Statement\": ${jsonencode(local.s)}}\nDOC\n}\n",
		"whole document": "resource \"x\" \"y\" {\n  policy = <<DOC\n${jsonencode(local.d)}\nDOC\n}\n",
		"quoted":         "resource \"x\" \"y\" {\n  assume_role_policy = \"{${local.body}}\"\n}\n",
	} {
		set := readTF(t, "main.tf", src)
		if set.Complete || !slices.Equal(reasons(set.Unread), []string{"document interpolation"}) {
			t.Errorf("%s: %+v", name, set)
		}
	}
	wrapped := readTF(t, "main.tf", `resource "x" "y" {
  policy = "${jsonencode({ Statement = [{ Effect = "Allow", Action = "s3:*" }] })}"
}`)
	if len(wrapped.Statements) != 1 {
		t.Errorf("wrapped: %+v", wrapped)
	}
}

func TestReadTerraformPoliciesKeepsWrittenPrincipals(t *testing.T) {
	written := `principals {
      type        = "AWS"
      identifiers = ["*"]
    }`
	computed := `principals {
      type        = "AWS"
      identifiers = var.more
    }`
	for name, blocks := range map[string]string{"written first": written + "\n    " + computed, "computed first": computed + "\n    " + written} {
		set := readTF(t, "main.tf", `data "aws_iam_policy_document" "d" {
  statement {
    actions = ["s3:GetObject"]
    `+blocks+`
  }
}
`)
		if len(set.Statements) != 1 {
			t.Fatalf("%s: %+v", name, set)
		}
		got := classes(set.Statements[0].Principals)
		if !strings.Contains(got, "AWS all") || !strings.Contains(got, "AWS expression") {
			t.Errorf("%s: principals %q", name, got)
		}
	}
}

func TestPolicySAMConnectorsAreNeverSilent(t *testing.T) {
	set := readTF(t, "t.yaml", `AWSTemplateFormatVersion: "2010-09-09"
Transform: AWS::Serverless-2016-10-31
Resources:
  F:
    Type: AWS::Serverless::Function
    Connectors: {C: {Properties: {Destination: {Id: T}, Permissions: [Read]}}}
  T: {Type: "AWS::DynamoDB::Table"}
`)
	if set.Complete || !slices.Equal(reasons(set.Unread), []string{"resource sam-shorthand"}) {
		t.Fatalf("set %+v", set)
	}
}

func TestTerraformPolicyReferencesDoNotAssumeCardinality(t *testing.T) {
	set := readTF(t, "main.tf", `resource "aws_iam_role_policy" "p" {
  policy = var.x
}
resource "aws_iam_role_policy" "q" {
  policy = local.doc
}
resource "aws_iam_role_policy" "r" {
  policy = jsonencode({ Statement = [
    { Effect = "Allow", Action = "s3:GetObject", Resource = var.arn },
    { Effect = "Allow", Action = "s3:GetObject", Resource = local.name },
    { Effect = "Allow", Action = "s3:GetObject", Resource = [var.arn] },
  ] })
}`)
	if set.Complete || !slices.Equal(reasons(set.Unread), []string{"document reference", "document reference"}) {
		t.Fatalf("unread: %+v", set)
	}
	if len(set.Statements) != 3 {
		t.Fatalf("statements: %+v", set.Statements)
	}
	for i := 0; i < 2; i++ {
		s := set.Statements[i]
		if s.Complete || !slices.Equal(reasons(s.Incomplete), []string{"resource reference-list"}) || classes(s.Resources) != "expression" {
			t.Errorf("statement %d: %+v", i, s)
		}
	}
	if s := set.Statements[2]; !s.Complete || classes(s.Resources) != "reference" {
		t.Errorf("explicit list: %+v", s)
	}
}
