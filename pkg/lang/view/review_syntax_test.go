package view

import (
	"slices"
	"testing"
)

// TestReviewSyntaxAdmittedIsPinned pins the dialects E3 decides (N43e-D2). A
// dialect whose check later reads proven does not enter by itself: changing
// this list fails the gate until a ruling names the dialect.
func TestReviewSyntaxAdmittedIsPinned(t *testing.T) {
	if got, want := ReviewSyntaxAdmitted(), []string{"go", "javascript"}; !slices.Equal(got, want) {
		t.Fatalf("E3 admitted dialects %v, want %v (a change needs a ruling with its own N43e-B1 reading)", got, want)
	}
}

func syntaxRead(dialect, state string, count int) *ReviewRead {
	return &ReviewRead{Source: []byte("x"),
		Check: &ReviewCheck{Dialect: dialect, CheckState: state, Checked: state != "ceiling" && state != "unobserved", Count: count}}
}

func syntaxChanged(path string, oldRead, newRead *ReviewRead) ReviewInput {
	return ReviewInput{
		Delta: DeltaResult{Complete: true, Entries: []DeltaEntry{{Path: path, Status: DeltaChanged,
			Old: &FileIdentity{Kind: "file", SHA256: "o"}, New: &FileIdentity{Kind: "file", SHA256: "n"}}},
			oldContent: map[string]bool{"o": true}},
		Files: []ReviewFile{{Path: path, Old: oldRead, New: newRead}},
	}
}

func syntaxAdded(path, sha string, oldContent map[string]bool, hidden bool, newRead *ReviewRead) ReviewInput {
	return ReviewInput{
		Delta: DeltaResult{Complete: true, Entries: []DeltaEntry{{Path: path, Status: DeltaAdded,
			New: &FileIdentity{Kind: "file", SHA256: sha}}}, oldContent: oldContent, oldHidden: hidden},
		Files: []ReviewFile{{Path: path, New: newRead}},
	}
}

