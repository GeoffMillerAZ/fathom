package extractor

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

const matchOracle = "../../calibration/oracles/lang-library/lp2-43/"

// recordedMatch is one rule or constraint as the grader recorded it: the
// objects it asked the native engine about and those the engine matched.
type recordedMatch struct {
	Policy, Unit      string
	Computed, Objects []string
	Engines           []string
}

// replayPredict reads the facts alone: does a CREATE of the object match? An
// object is "group/version/Kind namespace/name".
func replayPredict(dialect string, f map[string][]string, object string) bool {
	gvk, at, _ := strings.Cut(object, " ")
	p := strings.Split(gvk, "/")
	group, version, kind := p[0], p[1], p[2]
	namespace, name, _ := strings.Cut(at, "/")
	in := func(key, v string) bool { return f[key] == nil || slices.Contains(f[key], v) }
	written := func(s string) bool {
		w := strings.Split(s, "/")
		switch {
		case dialect == "gatekeeper":
			return w[0] == group && w[1] == kind
		case len(w) == 3:
			return w[0] == group && w[1] == version && w[2] == kind
		case len(w) == 2:
			return w[0] == version && w[1] == kind
		}
		return s == kind
	}
	if f["match.kinds"] != nil && !slices.ContainsFunc(f["match.kinds"], written) {
		return false
	}
	if s := f["match.scope"]; s != nil && (s[0] == "Namespaced") != (namespace != "") {
		return false
	}
	// Gatekeeper's namespaces leave cluster-scoped objects alone.
	if !(dialect == "gatekeeper" && namespace == "") && !in("match.namespaces", namespace) {
		return false
	}
	return in("match.names", name) && in("match.operations", "CREATE") && in("match.api_groups", group) &&
		in("match.api_versions", version) && in("match.resources", strings.ToLower(kind)+"s")
}

// TestMatchTargetsAgreeWithEngines replays the recorded answers of Gatekeeper's
// Matches and the Kyverno CLI on the hand-written fixtures of the LP2-43
// grader, offline.
func TestMatchTargetsAgreeWithEngines(t *testing.T) {
	b, err := os.ReadFile(matchOracle + "answers.json")
	if err != nil {
		t.Fatal(err)
	}
	var recorded []recordedMatch
	if err := json.Unmarshal(b, &recorded); err != nil {
		t.Fatal(err)
	}
	facts := map[string]map[string][]string{} // policy and unit -> key -> values
	for _, dialect := range []string{"gatekeeper", "kyverno"} {
		src, err := os.ReadFile(matchOracle + "fixtures/" + dialect + ".yaml")
		if err != nil {
			t.Fatal(err)
		}
		x, err := NewDocDialectExtractor(dialect)
		if err != nil {
			t.Fatal(err)
		}
		line := 1
		for _, doc := range strings.Split(string(src), "\n---\n") {
			res, err := x.ExtractDoc("s", "p.yaml", []byte(doc))
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range res.Nodes {
				unit := ""
				if n.Kind == "KyvernoRule" {
					unit = n.Name
				}
				f := map[string][]string{}
				for _, fact := range res.Facts {
					if fact.Entity == n.Name {
						f[fact.Key] = append(f[fact.Key], fact.Value)
					}
				}
				// A policy of rules holds no match of its own.
				if len(f) > 0 {
					facts[fmt.Sprintf("fixtures/%s.yaml:%d %s", dialect, line, unit)] = f
				}
			}
			line += strings.Count(doc, "\n") + 1
		}
	}
	if len(recorded) != len(facts) || len(recorded) == 0 {
		t.Fatalf("recorded %d units, the fixtures declare %d", len(recorded), len(facts))
	}
	for _, r := range recorded {
		id := r.Policy + " " + r.Unit
		f := facts[id]
		if f == nil || f["match.computed"] != nil || r.Computed != nil || len(r.Engines) == 0 {
			t.Errorf("%s: want facts with no computed match and a recorded answer, got %q", id, f)
			continue
		}
		dialect := "kyverno"
		if strings.HasPrefix(r.Policy, "fixtures/gatekeeper") {
			dialect = "gatekeeper"
		}
		for _, o := range r.Objects {
			if got, want := replayPredict(dialect, f, o), slices.Contains(r.Engines, o); got != want {
				t.Errorf("%s: %s: facts match %v, the engine %v", id, o, got, want)
			}
		}
	}
}
