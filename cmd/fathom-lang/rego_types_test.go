package main

import (
	"strings"
	"testing"
)

func TestFactsAndExtractCarryRegoTypes(t *testing.T) {
	const root = "../../pkg/lang/testdata/regotypes"
	for _, args := range [][]string{
		{"facts", "-root", root},
		{"extract", "-root", root, "admission.rego"},
	} {
		wire, stderr, code := runCmd(t, args...)
		if code != 0 {
			t.Fatalf("%v: exit %d: %s", args, code, stderr)
		}
		for _, want := range []string{"rego.type.state", "rego.type.name.0", "Deployment", "rego.type.withheld"} {
			if !strings.Contains(string(wire), want) {
				t.Errorf("%v: %q is missing", args, want)
			}
		}
		if strings.Contains(string(wire), "not a kind") {
			t.Errorf("%v: a withheld type is printed", args)
		}
	}
}
