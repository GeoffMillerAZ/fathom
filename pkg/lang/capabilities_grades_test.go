package lang

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	viewGradesPins    = "testdata/view_grades.txt"
	viewGradesReading = "../../docs/bench/readings/library-platform/lp2-160-view-grades.md"
)

var movedGradeRow = regexp.MustCompile(`(?m)^\| ([a-z0-9-]+) \| ([a-z]+) \| ([a-z-]+) \| ([a-z-]+) \|$`)

// LP2-160: a view grades over the facts that apply to its dialect. The first
// pin line names the views. Each other line holds a dialect, its grades before
// and its grades after, one letter per view: p proven, a partial, u unmeasured,
// c ceiling, n not-applicable. Only the cells the reading lists may differ.
func TestViewGradesSkipInapplicableFacts(t *testing.T) {
	facts := []FactCapability{
		{Name: "a", State: "proven"}, {Name: "b", State: "not-applicable"}, {Name: "c", State: "not-applicable"},
	}
	for _, tc := range []struct {
		view CapabilityView
		want string
	}{
		{CapabilityView{Needs: []string{"a", "b"}}, "proven"},
		{CapabilityView{Needs: []string{"b", "c"}}, "not-applicable"},
		{CapabilityView{Needs: []string{"a"}, AnyOf: [][]string{{"b", "c"}}}, "proven"},
		{CapabilityView{Needs: []string{"b"}, AnyOf: [][]string{{"b", "c"}}}, "not-applicable"},
	} {
		if got := viewStateOf(tc.view, facts); got != tc.want {
			t.Errorf("needs %v any-of %v: %s, want %s", tc.view.Needs, tc.view.AnyOf, got, tc.want)
		}
	}

	r, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	pins, err := os.ReadFile(viewGradesPins)
	if err != nil {
		t.Fatal(err)
	}
	var want, moved []string
	lines := strings.Split(strings.TrimSpace(string(pins)), "\n")
	views := strings.Fields(lines[0])[1:]
	states := map[byte]string{'p': "proven", 'a': "partial", 'u': "unmeasured", 'c': "ceiling", 'n': "not-applicable"}
	held := map[string]bool{}
	for _, d := range r.dialects {
		held[d.ID] = true
	}
	for _, d := range r.CapabilityMatrix().Dialects {
		held[d.ID] = true
	}
	for _, line := range lines[1:] {
		f := strings.Fields(line)
		if len(f) != 3 || len(f[1]) != len(views) || len(f[2]) != len(views) {
			t.Fatalf("bad pin %q", line)
		}
		// This test binary links no optional grammar (link_test.go needs
		// that), so give the reader each pinned dialect it lacks with the
		// facts a linked reader takes from the table.
		if !held[f[0]] {
			facts := r.capabilities.Dialects[f[0]]
			if facts == nil {
				t.Fatalf("pinned dialect %s is in no matrix and no table", f[0])
			}
			r.dialects = append(r.dialects, DialectInfo{ID: f[0], Capabilities: facts})
		}
		for i, view := range views {
			before, after := states[f[1][i]], states[f[2][i]]
			if before == "" || after == "" {
				t.Fatalf("bad grade letter in %q", line)
			}
			want = append(want, f[0]+" "+view+" "+after)
			if before != after {
				moved = append(moved, strings.Join([]string{f[0], view, before, after}, " "))
			}
		}
	}
	// The pins hold the grades of the day the rule came in. A later reading may raise a grade, and internal/langcapgen
	// checks that reading. No grade may fall below its pin or go missing.
	rank := map[string]int{"not-applicable": 0, "unmeasured": 0, "ceiling": 1, "partial": 1, "proven": 2}
	now := map[string]string{}
	for _, d := range r.CapabilityMatrix().Dialects {
		for _, v := range d.Views {
			now[d.ID+" "+v.Name] = v.State
		}
	}
	for _, pin := range want {
		cut := strings.LastIndexByte(pin, ' ')
		state, ok := now[pin[:cut]]
		// LP2-248 took links, the source of this ceiling, out of treedelta's needs: the verb never reads it.
		if pin == "helm treedelta ceiling" && state == "unmeasured" {
			continue
		}
		if !ok || rank[state] < rank[pin[cut+1:]] || (state == "not-applicable") != (pin[cut+1:] == "not-applicable") {
			t.Errorf("%s reads %q, under its pin", pin, state)
		}
	}
	reading, err := os.ReadFile(viewGradesReading)
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, m := range movedGradeRow.FindAllStringSubmatch(string(reading), -1) {
		if m[1] != "dialect" {
			listed = append(listed, strings.Join(m[1:], " "))
		}
	}
	if !slices.Equal(listed, moved) {
		t.Errorf("reading lists %d moved grades, pins move %d:\n%s", len(listed), len(moved), strings.Join(moved, "\n"))
	}
}
