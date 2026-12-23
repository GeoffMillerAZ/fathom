package iac_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
)

func TestReadPolicyStatements(t *testing.T) {
	doc := `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"s3:GetObject","Resource":"arn:aws:s3:::secret-name/*",
"Condition":{"StringEquals":{"idp.example.com:aud":"secret-value"}}}]}`
	set, err := iac.ReadPolicyStatements(context.Background(), "p.json", []byte(doc), iac.WithValues())
	if err != nil {
		t.Fatal(err)
	}
	s := set.Statements[0]
	if !set.Complete || !s.Complete || s.Span.StartLine != 1 || s.Resources[0].Class != "pattern" || s.Conditions[0].Keys[0].Class != "withheld" {
		t.Fatalf("statement %+v", s)
	}
	out, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret", "idp.example.com"} {
		if strings.Contains(string(out), secret) {
			t.Fatalf("output holds source text: %s", out)
		}
	}
	for _, name := range []string{"main.hcl", "other.json"} {
		var none *iac.NoReaderError
		if _, err := iac.ReadPolicyStatements(context.Background(), name, []byte(`{"a":1}`)); !asNoReader(err, &none) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestReadPolicyStatementsTerraform(t *testing.T) {
	src := `data "aws_iam_policy_document" "d" {
  statement {
    actions   = ["s3:GetObject"]
    resources = [aws_s3_bucket.secret_name.arn, "arn:aws:s3:::secret-name"]
  }
}`
	set, err := iac.ReadPolicyStatements(context.Background(), "main.tf", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	s := set.Statements[0]
	if !set.Complete || !s.Complete || s.Effect != "Allow" || s.Resource != "data.aws_iam_policy_document.d" {
		t.Fatalf("set %+v", set)
	}
	out, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "secret") {
		t.Fatalf("output holds source text: %s", out)
	}
}

type nativeStatement struct {
	Line             int      `json:"line"`
	Computed         bool     `json:"computed"`
	Refused          string   `json:"refused"`
	Effect           string   `json:"effect"`
	ActionElement    string   `json:"actionElement"`
	Actions          []string `json:"actions"`
	ResourceElement  string   `json:"resourceElement"`
	Resources        []string `json:"resources"`
	PrincipalElement string   `json:"principalElement"`
	Principals       []string `json:"principals"`
	Conditions       []string `json:"conditions"`
}

// uniq sorts a list and drops repeats, which the CDK model does too.
func uniq(s []string) []string {
	slices.Sort(s)
	return append([]string{}, slices.Compact(s)...)
}

func asNative(s iac.PolicyStatement) nativeStatement {
	out := nativeStatement{Line: s.Span.StartLine, Effect: s.Effect, ActionElement: s.ActionElement,
		ResourceElement: s.ResourceElement, PrincipalElement: s.PrincipalElement}
	for _, m := range s.Actions {
		out.Actions = append(out.Actions, strings.TrimSpace(m.Class+" "+m.Pattern))
	}
	for _, m := range s.Resources {
		out.Resources = append(out.Resources, m.Class)
	}
	for _, m := range s.Principals {
		out.Principals = append(out.Principals, m.Type+" "+m.Class)
	}
	for _, c := range s.Conditions {
		var keys []string
		for _, k := range c.Keys {
			text := k.Class
			if k.Key != "" {
				text += " " + k.Key
			}
			if k.Cut {
				text += " cut"
			}
			keys = append(keys, text)
		}
		slices.Sort(keys)
		out.Conditions = append(out.Conditions, c.Operator+": "+strings.Join(keys, ", "))
	}
	out.Actions, out.Resources, out.Principals = uniq(out.Actions), uniq(out.Resources), uniq(out.Principals)
	out.Conditions = uniq(out.Conditions)
	return out
}

// The native side is aws-cdk-lib's policy model (calibration/oracles/lang-library/lp2-48d/native.js). Its reading
// of the hand-written fixtures is committed. The corpus is fetched by run.sh and graded from the folder that
// FATHOM_POLICY_CORPUS names.
func TestPolicyStatementsAgreeWithCDK(t *testing.T) {
	t.Run("fixtures", func(t *testing.T) {
		count := agreeWithNative(t, "testdata/policy", "testdata/policy/expected.json")
		if count["statements"] == 0 || count["computed"] == 0 || count["key"] == 0 {
			t.Errorf("fixtures grade too little: %v", count)
		}
	})
	t.Run("corpus", func(t *testing.T) {
		dir := os.Getenv("FATHOM_POLICY_CORPUS")
		if dir == "" {
			t.Skip("FATHOM_POLICY_CORPUS is not set: calibration/oracles/lang-library/lp2-48d/run.sh fetches the corpus")
		}
		count := agreeWithNative(t, dir, path.Join(dir, "native.json"))
		for name, least := range map[string]int{"statements": 300, "document": 100, "template": 100, "condition": 40, "key": 20, "computed": 40} {
			if count[name] < least {
				t.Errorf("%s: %d, below the bar of %d", name, count[name], least)
			}
		}
		t.Log(count)
	})
}

func agreeWithNative(t *testing.T, dir, native string) map[string]int {
	t.Helper()
	raw, err := os.ReadFile(native)
	if err != nil {
		t.Fatal(err)
	}
	var files []struct {
		File       string            `json:"file"`
		Statements []nativeStatement `json:"statements"`
	}
	if err := json.Unmarshal(raw, &files); err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, f := range files {
		src, err := os.ReadFile(path.Join(dir, f.File))
		if err != nil {
			t.Fatal(err)
		}
		set, err := iac.ReadPolicyStatements(context.Background(), f.File, src)
		var none *iac.NoReaderError
		if asNoReader(err, &none) && len(f.Statements) == 0 {
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", f.File, err)
			continue
		}
		count["files"]++
		if len(set.Statements) != len(f.Statements) {
			t.Errorf("%s: %d statements, native %d", f.File, len(set.Statements), len(f.Statements))
			continue
		}
		for i, want := range f.Statements {
			s := set.Statements[i]
			count["statements"]++
			if s.Resource == "" {
				count["document"]++
			} else {
				count["template"]++
			}
			if len(s.Conditions) > 0 {
				count["condition"]++
			}
			if slices.ContainsFunc(s.Conditions, func(c iac.PolicyCondition) bool {
				return slices.ContainsFunc(c.Keys, func(k iac.PolicyConditionKey) bool { return k.Cut || k.Class == "withheld" })
			}) {
				count["key"]++
			}
			got := asNative(s)
			switch {
			case got.Line != want.Line:
				t.Errorf("%s: statement %d at line %d, native %d", f.File, i, got.Line, want.Line)
			case want.Computed:
				count["computed"]++
				if s.Complete {
					t.Errorf("%s:%d: a computed member reads complete", f.File, want.Line)
				}
			case !s.Complete:
				t.Errorf("%s:%d: incomplete with no computed member: %+v", f.File, want.Line, s.Incomplete)
			case want.Refused != "":
				count["refused"]++
			default:
				want.Actions, want.Resources, want.Principals = uniq(want.Actions), uniq(want.Resources), uniq(want.Principals)
				want.Conditions = uniq(want.Conditions)
				if !reflect.DeepEqual(got, want) {
					t.Errorf("%s:%d:\n got %+v\nwant %+v", f.File, want.Line, got, want)
				}
			}
		}
	}
	return count
}

func asNoReader(err error, target **iac.NoReaderError) bool { return errors.As(err, target) }
