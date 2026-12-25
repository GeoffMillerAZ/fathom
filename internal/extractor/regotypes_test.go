package extractor

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

type regoTypeClaim struct {
	state, reason, field string
	types                []string
	withheld             string
}

// regoTypeClaims gathers the facts of each rule body by the line of its state.
func regoTypeClaims(src []byte) map[int]*regoTypeClaim {
	out := map[int]*regoTypeClaim{}
	var cur *regoTypeClaim
	for _, f := range ReadRegoTypeTests(src) {
		switch key := strings.TrimPrefix(f.Key, "rego.type."); key {
		case "state":
			cur = &regoTypeClaim{state: f.Value}
			out[f.Line] = cur
		case "reason":
			cur.reason = f.Value
		case "field":
			cur.field = f.Value
		case "withheld":
			cur.withheld = f.Value
		default:
			cur.types = append(cur.types, f.Value)
		}
	}
	return out
}

func TestReadRegoTypeTests(t *testing.T) {
	limited := func(field string, types ...string) regoTypeClaim {
		return regoTypeClaim{state: "limited", field: field, types: types}
	}
	unknown := func(reason string) regoTypeClaim { return regoTypeClaim{state: "unknown", reason: reason} }
	open := regoTypeClaim{state: "not-limited-here"}
	for _, c := range []struct {
		body string
		want regoTypeClaim
	}{
		{`input.kind == "Pod"`, limited("kind", "Pod")},
		{`input.kind = "Pod"`, limited("kind", "Pod")},
		{`"Pod" == input["kind"]`, limited("kind", "Pod")},
		{`input.kind in {"Pod", "Job", "Pod"}`, limited("kind", "Job", "Pod")},
		{"o := input.request.object\n\to.kind == \"Pod\"", limited("request.object.kind", "Pod")},
		{"q := input.request\n\to := q.object\n\to.kind == \"Pod\"", unknown("alias")},
		{"o.kind == \"Pod\"\n\to = input.request.object", limited("request.object.kind", "Pod")},
		{"o.kind == \"Pod\"\n\to = q.object\n\tq = input.request", unknown("alias")},
		{`not input.kind == "Pod"`, unknown("negation")},
		{`input.kind != "Pod"`, unknown("unread-test")},
		{`f(input.kind)`, unknown("unread-test")},
		{`data.lib.pod with input.kind as "Pod"`, unknown("helper-rule")},
		{"every c in input.spec.containers {\n\t\tc.name == input.kind\n\t}", unknown("every")},
		{"input.kind == \"Pod\"\n\tinput.kind == \"Job\"", unknown("contradiction")},
		{`input.metadata.name == "x"`, open},
		{`input.kind == "not a kind"`, regoTypeClaim{state: "limited", field: "kind", withheld: "1"}},
		{`input.resource_changes[_].type == "Pod"`, regoTypeClaim{state: "limited", field: "resource_changes[].type", withheld: "1"}},
	} {
		got := regoTypeClaims([]byte("package p\n\nimport rego.v1\n\nr if {\n\t" + c.body + "\n}\n"))[5]
		if got == nil || got.state != c.want.state || got.reason != c.want.reason || got.field != c.want.field ||
			got.withheld != c.want.withheld || !slices.Equal(got.types, c.want.types) {
			t.Errorf("%q: got %+v, want %+v", c.body, got, c.want)
		}
	}
	for _, c := range []struct {
		top, body string
		want      regoTypeClaim
	}{
		{``, "names := {\"Pod\", \"Job\"}\n\tinput.kind == names[_]", limited("kind", "Job", "Pod")},
		{``, "input.kind in names\n\tnames = [\"Pod\"]", limited("kind", "Pod")},
		{`names := {"Pod"}`, `input.kind == names[_]`, limited("kind", "Pod")},
		{`names = ["Pod", "Job"]`, `names[_] == input.kind`, limited("kind", "Job", "Pod")},
		{`names := {"Pod"}`, `input.kind in names`, limited("kind", "Pod")},
		{"names := {\"Pod\"}\nnames := {\"Job\"}", `input.kind in names`, unknown("unread-test")},
		{"names contains \"Pod\"\nnames contains \"Job\"", `input.kind in names`, unknown("unread-test")},
		{`names := {x | x := data.kinds[_]}`, `input.kind in names`, unknown("unread-test")},
		{`names := {"Pod"} if input.x`, `input.kind in names`, unknown("unread-test")},
		{`names := {"Pod"}`, "names := input.kinds\n\tinput.kind in names", unknown("unread-test")},
		{`names := {"Pod"}`, "some names in input.kinds\n\tinput.kind in names", unknown("unread-test")},
		{`names := {"Pod"}`, "[names, _] := input.pair\n\tinput.kind in names", unknown("unread-test")},
		{`names := {"Pod"}`, "{\"k\": names} := input\n\tinput.kind == names[_]", unknown("unread-test")},
		{``, "names := {\"Pod\"}\n\tnames := {\"Job\"}\n\tinput.kind in names", unknown("unread-test")},
	} {
		src := "package p\n\nimport rego.v1\n\n" + c.top + "\n\nr if {\n\t" + c.body + "\n}\n"
		var got *regoTypeClaim
		for line, claim := range regoTypeClaims([]byte(src)) {
			if strings.HasPrefix(strings.Split(src, "\n")[line-1], "r if") {
				got = claim
			}
		}
		if got == nil || got.state != c.want.state || got.reason != c.want.reason || got.field != c.want.field ||
			!slices.Equal(got.types, c.want.types) {
			t.Errorf("%q %q: got %+v, want %+v", c.top, c.body, got, c.want)
		}
	}
	if got := ReadRegoTypeTests([]byte("package p\n\nf(x) := x.kind == \"Pod\"\n")); len(got) != 0 {
		t.Errorf("a function has no facts: %+v", got)
	}
}