// TestReviewSyntaxCases reads each branch of N43e-D4 and D5 on the view alone.
func TestReviewSyntaxCases(t *testing.T) {
	incomplete := syntaxRead("javascript", "proven", 0)
	incomplete.Check.Incomplete = true
	incompleteDirtyJS := syntaxRead("javascript", "proven", 2)
	incompleteDirtyJS.Check.Incomplete = true
	goDirty := syntaxRead("go", "proven", 3)
	goDirty.Check.Incomplete = true // the reader marks every Go file with a parser error incomplete
	goIncompleteClean := syntaxRead("go", "proven", 0)
	goIncompleteClean.Check.Incomplete = true
	goDirtyFailed := syntaxRead("go", "proven", 3)
	goDirtyFailed.Check.Incomplete = true
	goDirtyFailed.CheckFailure = ReviewSecondReadingFailed
	goDirtyAbandoned := syntaxRead("go", "proven", 3)
	goDirtyAbandoned.Check.Incomplete = true
	goDirtyAbandoned.CheckFailure = ReviewSecondReadingAbandoned
	failed := syntaxRead("javascript", "proven", 0)
	failed.CheckFailure = ReviewSecondReadingAbandoned
	unread := &ReviewRead{Err: "byte-limit"}
	cases := []struct {
		name string
		in   ReviewInput
		want []ReviewSyntaxEntry
	}{
		{"changed clean to dirty", syntaxChanged("a.js", syntaxRead("javascript", "proven", 0), syntaxRead("javascript", "proven", 2)),
			[]ReviewSyntaxEntry{{Path: "a.js", Dialect: "javascript", Case: ReviewSyntaxChanged, SyntaxErrorCount: 2}}},
		{"go changed clean to dirty, dirty side incomplete", syntaxChanged("a.go", syntaxRead("go", "proven", 0), goDirty),
			[]ReviewSyntaxEntry{{Path: "a.go", Dialect: "go", Case: ReviewSyntaxChanged, SyntaxErrorCount: 3}}},
		{"go old incomplete and counting zero", syntaxChanged("a.go", goIncompleteClean, goDirty), nil},
		{"go new second reading failed", syntaxChanged("a.go", syntaxRead("go", "proven", 0), goDirtyFailed), nil},
		{"go new second reading abandoned", syntaxChanged("a.go", syntaxRead("go", "proven", 0), goDirtyAbandoned), nil},
		{"go added dirty", syntaxAdded("b.go", "n", map[string]bool{}, false, goDirty),
			[]ReviewSyntaxEntry{{Path: "b.go", Dialect: "go", Case: ReviewSyntaxAdded, SyntaxErrorCount: 3}}},
		{"javascript new incomplete though counting", syntaxChanged("a.js", syntaxRead("javascript", "proven", 0), incompleteDirtyJS), nil},
		{"python not admitted", syntaxChanged("a.py", syntaxRead("python", "proven", 0), syntaxRead("python", "proven", 2)), nil},
		{"python added not admitted", syntaxAdded("b.py", "n", map[string]bool{}, false, syntaxRead("python", "proven", 1)), nil},
		{"dirty to clean", syntaxChanged("a.js", syntaxRead("javascript", "proven", 1), syntaxRead("javascript", "proven", 0)), nil},
		{"dirty to dirty", syntaxChanged("a.js", syntaxRead("javascript", "proven", 1), syntaxRead("javascript", "proven", 3)), nil},
		{"go dirty to dirty", syntaxChanged("a.go", goDirty, goDirty), nil},
		{"clean to clean", syntaxChanged("a.js", syntaxRead("javascript", "proven", 0), syntaxRead("javascript", "proven", 0)), nil},
		{"old incomplete", syntaxChanged("a.js", incomplete, syntaxRead("javascript", "proven", 1)), nil},
		{"old unobserved", syntaxChanged("a.js", syntaxRead("javascript", "unobserved", 0), syntaxRead("javascript", "proven", 1)), nil},
		{"new unobserved", syntaxChanged("a.js", syntaxRead("javascript", "proven", 0), syntaxRead("javascript", "unobserved", 0)), nil},
		{"old second reading failed", syntaxChanged("a.js", failed, syntaxRead("javascript", "proven", 1)), nil},
		{"old unread", syntaxChanged("a.js", unread, syntaxRead("javascript", "proven", 1)), nil},
		{"java not admitted", syntaxChanged("A.java", syntaxRead("java", "partial", 0), syntaxRead("java", "partial", 1)), nil},
		{"java proven still not admitted", syntaxChanged("A.java", syntaxRead("java", "proven", 0), syntaxRead("java", "proven", 1)), nil},
		{"typescript withheld", syntaxChanged("a.ts", syntaxRead("typescript", "ceiling", 0), syntaxRead("typescript", "ceiling", 4)), nil},
		{"dialect differs, both admitted", syntaxChanged("tool", syntaxRead("go", "proven", 0), syntaxRead("javascript", "proven", 1)), nil},
		{"added dirty, bytes new", syntaxAdded("b.js", "n", map[string]bool{"o": true}, false, syntaxRead("javascript", "proven", 1)),
			[]ReviewSyntaxEntry{{Path: "b.js", Dialect: "javascript", Case: ReviewSyntaxAdded, SyntaxErrorCount: 1}}},
		{"added dirty, bytes in old tree", syntaxAdded("b.js", "o", map[string]bool{"o": true}, false, syntaxRead("javascript", "proven", 1)), nil},
		{"added dirty, old tree not read whole", syntaxAdded("b.js", "n", map[string]bool{"o": true}, true, syntaxRead("javascript", "proven", 1)), nil},
		{"added dirty, no old tree evidence", syntaxAdded("b.js", "n", nil, false, syntaxRead("javascript", "proven", 1)), nil},
		{"added clean", syntaxAdded("b.js", "n", map[string]bool{}, false, syntaxRead("javascript", "proven", 0)), nil},
		{"removed", ReviewInput{Delta: DeltaResult{Entries: []DeltaEntry{{Path: "a.js", Status: DeltaRemoved,
			Old: &FileIdentity{Kind: "file", SHA256: "o"}}}, oldContent: map[string]bool{"o": true}},
			Files: []ReviewFile{{Path: "a.js", Old: syntaxRead("javascript", "proven", 1)}}}, nil},
		{"moved", ReviewInput{Delta: DeltaResult{Moves: []DeltaMove{{From: "a.js", To: "b.js", Identity: FileIdentity{Kind: "file", SHA256: "m"}}},
			oldContent: map[string]bool{"m": true}},
			Moved: []ReviewMoveFile{{From: "a.js", To: "b.js", Old: syntaxRead("javascript", "proven", 1), New: syntaxRead("javascript", "proven", 1)}}}, nil},
	}
	for _, c := range cases {
		got := ReviewSyntax(c.in)
		if c.want == nil {
			c.want = []ReviewSyntaxEntry{}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: E3 %+v, want %+v", c.name, got, c.want)
		}
		doc := Review(c.in)
		wantProp := ReviewUnknown
		if len(c.want) != 0 {
			wantProp = ReviewYes
		}
		if !slices.Equal(doc.Syntax, c.want) || doc.Properties.NewSyntaxError != wantProp {
			t.Errorf("%s: doc syntax %+v new_syntax_error %q, want %+v and %q", c.name, doc.Syntax, doc.Properties.NewSyntaxError, c.want, wantProp)
		}
	}
}

