package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

func TestSkipMismatchAndPrivateAttribution(t *testing.T) {
	read := lang.Result{Dialect: "python"}
	skip := lang.Result{Skipped: "generated"}
	for _, tc := range []struct {
		name, want, issue string
		observed          lang.Result
		err               error
	}{
		{"skip agrees", "generated", "", skip, nil},
		{"unexpected skip", "", "unexpected-product-skip", skip, nil},
		{"predicted skip read", "generated", "predicted-skip-was-read", read, nil},
		{"wrong skip reason", "generated", "wrong-skip-outcome", lang.Result{Skipped: "oversize"}, nil},
		{"incomplete", "", "incomplete-reader-outcome", lang.Result{Dialect: "python", Incomplete: true}, nil},
		{"private error", "", "incomplete-reader-outcome", lang.Result{}, errors.New("must remain private")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := witness{Subject: "control", Path: "fixture.py", Before: side{Src: []byte("x = 1\n"), Skip: tc.want}}
			got := fresh()
			calls := 0
			consume(context.Background(), readerFunc(func(_ context.Context, _ lang.File) (lang.Result, error) {
				calls++
				return tc.observed, tc.err
			}), in, &got)
			if calls != 1 || got.Files != 0 || got.NativeReadRefusals != 0 {
				t.Fatalf("miscounted skipped or incomplete case: %+v, calls=%d", got, calls)
			}
			if tc.issue == "" {
				if len(got.Defects) != 0 || len(got.Problems) != 0 {
					t.Fatalf("skip agreement was graded as a disagreement: %+v", got)
				}
				return
			}
			if len(got.Defects) != 1 || got.Defects[tc.issue] != 1 || len(got.Problems) != 1 ||
				got.Problems[0].Path != "fixture.py" || got.Problems[0].Issue != tc.issue ||
				!strings.HasPrefix(got.Problems[0].Detail, "before") || strings.Contains(got.Problems[0].Detail, "must remain private") {
				t.Fatalf("missing or unbounded private attribution: %+v", got)
			}
		})
	}
}

func TestRejectsContradictorySkippedStatus(t *testing.T) {
	for _, reason := range []string{"generated", "binary", "oversize"} {
		t.Run(reason, func(t *testing.T) {
			in := witness{Path: "fixture.py", Before: side{Src: []byte("x = 1\n"), Skip: reason}}
			valid := lang.Result{Skipped: reason, Language: "py"}
			grade := func(result lang.Result) tally {
				stats := fresh()
				consume(context.Background(), readerFunc(func(_ context.Context, _ lang.File) (lang.Result, error) {
					return result, nil
				}), in, &stats)
				return stats
			}
			if got := grade(valid); len(got.Defects) != 0 || got.SkipBefore[reason] != 1 {
				t.Fatalf("valid skip: %+v", got)
			}
			bad := valid
			bad.Dialect, bad.Level = "python", "L4"
			got := grade(bad)
			if got.Defects["wrong-skip-outcome"] != 1 || len(got.Problems) != 1 ||
				!strings.Contains(got.Problems[0].Detail, "evidence=dialect,level") {
				t.Fatalf("missing contradictory status receipt: %+v", got)
			}
			bad = valid
			bad.Incomplete = true
			got = grade(bad)
			if got.Defects["wrong-skip-outcome"] != 1 || len(got.Problems) != 1 ||
				!strings.Contains(got.Problems[0].Detail, "evidence=incomplete") {
				t.Fatalf("missing incomplete skip receipt: %+v", got)
			}
		})
	}
}

func TestUnexpectedSkipKeepsNativeRefusal(t *testing.T) {
	raw := []byte("def broken(\n")
	in := witness{Subject: "control", Path: "fixture.py", Before: side{Src: raw, Refused: true}}
	reader := readerFunc(func(_ context.Context, _ lang.File) (lang.Result, error) {
		return lang.Result{Skipped: "generated"}, nil
	})
	stats := fresh()
	consume(context.Background(), reader, in, &stats)
	refusal := stats.RefusalsBySubject["control"]
	if stats.NativeReadRefusals != 1 || refusal.Files != 1 || refusal.Before != 1 || refusal.After != 0 ||
		stats.Defects["unexpected-product-skip"] != 1 || len(stats.Problems) != 1 || stats.SkippedRevisions != 0 {
		t.Fatalf("lost refusal or independent skip discrepancy: %+v", stats)
	}
	in.Before.Skip = "generated"
	stats = fresh()
	consume(context.Background(), reader, in, &stats)
	if stats.NativeReadRefusals != 0 || len(stats.Defects) != 0 || stats.SkippedRevisions != 1 {
		t.Fatalf("native skip entered the H4 population: %+v", stats)
	}
}