// opa.json is what OPA partial evaluation answers for the same fixtures. The
// program in calibration/oracles/lang-library/lp2-68b records it.
func TestRegoTypeTestsAgreeWithPartialEvaluation(t *testing.T) {
	// The regression floor, measured on these fixtures over the rules OPA shows
	// limited by their own body. It is not the bar of the reading.
	const floorClaimed, floorLimited = 16, 17
	raw, err := os.ReadFile("testdata/regotypes/opa.json")
	if err != nil {
		t.Fatal(err)
	}
	var answers []struct {
		File, Verdict, Field, Own string
		Line                      int
		Types                     []string
	}
	if err := json.Unmarshal(raw, &answers); err != nil {
		t.Fatal(err)
	}
	files := map[string]map[int]*regoTypeClaim{}
	claimed, limited := 0, 0
	for _, a := range answers {
		if files[a.File] == nil {
			src, err := os.ReadFile("testdata/regotypes/" + a.File)
			if err != nil {
				t.Fatal(err)
			}
			files[a.File] = regoTypeClaims(src)
		}
		if a.Own == "limited" {
			limited++
		}
		c := files[a.File][a.Line]
		delete(files[a.File], a.Line)
		if c == nil {
			t.Errorf("%s:%d: no facts", a.File, a.Line)
			continue
		}
		if c.state != "limited" {
			continue
		}
		if a.Own == "limited" {
			claimed++
		}
		// A withheld type leaves the printed ones a part of OPA's list.
		ok := a.Verdict == "limited" && c.field == a.Field && !slices.ContainsFunc(c.types, func(n string) bool { return !slices.Contains(a.Types, n) })
		if ok && c.withheld == "" {
			ok = slices.Equal(c.types, a.Types)
		}
		if !ok {
			t.Errorf("%s:%d: claimed %+v, OPA says %+v", a.File, a.Line, *c, a)
		}
	}
	for file, extra := range files {
		for line := range extra {
			t.Errorf("%s:%d: facts for a rule OPA does not show", file, line)
		}
	}
	if len(files) == 0 || claimed*floorLimited < floorClaimed*limited || claimed == 0 {
		t.Errorf("claimed %d of %d limited rules, the floor is %d of %d", claimed, limited, floorClaimed, floorLimited)
	}
}