// TestReviewSyntaxSortedAndFailures: E3 is sorted by path bytes, and a second
// reading that did not finish is a header failure with source syntax.
func TestReviewSyntaxSortedAndFailures(t *testing.T) {
	failed := syntaxRead("javascript", "proven", 1)
	failed.CheckFailure = ReviewSecondReadingFailed
	in := ReviewInput{
		Delta: DeltaResult{Complete: true, oldContent: map[string]bool{}, Entries: []DeltaEntry{
			{Path: "Z.js", Status: DeltaAdded, New: &FileIdentity{Kind: "file", SHA256: "1"}},
			{Path: "a.js", Status: DeltaAdded, New: &FileIdentity{Kind: "file", SHA256: "2"}},
			{Path: "b.js", Status: DeltaAdded, New: &FileIdentity{Kind: "file", SHA256: "3"}},
		}},
		Files: []ReviewFile{{Path: "a.js", New: syntaxRead("javascript", "proven", 1)}, {Path: "Z.js", New: syntaxRead("javascript", "proven", 2)},
			{Path: "b.js", New: failed}},
	}
	doc := Review(in)
	if len(doc.Syntax) != 2 || doc.Syntax[0].Path != "Z.js" || doc.Syntax[1].Path != "a.js" {
		t.Fatalf("E3 %+v, want Z.js then a.js by path bytes and no b.js", doc.Syntax)
	}
	want := ReviewFailure{Source: ReviewSourceSyntax, Side: "new", Path: "b.js", Reason: ReviewSecondReadingFailed}
	if !slices.Contains(doc.Header.Failures, want) {
		t.Fatalf("failures %+v, want %+v", doc.Header.Failures, want)
	}
	if doc.Properties.NewSyntaxError != ReviewYes {
		t.Fatalf("new_syntax_error %q, want yes", doc.Properties.NewSyntaxError)
	}
	if empty := Review(ReviewInput{}); empty.Syntax == nil || len(empty.Syntax) != 0 || empty.Properties.NewSyntaxError != ReviewUnknown {
		t.Fatalf("an empty review: syntax %#v new_syntax_error %q, want [] and unknown", empty.Syntax, empty.Properties.NewSyntaxError)
	}
}
