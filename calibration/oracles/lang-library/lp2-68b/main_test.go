package main

import (
	"encoding/json"
	"os"
	"testing"
)

const fixtures = "../../../../internal/extractor/testdata/regotypes"

// The recorded answers are what this program says about the fixtures today.
func TestAnswersMatchTheRecordedOnes(t *testing.T) {
	want, err := os.ReadFile(fixtures + "/opa.json")
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.MarshalIndent(answers(fixtures), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if string(got)+"\n" != string(want) {
		t.Errorf("answers differ from opa.json:\n%s", got)
	}
}

func TestAgrees(t *testing.T) {
	a := answer{Verdict: "limited", Field: "kind", Types: []string{"Job", "Pod"}}
	for _, c := range []struct {
		claim claim
		want  bool
	}{
		{claim{field: "kind", types: []string{"Pod", "Job"}}, true},
		{claim{field: "kind", types: []string{"Pod"}}, false},
		{claim{field: "kind", types: []string{"Pod"}, withheld: true}, true},
		{claim{field: "kind", types: []string{"Pod", "Secret"}, withheld: true}, false},
		{claim{field: "request.kind.kind", types: []string{"Job", "Pod"}}, false},
	} {
		if got := agrees(&c.claim, a); got != c.want {
			t.Errorf("%+v: got %v", c.claim, got)
		}
	}
}
