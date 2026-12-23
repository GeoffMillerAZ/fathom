package iacfacts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type tofuStatement struct {
	Effect           string   `json:"effect"`
	ActionElement    string   `json:"actionElement"`
	Actions          []string `json:"actions"`
	ResourceElement  string   `json:"resourceElement"`
	Resources        []string `json:"resources"`
	PrincipalElement string   `json:"principalElement"`
	Principals       []string `json:"principals"`
	Conditions       []string `json:"conditions"`
}

type tofuBlock struct {
	File       string          `json:"file"`
	Form       string          `json:"form"`
	Start      int             `json:"start"`
	End        int             `json:"end"`
	Evaluated  bool            `json:"evaluated"`
	Markers    int             `json:"markers"`
	Statements []tofuStatement `json:"statements"`
}

// sorted copies and sorts a list. Repeats stay: each side holds one entry per value the provider renders, so a
// dropped member of a class shows as a lower count.
func sorted(s []string) []string {
	s = append([]string{}, s...)
	slices.Sort(s)
	return s
}

func asTofu(s PolicyStatement) tofuStatement {
	out := tofuStatement{Effect: s.Effect, ActionElement: s.ActionElement, ResourceElement: s.ResourceElement,
		PrincipalElement: s.PrincipalElement}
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
		keys := []string{}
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
	out.Actions, out.Resources = sorted(out.Actions), sorted(out.Resources)
	out.Principals, out.Conditions = sorted(out.Principals), sorted(out.Conditions)
	return out
}

// agreeWithTofu grades the reader against the native reading of the blocks of dir.
func agreeWithTofu(t *testing.T, dir, expected string) map[string]int {
	t.Helper()
	data, err := os.ReadFile(expected)
	if err != nil {
		t.Fatal(err)
	}
	var blocks []tofuBlock
	if err := json.Unmarshal(data, &blocks); err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	files := map[string]*PolicySet{}
	for _, b := range blocks {
		set := files[b.File]
		if set == nil {
			src, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(b.File)))
			if err != nil {
				t.Fatal(err)
			}
			if set, err = ReadPolicyFile(b.File, src); err != nil {
				t.Fatalf("%s: %v", b.File, err)
			}
			files[b.File] = set
		}
		inside := func(s Span) bool { return s.StartLine >= b.Start && s.StartLine <= b.End }
		var ours []PolicyStatement
		complete := true
		for _, s := range set.Statements {
			if inside(s.Span) {
				ours = append(ours, s)
				complete = complete && s.Complete
			}
		}
		for _, g := range set.Unread {
			complete = complete && !inside(g.Span)
		}
		if !b.Evaluated {
			count["unevaluated"]++
			if complete {
				t.Errorf("%s:%d: a block tofu cannot evaluate reads complete", b.File, b.Start)
			}
			continue
		}
		count["native"] += len(b.Statements)
		count["native "+b.Form] += len(b.Statements)
		if b.Markers > 0 {
			count["marked"] += len(b.Statements)
		}
		for _, want := range b.Statements {
			if len(want.Conditions) > 0 {
				count["condition"]++
			}
		}
		if complete && len(ours) != len(b.Statements) {
			t.Errorf("%s:%d: %d statements, native %d", b.File, b.Start, len(ours), len(b.Statements))
			continue
		}
		left := slices.Clone(b.Statements)
		for i, s := range ours {
			if !s.Complete {
				continue
			}
			got := asTofu(s)
			// A block with a gap may hold fewer statements than tofu, so only there is the position not asked.
			same := func(want tofuStatement) bool {
				want.Actions, want.Resources = sorted(want.Actions), sorted(want.Resources)
				want.Principals, want.Conditions = sorted(want.Principals), sorted(want.Conditions)
				return reflect.DeepEqual(got, want)
			}
			at := slices.IndexFunc(left, same)
			if complete {
				at = -1
				if same(b.Statements[i]) {
					at = 0
				}
			}
			if at < 0 {
				t.Errorf("%s:%d: statement %d:\n got %+v\nnative %+v", b.File, b.Start, i, got, b.Statements)
				continue
			}
			left = slices.Delete(left, at, at+1)
			count["read complete"]++
		}
	}
	return count
}

// The native side is tofu with the AWS provider (calibration/oracles/lang-library/lp2-48e). Its reading of the
// hand-written fixtures is committed. The corpus is fetched by run.sh and graded from the folder that
// FATHOM_TF_POLICY_CORPUS names.
func TestTerraformPoliciesAgreeWithTofu(t *testing.T) {
	t.Run("fixtures", func(t *testing.T) {
		count := agreeWithTofu(t, "testdata/policy", "testdata/policy/expected.json")
		if count["native data"] == 0 || count["native jsonencode"] == 0 || count["marked"] == 0 || count["unevaluated"] == 0 {
			t.Errorf("fixtures grade too little: %v", count)
		}
	})
	t.Run("corpus", func(t *testing.T) {
		dir := os.Getenv("FATHOM_TF_POLICY_CORPUS")
		if dir == "" {
			t.Skip("FATHOM_TF_POLICY_CORPUS is not set")
		}
		count := agreeWithTofu(t, dir, filepath.Join(dir, "native.json"))
		t.Logf("counts %v", count)
		for name, least := range map[string]int{"native": 200, "native data": 60, "native jsonencode": 60, "condition": 20, "marked": 40, "unevaluated": 40} {
			if count[name] < least {
				t.Errorf("%s: %d, the bar is %d", name, count[name], least)
			}
		}
		if count["read complete"]*5 < count["native"]*4 {
			t.Errorf("read complete %d of %d native, under 0.80", count["read complete"], count["native"])
		}
	})
}
