package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestTreeDeltaFactsReportFieldType(t *testing.T) {
	var roots [2]string
	for i, kind := range [2][2]string{{"string", "string"}, {"int64", "integer"}} {
		roots[i] = t.TempDir()
		write(t, roots[i], "a.proto", "syntax = \"proto3\";\nmessage M {\n  "+kind[0]+" id = 1;\n}\n")
		write(t, roots[i], "a.yaml", "openapi: 3.0.0\ncomponents:\n  schemas:\n    A:\n      properties:\n        id: {type: "+kind[1]+"}\n")
	}
	out, stderr, code := runCmd(t, "treedelta", "-facts", roots[0], roots[1])
	var report struct {
		Facts view.FactDelta `json:"facts"`
	}
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err, stderr, code)
	}
	got := []string{}
	for _, c := range report.Facts.Changes {
		got = append(got, c.Path+" "+c.Key+" "+c.Change)
	}
	if strings.Join(got, ",") != "a.proto idl.fieldtype.id changed,a.yaml idl.fieldtype.id changed" {
		t.Fatalf("changes %q", got)
	}
	for _, values := range []bool{false, true} {
		args := []string{"facts", "-root", roots[0]}
		if values {
			args = append(args, "-values")
		}
		out, _, _ := runCmd(t, args...)
		if strings.Contains(out, `"idl.fieldtype.id"`) != values {
			t.Errorf("values %t: %s", values, out)
		}
	}
}
