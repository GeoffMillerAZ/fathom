package view

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"slices"
	"strconv"
	"strings"
)

// GoTest is one top-level Test function of a Go source file.
type GoTest struct {
	Name string
	Line int
	// Decl is the parsed function, with its doc comment.
	Decl *ast.FuncDecl
	// Assertions counts t.Error, t.Fatal and t.Fail family calls and calls
	// through assert, require, cmp and is.
	Assertions int
	// Skips is true when the body calls a Skip method or testing.Short.
	Skips bool
}

// GoTestFile is what one Go source file holds for test conservation.
type GoTestFile struct {
	Tests []GoTest
	// BuildTag is true when a build constraint comment precedes the package
	// clause.
	BuildTag bool
}

// ReadGoTests parses src as one Go file. path only names it. ok is false when
// src does not parse, so its tests are unread, not absent.
func ReadGoTests(path string, src []byte) (file GoTestFile, ok bool) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, parser.ParseComments)
	if err != nil {
		return GoTestFile{}, false
	}
	for _, group := range f.Comments {
		if group.Pos() >= f.Package {
			continue
		}
		for _, c := range group.List {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			if strings.HasPrefix(text, "go:build") || strings.HasPrefix(text, "+build") {
				file.BuildTag = true
			}
		}
	}
	for _, decl := range f.Decls {
		fn, isFunc := decl.(*ast.FuncDecl)
		if !isFunc || fn.Recv != nil || fn.Body == nil || !strings.HasPrefix(fn.Name.Name, "Test") {
			continue
		}
		test := GoTest{Name: fn.Name.Name, Line: fset.Position(fn.Pos()).Line, Decl: fn}
		test.Assertions, test.Skips = goTestBody(fn.Body)
		file.Tests = append(file.Tests, test)
	}
	return file, true
}

