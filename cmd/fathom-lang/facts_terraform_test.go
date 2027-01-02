package main

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestFactsTerraformCohorts(t *testing.T) {
	for _, test := range []struct{ constraint, want string }{
		{"1.2.9", "proven"}, {"1.3.10", "proven"}, {"1.4.7", "proven"}, {"1.8.5", "proven"}, {"1.9.8", "proven"},
		{"1.0.11", "version-unmeasured"}, {"1.1.9", "version-unmeasured"}, {"1.5.7", "version-unmeasured"},
		{"1.7.5", "version-unmeasured"}, {"1.10.5", "version-unmeasured"}, {">=1.4.0", "version-unmeasured"},
	} {
		t.Run(test.constraint, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "main.tf", "terraform {\n required_version = \""+test.constraint+"\"\n}\n")
			out, stderr, code := runCmd(t, "facts", "-root", root)
			var report factsReport
			if code != 0 || json.Unmarshal([]byte(out), &report) != nil || len(report.DeclaredVersions) != 1 {
				t.Fatalf("exit %d %s %s", code, stderr, out)
			}
			v := report.DeclaredVersions[0]
			if v.Path != "main.tf" || v.Support != test.want ||
				v.Key != "required_version" || v.Constraint != test.constraint || !slices.Equal(v.Dialects, []string{"terraform"}) {
				t.Fatalf("%q: %+v", test.constraint, v)
			}
		})
	}
}
