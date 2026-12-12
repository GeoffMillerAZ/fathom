package view

import (
	"crypto/sha256"
	"encoding/hex"
	"reflect"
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

// syntaxHash is the delta's identity of some bytes.
func syntaxHash(src []byte) string {
	sum := sha256.Sum256(src)
	return hex.EncodeToString(sum[:])
}

// syntaxWith is a copy of a read whose check read the given bytes.
func syntaxWith(read *ReviewRead, src string) *ReviewRead {
	c := *read
	c.Source = []byte(src)
	return &c
}

// syntaxChanged is a changed file whose reads are of the bytes the delta
// hashed for each side.
func syntaxChanged(path string, oldRead, newRead *ReviewRead) ReviewInput {
	oldRead, newRead = syntaxWith(oldRead, "old"), syntaxWith(newRead, "new")
	return ReviewInput{
		Delta: DeltaResult{Complete: true, Entries: []DeltaEntry{{Path: path, Status: DeltaChanged,
			Old: &FileIdentity{Kind: "file", SHA256: syntaxHash(oldRead.Source)}, New: &FileIdentity{Kind: "file", SHA256: syntaxHash(newRead.Source)}}},
			oldContent: map[string]bool{syntaxHash(oldRead.Source): true}},
		Files: []ReviewFile{{Path: path, Old: oldRead, New: newRead}},
	}
}

// syntaxAdded is an added file whose read is of the bytes named content, and
// an old tree holding the bytes oldContent names.
func syntaxAdded(path, content string, oldContent map[string]bool, hidden bool, newRead *ReviewRead) ReviewInput {
	var held map[string]bool
	if oldContent != nil {
		held = map[string]bool{}
		for c := range oldContent {
			held[syntaxHash([]byte(c))] = true
		}
	}
	newRead = syntaxWith(newRead, content)
	return ReviewInput{
		Delta: DeltaResult{Complete: true, Entries: []DeltaEntry{{Path: path, Status: DeltaAdded,
			New: &FileIdentity{Kind: "file", SHA256: syntaxHash(newRead.Source)}}}, oldContent: held, oldHidden: hidden},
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
	x := syntaxHash([]byte("x"))
	in := ReviewInput{
		Delta: DeltaResult{Complete: true, oldContent: map[string]bool{}, Entries: []DeltaEntry{
			{Path: "Z.js", Status: DeltaAdded, New: &FileIdentity{Kind: "file", SHA256: x}},
			{Path: "a.js", Status: DeltaAdded, New: &FileIdentity{Kind: "file", SHA256: x}},
			{Path: "b.js", Status: DeltaAdded, New: &FileIdentity{Kind: "file", SHA256: x}},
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

// TestReviewSyntaxBindsToDelta (r1 F1): a side counts only when the bytes its
// check read hash to the delta's identity for that side. An added path the
// delta hashed clean and new, read afterwards as the bytes of a broken file the
// old tree holds, would be listed under the stale hash; E3 withholds it,
// reports why in the header, and every other section reads as it would with no
// E3 observation at all.
func TestReviewSyntaxBindsToDelta(t *testing.T) {
	clean, broken := []byte("const a = 1;\n"), []byte("const a = (1;\n")
	dirty := func() *ReviewRead {
		r := syntaxRead("javascript", "proven", 1)
		r.Source = broken
		return r
	}
	cleanRead := func() *ReviewRead {
		r := syntaxRead("javascript", "proven", 0)
		r.Source = clean
		return r
	}
	stale := func(read *ReviewRead) ReviewInput {
		return ReviewInput{
			Delta: DeltaResult{Complete: true, Entries: []DeltaEntry{{Path: "b.js", Status: DeltaAdded,
				New: &FileIdentity{Kind: "file", SHA256: syntaxHash(clean)}}}, oldContent: map[string]bool{syntaxHash(broken): true}},
			Files: []ReviewFile{{Path: "b.js", New: read}},
		}
	}
	staleOld := ReviewInput{
		Delta: DeltaResult{Complete: true, Entries: []DeltaEntry{{Path: "a.js", Status: DeltaChanged,
			Old: &FileIdentity{Kind: "file", SHA256: syntaxHash([]byte("var o = 0;\n"))}, New: &FileIdentity{Kind: "file", SHA256: syntaxHash(broken)}}},
			oldContent: map[string]bool{}},
		Files: []ReviewFile{{Path: "a.js", Old: cleanRead(), New: dirty()}},
	}
	staleNew := ReviewInput{
		Delta: DeltaResult{Complete: true, Entries: []DeltaEntry{{Path: "a.js", Status: DeltaChanged,
			Old: &FileIdentity{Kind: "file", SHA256: syntaxHash(clean)}, New: &FileIdentity{Kind: "file", SHA256: syntaxHash([]byte("const a = 2;\n"))}}},
			oldContent: map[string]bool{}},
		Files: []ReviewFile{{Path: "a.js", Old: cleanRead(), New: dirty()}},
	}
	for _, c := range []struct {
		name string
		in   ReviewInput
		want ReviewFailure
	}{
		{"a stale added snapshot", stale(dirty()), ReviewFailure{Source: ReviewSourceSyntax, Side: "new", Path: "b.js", Reason: ReviewSourceNotDelta}},
		{"a stale old side of a changed file", staleOld, ReviewFailure{Source: ReviewSourceSyntax, Side: "old", Path: "a.js", Reason: ReviewSourceNotDelta}},
		{"a stale new side of a changed file", staleNew, ReviewFailure{Source: ReviewSourceSyntax, Side: "new", Path: "a.js", Reason: ReviewSourceNotDelta}},
	} {
		if got := ReviewSyntax(c.in); len(got) != 0 {
			t.Errorf("%s: E3 %+v, want the side withheld", c.name, got)
		}
		doc := Review(c.in)
		if len(doc.Syntax) != 0 || doc.Properties.NewSyntaxError != ReviewUnknown || !slices.Contains(doc.Header.Failures, c.want) {
			t.Errorf("%s: syntax %+v new_syntax_error %q failures %+v, want none, unknown and %+v", c.name,
				doc.Syntax, doc.Properties.NewSyntaxError, doc.Header.Failures, c.want)
		}
		// The incumbent sections are those of the same input with no E3 observation.
		bare := c.in
		bare.Files = nil
		for _, f := range c.in.Files {
			g := f
			for _, side := range []**ReviewRead{&g.Old, &g.New} {
				if *side != nil {
					r := **side
					r.Check = nil
					*side = &r
				}
			}
			bare.Files = append(bare.Files, g)
		}
		want := Review(bare)
		doc.Header.Failures = slices.DeleteFunc(doc.Header.Failures, func(f ReviewFailure) bool { return f.Source == ReviewSourceSyntax })
		if !reflect.DeepEqual(doc, want) {
			t.Errorf("%s: the withheld E3 side changed another section:\n%+v\nwant\n%+v", c.name, doc, want)
		}
	}
	// The same added snapshot read as the bytes the delta hashed is decided.
	bound := stale(dirty())
	bound.Delta.Entries[0].New.SHA256 = syntaxHash(broken)
	bound.Delta.oldContent = map[string]bool{}
	if got := ReviewSyntax(bound); len(got) != 1 {
		t.Errorf("a bound added side: E3 %+v, want it listed", got)
	}
}