func goTestBody(body *ast.BlockStmt) (assertions int, skips bool) {
	// The testing methods return nothing, so a call whose result is used, such
	// as err.Error or a decoder's Skip, is another method of the same name.
	bare := map[*ast.CallExpr]bool{}
	// helpers are the assertion packages and the values made from them, whose
	// methods do return a result.
	helpers := map[string]bool{"assert": true, "require": true, "cmp": true, "is": true}
	ast.Inspect(body, func(n ast.Node) bool {
		switch stmt := n.(type) {
		case *ast.ExprStmt:
			if call, ok := stmt.X.(*ast.CallExpr); ok {
				bare[call] = true
			}
		case *ast.DeferStmt:
			bare[stmt.Call] = true
		case *ast.GoStmt:
			bare[stmt.Call] = true
		case *ast.AssignStmt:
			if name, made := helperMade(stmt, helpers); made {
				helpers[name] = true
			}
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		name := sel.Sel.Name
		helper := false
		if x, ok := sel.X.(*ast.Ident); ok {
			skips = skips || (x.Name == "testing" && name == "Short")
			helper = helpers[x.Name]
			switch x.Name {
			case "assert", "require", "cmp", "is":
				assertions++
			}
		}
		if (bare[call] || helper) && (strings.HasPrefix(name, "Error") || strings.HasPrefix(name, "Fatal") || strings.HasPrefix(name, "Fail")) {
			assertions++
		}
		skips = skips || (bare[call] && strings.HasPrefix(name, "Skip"))
		return true
	})
	return assertions, skips
}

// helperMade returns the name a statement binds to an assertion helper, as in
// a := assert.New(t).
func helperMade(stmt *ast.AssignStmt, helpers map[string]bool) (string, bool) {
	if len(stmt.Lhs) != 1 || len(stmt.Rhs) != 1 {
		return "", false
	}
	name, named := stmt.Lhs[0].(*ast.Ident)
	call, called := stmt.Rhs[0].(*ast.CallExpr)
	if !named || !called {
		return "", false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "New" {
		return "", false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return name.Name, ok && helpers[pkg.Name]
}

// GoBodyHash is a rename-insensitive SHA-256 of fn's body in src, the file fn
// was parsed from. Identifiers are numbered by first appearance. Literals are
// kept.
func GoBodyHash(src []byte, fn *ast.FuncDecl) string {
	// Positions of a one-file token.FileSet are 1-based offsets.
	start, end := int(fn.Body.Pos())-1, int(fn.Body.End())-1
	if start < 0 || end > len(src) || start > end {
		start, end = 0, 0
	}
	body := src[start:end]
	fset := token.NewFileSet()
	var s scanner.Scanner
	s.Init(fset.AddFile("", fset.Base(), len(body)), body, nil, 0)
	names := map[string]int{}
	var out []byte
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if len(out) > 0 {
			out = append(out, '\x1f')
		}
		switch tok {
		case token.IDENT:
			n, seen := names[lit]
			if !seen {
				n = len(names)
				names[lit] = n
			}
			out = strconv.AppendInt(append(out, "ID"...), int64(n), 10)
		case token.INT, token.FLOAT, token.IMAG, token.CHAR, token.STRING:
			out = append(out, lit...)
		default:
			out = append(out, tok.String()...)
		}
	}
	sum := sha256.Sum256(out)
	return hex.EncodeToString(sum[:])
}

// Reasons a test file is unknown to test conservation, beside a read's own.
const (
	// TestsUnparsed is a side that was read and does not parse as Go.
	TestsUnparsed = "parse-failed"
	// TestsMoveUnread is an old side whose missing test may sit in a new
	// side that was not read.
	TestsMoveUnread = "move-target-unread"
)

// TestSource is one path of a change. A side the tree lacks has a nil source
// and no reason. A side that exists and was not read names why in its Unread
// field. A path that is not a Go file and was not read because it is
// unreadable, a nested repository or an invalid name can be a directory that
// holds tests.
type TestSource struct {
	Path                 string
	Old, New             []byte
	OldUnread, NewUnread string
}

// TestPosition is one test of a change at a position.
type TestPosition struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Name string `json:"name"`
}

// TestMove is a test gone from its file whose body another test of the change
// has, under this or another name.
type TestMove struct {
	Old TestPosition `json:"old"`
	New TestPosition `json:"new"`
}

// TestAssertions is a test kept in its file with fewer assertion calls.
type TestAssertions struct {
	TestPosition
	Before int `json:"before"`
	After  int `json:"after"`
}

// TestConservation is what a change did to the Go tests of the _test.go paths
// given. Positions are in the new tree, except Removed, which is in the old.
// The lists are complete only when Unknown is empty.
type TestConservation struct {
	Removed  []TestPosition         `json:"removed"`
	Renamed  []TestMove             `json:"renamed"`
	Skipped  []TestPosition         `json:"skipped"`
	Weakened []TestAssertions       `json:"weakened"`
	Unknown  []ReviewSectionUnknown `json:"unknown"`
}

type testSide struct {
	src  []byte
	file GoTestFile
}

// ReadTestConservation compares the Go tests of the old and new side of each
// _test.go path. A test is looked for in the same path first. A test gone from
// it is renamed when a test of any new side has the same body, and removed
// otherwise. The search covers only the sources given.
func ReadTestConservation(sources []TestSource) TestConservation {
	out := TestConservation{Removed: []TestPosition{}, Renamed: []TestMove{}, Skipped: []TestPosition{},
		Weakened: []TestAssertions{}, Unknown: []ReviewSectionUnknown{}}
	sources = slices.Clone(sources)
	slices.SortStableFunc(sources, func(a, b TestSource) int { return cmp.Compare(a.Path, b.Path) })

	read := func(path, side string, src []byte, unread string) *testSide {
		if !strings.HasSuffix(path, "_test.go") {
			if !strings.HasSuffix(path, ".go") && (unread == ResidualNestedRepo ||
				unread == ResidualUnreadable || unread == ResidualNameInvalid) {
				out.Unknown = append(out.Unknown, ReviewSectionUnknown{Path: path, Side: side, Reason: unread})
			}
			return nil
		}
		if unread == "" && src == nil {
			return nil
		}
		if unread == "" {
			if file, ok := ReadGoTests(path, src); ok {
				return &testSide{src, file}
			}
			unread = TestsUnparsed
		}
		out.Unknown = append(out.Unknown, ReviewSectionUnknown{Path: path, Side: side, Reason: unread})
		return nil
	}
	olds, news := make([]*testSide, len(sources)), make([]*testSide, len(sources))
	newUnread := false
	for i, s := range sources {
		olds[i] = read(s.Path, "old", s.Old, s.OldUnread)
		before := len(out.Unknown)
		news[i] = read(s.Path, "new", s.New, s.NewUnread)
		newUnread = newUnread || len(out.Unknown) != before
	}

	// The first test of each body hash over the new sides, in path and line
	// order.
	bodies := map[string]TestPosition{}
	for i, side := range news {
		if side == nil {
			continue
		}
		for _, t := range side.file.Tests {
			hash := GoBodyHash(side.src, t.Decl)
			if _, ok := bodies[hash]; !ok {
				bodies[hash] = TestPosition{sources[i].Path, t.Line, t.Name}
			}
		}
	}

	for i, old := range olds {
		// An unread new side of this path says nothing about its old tests.
		if old == nil || (news[i] == nil && (sources[i].New != nil || sources[i].NewUnread != "")) {
			continue
		}
		path, moveUnread := sources[i].Path, false
		for _, was := range old.file.Tests {
			var now *GoTest
			if news[i] != nil {
				if n := slices.IndexFunc(news[i].file.Tests, func(t GoTest) bool { return t.Name == was.Name }); n >= 0 {
					now = &news[i].file.Tests[n]
				}
			}
			if now == nil {
				from := TestPosition{path, was.Line, was.Name}
				switch to, ok := bodies[GoBodyHash(old.src, was.Decl)]; {
				case ok:
					out.Renamed = append(out.Renamed, TestMove{Old: from, New: to})
				case newUnread:
					moveUnread = true
				default:
					out.Removed = append(out.Removed, from)
				}
				continue
			}
			at := TestPosition{path, now.Line, now.Name}
			if (now.Skips && !was.Skips) || (news[i].file.BuildTag && !old.file.BuildTag) {
				out.Skipped = append(out.Skipped, at)
			}
			if now.Assertions < was.Assertions {
				out.Weakened = append(out.Weakened, TestAssertions{at, was.Assertions, now.Assertions})
			}
		}
		if moveUnread {
			out.Unknown = append(out.Unknown, ReviewSectionUnknown{Path: path, Side: "old", Reason: TestsMoveUnread})
		}
	}

	at := func(a, b TestPosition) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Name, b.Name))
	}
	slices.SortFunc(out.Removed, at)
	slices.SortFunc(out.Skipped, at)
	slices.SortFunc(out.Renamed, func(a, b TestMove) int { return at(a.Old, b.Old) })
	slices.SortFunc(out.Weakened, func(a, b TestAssertions) int { return at(a.TestPosition, b.TestPosition) })
	slices.SortFunc(out.Unknown, compareUnknown)
	return out
}

