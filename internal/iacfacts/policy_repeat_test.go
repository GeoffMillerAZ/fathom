package iacfacts

import (
	"slices"
	"testing"
)

func TestPolicyUnderCountForEachOrDynamicIsConditional(t *testing.T) {
	const doc = `jsonencode({Statement = [{Effect = "Allow", Action = "s3:GetObject", Resource = "*"}]})`
	const statement = "\n  statement {\n    actions = [\"s3:GetObject\"]\n    resources = [\"*\"]\n  }\n"
	res := func(meta string) string {
		return "resource \"aws_iam_policy\" \"p\" {\n  " + meta + "\n  policy = " + doc + "\n}\n"
	}
	data := func(meta string) string {
		return "data \"aws_iam_policy_document\" \"d\" {\n  " + meta + statement + "}\n"
	}
	for name, c := range map[string]struct {
		src    string
		reason string
	}{
		"plain":         {res(""), ""},
		"count one":     {res("count = 1"), ""},
		"count zero":    {res("count = 0"), "conditional"},
		"count two":     {res("count = 2"), "conditional"},
		"count var":     {res("count = var.n"), "conditional"},
		"for_each":      {res("for_each = var.m"), "conditional"},
		"module":        {"module \"m\" {\n  count = 0\n  policy = " + doc + "\n}\n", "conditional"},
		"dynamic":       {"resource \"aws_iam_role\" \"r\" {\n  dynamic \"inline_policy\" {\n    for_each = var.p\n    content {\n      policy = " + doc + "\n    }\n  }\n}\n", "conditional"},
		"under count":   {"resource \"aws_iam_role\" \"r\" {\n  count = 0\n  inline_policy {\n    policy = " + doc + "\n  }\n}\n", "conditional"},
		"data one":      {data("count = 1"), ""},
		"data zero":     {data("count = 0"), "repeated-block"},
		"data for_each": {data("for_each = var.m"), "repeated-block"},
	} {
		set, err := ReadPolicyFile("main.tf", []byte(c.src))
		if err != nil {
			t.Fatal(err)
		}
		if len(set.Statements) != 1 {
			t.Errorf("%s: %d statements", name, len(set.Statements))
			continue
		}
		s := set.Statements[0]
		if c.reason == "" {
			if !s.Complete {
				t.Errorf("%s: incomplete %+v", name, s.Incomplete)
			}
		} else if s.Complete || !slices.ContainsFunc(s.Incomplete, func(g PolicyGap) bool { return g.Reason == c.reason }) {
			t.Errorf("%s: want %s, got %+v", name, c.reason, s.Incomplete)
		}
	}
}
