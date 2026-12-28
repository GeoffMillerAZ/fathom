package main

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// flagVerb finds a verb that run dispatches ahead of its switch.
var flagVerb = regexp.MustCompile(`args\[0\] == "([a-z][a-z-]*)"`)

// verbStatementProblems holds the matrix to the verbs the binary dispatches: each verb is one view
// or one entry of the other list, a shipped view is a verb and a planned view is not.
func verbStatementProblems(matrix lang.CapabilityMatrix, dispatched []string) []string {
	var probs, stated []string
	for _, v := range matrix.Views {
		isVerb := slices.Contains(dispatched, v.Name)
		if v.Delivery == "shipped" && !isVerb {
			probs = append(probs, "shipped view is no verb: "+v.Name)
		}
		if v.Delivery == "planned" && isVerb {
			probs = append(probs, "planned view is a verb: "+v.Name)
		}
		stated = append(stated, v.Name)
	}
	var others, reasons []string
	for _, v := range matrix.VerbsWithoutView {
		others = append(others, v.Name)
		reasons = append(reasons, v.Reason)
		if !slices.Contains(dispatched, v.Name) {
			probs = append(probs, "listed name is no verb: "+v.Name)
		}
		if slices.Contains(stated, v.Name) {
			probs = append(probs, "verb stated twice: "+v.Name)
		}
	}
	if !slices.IsSorted(others) || len(slices.Compact(slices.Clone(others))) != len(others) {
		probs = append(probs, "the other list is not sorted and unique")
	}
	if len(slices.Compact(reasons)) != 1 || reasons[0] == "" {
		probs = append(probs, "the other list needs one reason")
	}
	for _, verb := range dispatched {
		if !slices.Contains(stated, verb) && !slices.Contains(others, verb) {
			probs = append(probs, "verb with no statement: "+verb)
		}
	}
	return probs
}

func TestCapabilitiesNamesEveryVerb(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	verbs := dispatchVerbs(string(src))
	for _, m := range flagVerb.FindAllStringSubmatch(string(src), -1) {
		verbs = append(verbs, m[1])
	}
	for _, v := range registeredVerbs() {
		verbs = append(verbs, v.Name)
	}
	slices.Sort(verbs)
	verbs = slices.Compact(verbs)

	out, diagnostic, code := runCmd(t, "capabilities")
	var matrix lang.CapabilityMatrix
	if err := json.Unmarshal([]byte(out), &matrix); code != 0 || err != nil {
		t.Fatalf("exit %d, %v: %s", code, err, diagnostic)
	}
	for _, p := range verbStatementProblems(matrix, verbs) {
		t.Error(p)
	}
	for _, name := range []string{"capabilities", "schema"} {
		if !slices.ContainsFunc(matrix.VerbsWithoutView, func(v lang.CapabilityVerb) bool { return v.Name == name }) {
			t.Errorf("%s is not listed", name)
		}
	}
	for _, v := range matrix.Views {
		want := "shipped"
		if v.Name == "neighbors" || v.Name == "pathrefs" {
			want = "planned"
		}
		if v.Delivery != want {
			t.Errorf("%s delivery = %s, want %s", v.Name, v.Delivery, want)
		}
	}

	planted := func(name string, change func(*lang.CapabilityMatrix, *[]string), want string) {
		m, v := matrix, slices.Clone(verbs)
		m.Views = slices.Clone(m.Views)
		change(&m, &v)
		if got := verbStatementProblems(m, v); !slices.Contains(got, want) {
			t.Errorf("%s: problems = %q, want %q", name, got, want)
		}
	}
	view := func(m *lang.CapabilityMatrix, name, delivery string) {
		i := slices.IndexFunc(m.Views, func(v lang.CapabilityView) bool { return v.Name == name })
		m.Views[i].Delivery = delivery
	}
	planted("new verb", func(_ *lang.CapabilityMatrix, v *[]string) { *v = append(*v, "zz-new") }, "verb with no statement: zz-new")
	planted("shipped non-verb", func(m *lang.CapabilityMatrix, _ *[]string) { view(m, "neighbors", "shipped") }, "shipped view is no verb: neighbors")
	planted("planned verb", func(m *lang.CapabilityMatrix, _ *[]string) { view(m, "treedelta", "planned") }, "planned view is a verb: treedelta")
}