// reviewTests gathers the sources of review's test-conservation section from
// every path of the tree delta: decided, moved and undecided.
func reviewTests(in ReviewInput) TestConservation {
	// side is what was read of a side the tree has.
	side := func(read *ReviewRead) ([]byte, string) {
		switch {
		case read == nil:
			return nil, ReviewUnreadable
		case read.Err != "":
			return nil, read.Err
		case read.Result.Skipped != "":
			return nil, read.Result.Skipped
		case read.Source == nil:
			return nil, ReviewUnreadable
		}
		return read.Source, ""
	}
	files := map[string]ReviewFile{}
	for _, f := range in.Files {
		files[f.Path] = f
	}
	var sources []TestSource
	for _, e := range in.Delta.Entries {
		s := TestSource{Path: e.Path}
		if e.Old != nil {
			s.Old, s.OldUnread = side(files[e.Path].Old)
		}
		if e.New != nil {
			s.New, s.NewUnread = side(files[e.Path].New)
		}
		sources = append(sources, s)
	}
	moved := map[[2]string]ReviewMoveFile{}
	for _, m := range in.Moved {
		moved[[2]string{m.From, m.To}] = m
	}
	for _, m := range in.Delta.Moves {
		read := moved[[2]string{m.From, m.To}]
		from, to := TestSource{Path: m.From}, TestSource{Path: m.To}
		from.Old, from.OldUnread = side(read.Old)
		to.New, to.NewUnread = side(read.New)
		sources = append(sources, from, to)
	}
	unknown := []ReviewSectionUnknown{}
	for _, r := range []struct {
		side string
		root DeltaRoot
	}{{"old", in.Delta.Old}, {"new", in.Delta.New}} {
		// A refused tree has no paths to name, so its row names the root.
		if r.root.Refused != "" {
			unknown = append(unknown, ReviewSectionUnknown{Path: ".", Side: r.side, Reason: r.root.Refused})
		}
		for _, s := range slices.Concat(r.root.Skipped, r.root.Residuals) {
			source := TestSource{Path: s.Path, OldUnread: s.Reason}
			if r.side == "new" {
				source = TestSource{Path: s.Path, NewUnread: s.Reason}
			}
			sources = append(sources, source)
		}
	}
	out := ReadTestConservation(sources)
	out.Unknown = append(out.Unknown, unknown...)
	slices.SortFunc(out.Unknown, compareUnknown)
	out.Unknown = slices.Compact(out.Unknown)
	return out
}

func compareUnknown(a, b ReviewSectionUnknown) int {
	return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Side, b.Side), cmp.Compare(a.Reason, b.Reason))
}
