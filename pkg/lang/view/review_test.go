package view

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	reviewFlow     = ".github/workflows/ci.yml"
	reviewFlowBody = "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\n"
)

func reviewTestRead(t *testing.T, path, src string) *ReviewRead {
	t.Helper()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	res, err := r.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	read := &ReviewRead{Result: res}
	if res.Skipped == "" {
		read.Source = []byte(src)
	}
	return read
}

func reviewTestID(src string) *FileIdentity {
	sum := sha256.Sum256([]byte(src))
	return &FileIdentity{Kind: "file", SHA256: hex.EncodeToString(sum[:])}
}

// reviewChangedInput is the review input of one changed path.
func reviewChangedInput(path string, oldRead, newRead *ReviewRead) ReviewInput {
	return ReviewInput{OldLabel: "old", NewLabel: "new",
		Delta: DeltaResult{Complete: true, Counts: DeltaCounts{Changed: 1},
			Entries: []DeltaEntry{{Path: path, Status: DeltaChanged, Old: reviewTestID("o"), New: reviewTestID("n")}}},
		Files: []ReviewFile{{Path: path, Old: oldRead, New: newRead}}}
}

// A side the door skipped, could not read, or read Incomplete is not an
// absent side: E7 lists the path as unknown with the side's reason, never an
// added or removed input, and external_inputs stays unknown.
func TestReviewUnreadSideIsNotAbsent(t *testing.T) {
	readable := func() *ReviewRead { return reviewTestRead(t, reviewFlow, reviewFlowBody) }
	incomplete := readable()
	incomplete.Result.Incomplete = true
	for _, c := range []struct {
		name       string
		old, new   *ReviewRead
		side, want string
	}{
		{"old read-deadline", &ReviewRead{Result: lang.Result{Skipped: lang.SkipDeadline}}, readable(), "old", lang.SkipDeadline},
		{"new binary", readable(), &ReviewRead{Result: lang.Result{Skipped: lang.SkipBinary}}, "new", lang.SkipBinary},
		{"new unreadable", readable(), &ReviewRead{Err: "unreadable"}, "new", "unreadable"},
		{"new incomplete", readable(), incomplete, "new", "partial-input"},
	} {
		t.Run(c.name, func(t *testing.T) {
			doc := Review(reviewChangedInput(reviewFlow, c.old, c.new))
			if len(doc.Inputs) != 0 {
				t.Errorf("inputs %+v, want none", doc.Inputs)
			}
			want := []ReviewSectionUnknown{{Path: reviewFlow, Side: c.side, Reason: c.want}}
			if !slices.Equal(doc.InputsUnknown, want) {
				t.Errorf("inputs_unknown %+v, want %+v", doc.InputsUnknown, want)
			}
			if !slices.Equal(doc.ResourcesUnknown, want) {
				t.Errorf("resources_unknown %+v, want %+v", doc.ResourcesUnknown, want)
			}
			if doc.Properties.ExternalInputs != ReviewUnknown {
				t.Errorf("external_inputs %q", doc.Properties.ExternalInputs)
			}
		})
	}
}

// A failed dependency batch is listed in E0 and leaves dependency_edges
// unknown, even where the edges that were read differ.
func TestReviewDepsFailureInHeader(t *testing.T) {
	old := reviewTestRead(t, "a.js", "import x from './x.js'\n")
	new := reviewTestRead(t, "a.js", "import y from './y.js'\n")
	old.Deps = &ReviewDeps{Complete: true, Edges: []ReviewEdge{{Kind: "import", Resolution: "file", To: "x.js"}}}
	new.Deps = &ReviewDeps{Complete: true, Edges: []ReviewEdge{{Kind: "import", Resolution: "file", To: "y.js"}}}
	in := reviewChangedInput("a.js", old, new)
	if Review(in).Properties.DependencyEdges != ReviewNo {
		t.Fatalf("the fixture's edges must differ")
	}
	in.DepsErr = ReviewSides{New: "batch failed"}
	doc := Review(in)
	want := []ReviewFailure{{Source: ReviewSourceDeps, Side: "new", Reason: "batch failed"}}
	if !slices.Equal(doc.Header.Failures, want) || doc.Properties.DependencyEdges != ReviewUnknown {
		t.Fatalf("failures %+v edges %q", doc.Header.Failures, doc.Properties.DependencyEdges)
	}
}

// A failed resource read is listed in E0, its path is unknown in E8 and
// external_inputs stays unknown.
func TestReviewResourceFailureInHeader(t *testing.T) {
	old := reviewTestRead(t, "main.tf", "resource \"a\" \"b\" {\n  x = 1\n}\n")
	new := reviewTestRead(t, "main.tf", "resource \"a\" \"b\" {\n  x = 2\n}\n")
	old.Resources = &ReviewResources{Complete: true, Resources: []ReviewResource{{Tool: "terraform", Mode: "managed", Type: "a", Name: "b", Attrs: map[string]string{"x": "literal"}}}}
	new.Resources = &ReviewResources{Err: "reader failed"}
	doc := Review(reviewChangedInput("main.tf", old, new))
	want := []ReviewFailure{{Source: ReviewSourceResources, Side: "new", Path: "main.tf", Reason: "reader failed"}}
	if !slices.Equal(doc.Header.Failures, want) {
		t.Errorf("failures %+v", doc.Header.Failures)
	}
	if len(doc.Resources) != 0 || !slices.Equal(doc.ResourcesUnknown, []ReviewSectionUnknown{{Path: "main.tf", Side: "new", Reason: ReviewResourcesFailed}}) {
		t.Errorf("resources %+v unknown %+v", doc.Resources, doc.ResourcesUnknown)
	}
	if doc.Properties.ExternalInputs != ReviewUnknown {
		t.Errorf("external_inputs %q", doc.Properties.ExternalInputs)
	}
}

