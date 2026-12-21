package deps_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func TestNeedsInTreeReplacement(t *testing.T) {
	files := fstest.MapFS{
		"go.mod": {Data: []byte(`module example.com/app

go 1.22

require (
	example.com/lib v0.0.0
	example.com/lib/helper v0.0.0
)

replace example.com/app => .
replace example.com/lib => ./local
replace example.com/lib/helper => ./local/helper
replace example.com/unrelated => example.net/elsewhere v1.0.0
`)},
		"app.go":              {Data: []byte("package app\nimport _ \"example.com/lib/mainpkg\"\n")},
		"local/go.mod":        {Data: []byte("module example.com/lib\ngo 1.22\n")},
		"local/mainpkg/p.go":  {Data: []byte("package mainpkg\nimport _ \"example.com/lib/helper\"\n")},
		"local/helper/go.mod": {Data: []byte("module example.com/lib/helper\ngo 1.22\n")},
		"local/helper/h.go":   {Data: []byte("package helper\nimport _ \"example.com/lib/returned\"\n")},
		"local/returned/r.go": {Data: []byte("package returned\n")},
		"local/unused/u.go":   {Data: []byte("package unused\n")},
	}
	report, err := deps.Needs(context.Background(), files, deps.NeedsOptions{Provider: "local"})
	stopped := slices.ContainsFunc(report.Stoppers, func(s deps.NeedsStopper) bool {
		return s.Cause == deps.NeedsLocalReplacementUnderProvider && s.Raw == "example.com/lib/helper"
	})
	if err != nil || report.Complete || !stopped || !slices.Equal(report.Needed, []string{"local/mainpkg"}) {
		t.Fatalf("needed %v, complete %v, stoppers %+v, error %v", report.Needed, report.Complete, report.Stoppers, err)
	}
	if _, err := deps.Needs(context.Background(), files, deps.NeedsOptions{Provider: "local/mainpkg"}); !errors.Is(err, deps.ErrNeedsInput) {
		t.Fatalf("partial replacement provider got %v", err)
	}
	helper, err := deps.Needs(context.Background(), files, deps.NeedsOptions{Provider: "local/helper"})
	if err != nil || !helper.Complete || !slices.Equal(helper.Needed, []string{"local/helper"}) {
		t.Fatalf("nested provider: needed %v, stoppers %+v, error %v", helper.Needed, helper.Stoppers, err)
	}
}
