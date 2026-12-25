package main

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestCapabilitiesDispatch(t *testing.T) {
	invoke := func(args ...string) (int, string, string) {
		var out, errw bytes.Buffer
		code := run(context.Background(), args, strings.NewReader("unused source"), &out, &errw)
		return code, out.String(), errw.String()
	}
	code, first, diagnostic := invoke("capabilities")
	if code != 0 || diagnostic != "" {
		t.Fatalf("capabilities exit %d: %s", code, diagnostic)
	}
	if code, second, _ := invoke("capabilities"); code != 0 || second != first {
		t.Fatal("repeat dispatch changed output")
	}
	type capability struct {
		Name, State, Reason string
		Evidence            []struct{ Path, Test string }
	}
	type dialect struct {
		ID           string
		Readable     bool
		Capabilities []capability
		Views        []struct {
			Name, State string
			Runnable    bool
		}
	}
	var report struct {
		Version  int `json:"schema_version"`
		Facts    []string
		Dialects []dialect
	}
	if err := json.Unmarshal([]byte(first), &report); err != nil {
		t.Fatal(err)
	}
	if report.Version != 1 || len(report.Facts) != 14 || !slices.Contains(report.Facts, "fingerprint") || strings.Contains(first, "unused source") {
		t.Fatalf("unexpected capability document header: %+v", report.Facts)
	}
	ts := slices.IndexFunc(report.Dialects, func(d dialect) bool { return d.ID == "typescript" })
	if ts < 0 || !report.Dialects[ts].Readable {
		t.Fatal("missing TypeScript")
	}
	d := report.Dialects[ts]
	var span, deps, planned, annotate bool
	for _, fact := range d.Capabilities {
		switch fact.Name {
		case "span":
			span = fact.State == "partial" && fact.Reason != "" && len(fact.Evidence) > 0 &&
				fact.Evidence[0].Path == "docs/bench/readings/library-excellence/lp2-143-span.json"
		case "deps":
			deps = fact.State == "partial" && len(fact.Evidence) > 0
		}
	}
	for _, view := range d.Views {
		switch view.Name {
		case "annotate":
			annotate = view.Runnable && view.State == "partial"
		case "pathrefs":
			planned = !view.Runnable && view.State != ""
		}
	}
	goIndex := slices.IndexFunc(report.Dialects, func(d dialect) bool { return d.ID == "go" })
	if goIndex < 0 {
		t.Fatal("missing Go")
	}
	foundFingerprint := slices.ContainsFunc(report.Dialects[goIndex].Capabilities, func(fact capability) bool {
		return fact.Name == "fingerprint" && fact.State == "proven" &&
			slices.ContainsFunc(fact.Evidence, func(evidence struct{ Path, Test string }) bool {
				return evidence.Path == "docs/bench/readings/library-excellence/lx-54-go-holdout2.md"
			})
	})
	if !foundFingerprint {
		t.Fatal("Go fingerprint lacks its proven holdout evidence")
	}
	for _, name := range []string{"annotate", "find", "rows"} {
		i := slices.IndexFunc(report.Dialects[goIndex].Views, func(v struct {
			Name, State string
			Runnable    bool
		}) bool {
			return v.Name == name
		})
		if i < 0 {
			t.Fatalf("missing Go view %s", name)
		}
		v := report.Dialects[goIndex].Views[i]
		if v.State != "proven" || !v.Runnable {
			t.Errorf("Go view %s: state=%s runnable=%t", v.Name, v.State, v.Runnable)
		}
	}
	if !span || !deps || !planned || !annotate {
		t.Fatalf("missing disclosure: span=%t deps=%t planned=%t annotate=%t", span, deps, planned, annotate)
	}
}

func TestCapabilitiesDispatchHelpAndMisuse(t *testing.T) {
	for _, tc := range []struct {
		args []string
		code int
	}{
		{[]string{"help"}, 0},
		{[]string{"capabilities", "-h"}, 0},
		{[]string{"capabilities", "file.go"}, 2},
		{[]string{"capabilities", "-unknown"}, 2},
	} {
		var out, errw bytes.Buffer
		code := run(context.Background(), tc.args, strings.NewReader(""), &out, &errw)
		if code != tc.code {
			t.Errorf("%v exit %d, want %d", tc.args, code, tc.code)
		}
		if tc.code == 0 && !strings.Contains(out.String()+errw.String(), "capabilities") {
			t.Errorf("%v: missing help", tc.args)
		}
		if tc.code == 2 && (out.Len() != 0 || errw.Len() == 0) {
			t.Errorf("%v did not report misuse without JSON", tc.args)
		}
	}
}