// reviewMoveInput is the review input of one move and nothing else.
func reviewMoveInput(from, to string, old, new *ReviewRead) ReviewInput {
	id := reviewTestID("same")
	return ReviewInput{OldLabel: "old", NewLabel: "new",
		Delta: DeltaResult{Complete: true, Counts: DeltaCounts{Moved: 1}, Moves: []DeltaMove{{From: from, To: to, Identity: *id}}},
		Moved: []ReviewMoveFile{{From: from, To: to, Old: old, New: new}}}
}

// A move is read on both paths. One whose paths route to different dialects,
// or whose sides carry inputs or symbols, is a change under its path
// identity; any other move leaves symbol_set and external_inputs unknown.
func TestReviewMovesAreRead(t *testing.T) {
	body := "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: some/action@main\n"
	doc := Review(reviewMoveInput("ci/build.yml", ".github/workflows/build.yml",
		reviewTestRead(t, "ci/build.yml", body), reviewTestRead(t, ".github/workflows/build.yml", body)))
	if doc.Properties.ExternalInputs == ReviewYes {
		t.Errorf("a workflow moved into .github/workflows reads external_inputs yes: %+v", doc.Inputs)
	}
	if !slices.ContainsFunc(doc.Inputs, func(r ReviewInputRow) bool { return r.Path == ".github/workflows/build.yml" && r.Status == DeltaAdded }) {
		t.Errorf("the moved workflow's input is not added under its new path: %+v", doc.Inputs)
	}

	src := "package p\n\nfunc A() {}\n"
	doc = Review(reviewMoveInput("gen.go.txt", "gen.go", reviewTestRead(t, "gen.go.txt", src), reviewTestRead(t, "gen.go", src)))
	if doc.Properties.SymbolSet == ReviewYes {
		t.Errorf("gen.go.txt moved to gen.go reads symbol_set yes")
	}
	if !slices.ContainsFunc(doc.Symbols.Files, func(f ReviewSymbolFile) bool { return f.Path == "gen.go" }) {
		t.Errorf("the moved Go file's symbols are not added under its new path: %+v", doc.Symbols)
	}

	src = "package p\n"
	doc = Review(reviewMoveInput("a/p.go", "b/p.go", reviewTestRead(t, "a/p.go", src), reviewTestRead(t, "b/p.go", src)))
	if doc.Properties.SymbolSet != ReviewUnknown || doc.Properties.ExternalInputs != ReviewUnknown {
		t.Errorf("a move that is not a change leaves the properties unknown: %+v", doc.Properties)
	}
}

// Round 3, item 1: a dependency batch that failed on a limit names the limit
// in header.limits_hit, and its failure rows stay as they are.
func TestReviewDepsLimitInLimitsHit(t *testing.T) {
	old := reviewTestRead(t, "a.js", "import x from './x.js'\n")
	new := reviewTestRead(t, "a.js", "import y from './y.js'\n")
	in := reviewChangedInput("a.js", old, new)
	in.DepsErr = ReviewSides{Old: "time-limit", New: "time-limit"}
	doc := Review(in)
	if !slices.Equal(doc.Header.LimitsHit, []string{"time-limit"}) {
		t.Errorf("limits_hit %v, want [time-limit]", doc.Header.LimitsHit)
	}
	want := []ReviewFailure{{Source: ReviewSourceDeps, Side: "new", Reason: "time-limit"},
		{Source: ReviewSourceDeps, Side: "old", Reason: "time-limit"}}
	if !slices.Equal(doc.Header.Failures, want) {
		t.Errorf("failures %+v, want %+v", doc.Header.Failures, want)
	}
	in.DepsErr = ReviewSides{New: "read-failed"}
	if got := Review(in).Header.LimitsHit; len(got) != 0 {
		t.Errorf("a failure that names no limit is in limits_hit: %v", got)
	}
}

// Round 3, item 2: a run whose reads or dependency batch were canceled says
// so in the header.
func TestReviewCanceledInHeader(t *testing.T) {
	readable := func() *ReviewRead { return reviewTestRead(t, reviewFlow, reviewFlowBody) }
	for _, c := range []struct {
		name string
		in   ReviewInput
	}{
		{"read", reviewChangedInput(reviewFlow, readable(), &ReviewRead{Err: ReviewCanceled})},
		{"deps", func() ReviewInput {
			in := reviewChangedInput(reviewFlow, readable(), readable())
			in.DepsErr = ReviewSides{Old: ReviewCanceled}
			return in
		}()},
	} {
		t.Run(c.name, func(t *testing.T) {
			if doc := Review(c.in); !doc.Header.Canceled {
				t.Fatalf("header %+v, want canceled", doc.Header)
			}
		})
	}
	if Review(reviewChangedInput(reviewFlow, readable(), readable())).Header.Canceled {
		t.Fatal("a finished run reads canceled")
	}
}
