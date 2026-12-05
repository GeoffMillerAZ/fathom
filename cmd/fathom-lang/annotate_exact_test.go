package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type annotationTestRow struct {
	Path       string       `json:"path"`
	Line       int          `json:"line"`
	Text       string       `json:"text"`
	Status     string       `json:"status"`
	Enclosing  *lang.Symbol `json:"enclosing"`
	Error      string       `json:"error"`
	InputBytes []byte       `json:"input_bytes"`
}

func runAnnotationTest(t *testing.T, root, input string, wantExit int) []annotationTestRow {
	t.Helper()
	var out, err bytes.Buffer
	args := []string{"annotate", "-root", root}
	if code := run(context.Background(), args, strings.NewReader(input), &out, &err); code != wantExit {
		t.Fatalf("annotate exit %d, want %d, stdout %q, stderr %q", code, wantExit, &out, &err)
	}
	if e := validateRows(validator(t, "annotate"), out.String()); e != nil {
		t.Fatal(e)
	}
	var rows []annotationTestRow
	dec := json.NewDecoder(&out)
	for dec.More() {
		var row annotationTestRow
		if e := dec.Decode(&row); e != nil {
			t.Fatal(e)
		}
		rows = append(rows, row)
	}
	return rows
}

func TestLX4bAnnotationWitnessesOnlyOneWrittenSplit(t *testing.T) {
	root := t.TempDir()
	const source = "package sample\nfunc Marked() {}\n"
	const literal = "feature[one]/p#(copy).go"
	const colonPath = "colon:5:leaf.go"
	for _, name := range []string{"a.go", "a.go:2:other.go", literal, colonPath} {
		write(t, root, name, source)
	}
	if err := os.Symlink(root, filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	ambiguous := "a.go:2:other.go:7:exact content"
	invalidBytes := "a.go:2:original \xff payload"
	unresolved := []string{ambiguous, "alias/a.go:2:do not follow", "../a.go:2:outside", "a.go:0:bad line", invalidBytes}
	valid := []string{"a.go:2: hit:7:tail\t", colonPath + ":2", literal + ":2:literal name"}
	rows := runAnnotationTest(t, root, strings.Join(append(valid, unresolved...), "\n"), 1)
	if len(rows) != len(valid)+len(unresolved) {
		t.Fatalf("expected one row per record, got %d", len(rows))
	}
	for i, path := range []string{"a.go", colonPath, literal} {
		row := rows[i]
		if row.Path != path || row.Line != 2 || row.Status != "found" || row.Error != "" ||
			row.Enclosing == nil || row.Enclosing.Name != "Marked" {
			t.Fatalf("record %q did not resolve exactly: %+v", valid[i], row)
		}
	}
	if rows[0].Text != " hit:7:tail\t" || rows[1].Text != "" || rows[2].Text != "literal name" {
		t.Fatalf("changed an authored payload: %+v", rows[:3])
	}
	for i, original := range unresolved {
		row := rows[len(valid)+i]
		authored := row.Text
		if row.InputBytes != nil {
			authored = string(row.InputBytes)
		}
		if row.Status != "unknown" || row.Error == "" || row.Enclosing != nil || authored != original {
			t.Errorf("record %q did not pass through as an explicit unknown: %+v", original, row)
		}
	}
}

func TestLX4bAnnotationMatchesAtForFiniteRepeatedInput(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package sample\n// Marked is documented.\nfunc Marked() {}\n")
	atWire, _, code := runCmd(t, "at", "-root", root, "a.go:3", "a.go:1")
	var at struct {
		Queries []atAnswer `json:"queries"`
	}
	if err := json.Unmarshal([]byte(atWire), &at); err != nil || code != 0 || len(at.Queries) != 2 {
		t.Fatalf("at proof fixture: exit=%d, decode=%v, output=%s", code, err, atWire)
	}
	input := "a.go:3:first\r\na.go:1\r\na.go:3:last"
	rows := runAnnotationTest(t, root, input, 0)
	if len(rows) != 3 || rows[0].Text != "first" || rows[2].Text != "last" {
		t.Fatalf("the finite stream did not preserve record order: %+v", rows)
	}
	if symbol := rows[0].Enclosing; symbol == nil || symbol.DocLine != 2 || symbol.DocEndLine != 2 {
		t.Fatalf("the enclosing symbol did not preserve its doc span: %+v", symbol)
	}
	for i, row := range rows {
		want := at.Queries[i%2]
		if row.Path != want.Path || row.Line != want.Start || row.Status != string(want.Status) ||
			(row.Enclosing == nil) != (want.Enclosing == nil) ||
			row.Enclosing != nil && (row.Enclosing.Key != want.Enclosing.Key || row.Enclosing.Line != want.Enclosing.Line ||
				row.Enclosing.EndLine != want.Enclosing.EndLine || row.Enclosing.Signature != want.Enclosing.Signature ||
				row.Enclosing.DocLine != want.Enclosing.DocLine || row.Enclosing.DocEndLine != want.Enclosing.DocEndLine) {
			t.Errorf("annotate did not reproduce at for record %d: got %+v, want %+v", i, row, want)
		}
	}
}

func TestLX4bAnnotationWithholdsInputInterruptedBeforeEndOfRecord(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package sample\nfunc Marked() {}\n")
	const partial = "a.go:2:partial hit"
	readErr := errors.New("interrupted input")
	in := io.MultiReader(strings.NewReader("a.go:2:complete hit\n"+partial), iotest.ErrReader(readErr))
	var out, stderr bytes.Buffer
	if code := run(context.Background(), []string{"annotate", "-root", root}, in, &out, &stderr); code != 1 {
		t.Fatalf("annotate exit %d, stdout %q, stderr %q", code, &out, &stderr)
	}
	if err := validateRows(validator(t, "annotate"), out.String()); err != nil {
		t.Fatal(err)
	}
	var complete, incomplete annotationTestRow
	dec := json.NewDecoder(&out)
	if err := dec.Decode(&complete); err != nil {
		t.Fatal(err)
	}
	if err := dec.Decode(&incomplete); err != nil {
		t.Fatal(err)
	}
	if complete.Status != "found" || complete.Text != "complete hit" || complete.Enclosing == nil ||
		incomplete.Status != "unknown" || incomplete.Path != "" || incomplete.Line != 0 ||
		incomplete.Text != partial || incomplete.Enclosing != nil || incomplete.Error != "unreadable" {
		t.Fatalf("the partial input cannot establish a hit: complete=%+v partial=%+v", complete, incomplete)
	}
}

func TestLX4bAnnotationAbsolutePathsUseAcquiredRoot(t *testing.T) {
	base := t.TempDir()
	write(t, base, "actual/a.go", "package sample\nfunc Marked() {}\n")
	write(t, base, "actual/nested/regular", "")
	write(t, base, "lexical/regular", "")
	lexical := filepath.Join(base, "lexical")
	actual := filepath.Join(base, "actual")
	link := filepath.Join(lexical, "to-nested")
	if err := os.Symlink(filepath.Join(actual, "nested"), link); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(actual, "a.go"), filepath.Join(lexical, "a.go")); err != nil {
		t.Fatal(err)
	}
	writtenRoot := link + "/.."
	inside := filepath.Join(actual, "a.go") + ":2"
	alias := filepath.Join(lexical, "a.go") + ":2:outside hard link"
	rows := runAnnotationTest(t, writtenRoot, inside+"\n"+alias+"\n", 1)
	if len(rows) != 2 || rows[0].Path != "a.go" || rows[0].Status != "found" ||
		rows[1].Status != "unknown" || rows[1].Error != "unwitnessed-path" || rows[1].Text != alias {
		t.Fatalf("annotation escaped the acquired root or lost an exact hit: %+v", rows)
	}
	self := filepath.Join(actual, "self")
	if err := os.Symlink(".", self); err != nil {
		t.Fatal(err)
	}
	throughRoot := filepath.Join(self, "a.go") + ":2"
	throughSuffix := filepath.Join(self, "self", "a.go") + ":2"
	throughParent := filepath.Join(self, "nested") + "/../a.go:2:written parent"
	rows = runAnnotationTest(t, self, strings.Join([]string{"a.go:2", throughRoot, throughSuffix, alias, throughParent}, "\n"), 1)
	if len(rows) != 5 || rows[0].Status != "found" || rows[1].Status != "found" ||
		rows[0].Path != "a.go" || rows[1].Path != "a.go" ||
		rows[2].Error != "unwitnessed-path" || rows[2].Text != throughSuffix ||
		rows[3].Error != "unwitnessed-path" || rows[3].Text != alias ||
		rows[4].Error != "unwitnessed-path" || rows[4].Text != throughParent {
		t.Fatalf("annotation did not respect the acquired root spelling and suffix: %+v", rows)
	}
}

func TestLX4bAnnotationRefusesWrittenParentTraversal(t *testing.T) {
	root := t.TempDir()
	write(t, root, "fixture.go", "package sample\nfunc Marked() {}\n")
	for name, mode := range map[string]os.FileMode{
		"locked": 0400, "searchable": 0500, "search-only": 0100,
	} {
		dir := filepath.Join(root, name)
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0700) })
		if err := os.Chmod(dir, mode); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"searchable", "search-only"} {
		if _, err := os.Stat(filepath.Join(root, name) + "/../fixture.go"); err != nil {
			t.Fatalf("native traversal through %s: %v", name, err)
		}
	}
	locked := filepath.Join(root, "locked")
	if _, err := os.Stat(locked + "/../fixture.go"); !errors.Is(err, os.ErrPermission) {
		if err == nil {
			t.Skip("the operating system permits unsearchable traversal for this test user")
		}
		t.Fatal(err)
	}
	refused := []string{
		"searchable/../fixture.go:2:searchable parent",
		"search-only/../fixture.go:2:search-only parent",
		"locked/../fixture.go:2:locked parent",
	}
	rows := runAnnotationTest(t, root, "fixture.go:2\n"+strings.Join(refused, "\n"), 1)
	if len(rows) != 1+len(refused) || rows[0].Status != "found" || rows[0].Path != "fixture.go" {
		t.Fatalf("annotation lost the direct hit: %+v", rows)
	}
	for i, input := range refused {
		row := rows[i+1]
		if row.Status != "unknown" || row.Error != "unwitnessed-path" || row.Text != input ||
			row.Path != "" || row.Line != 0 || row.Enclosing != nil {
			t.Errorf("annotation admitted or changed %q: %+v", input, row)
		}
	}
}

func TestLX4bAnnotationGolden(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a.go", "package sample\nfunc Marked() {}\n")
	var out, err bytes.Buffer
	input := "a.go:2:written text\nmissing.go:3:keep this record\n"
	args := []string{"annotate", "-root", root}
	if code := run(context.Background(), args, strings.NewReader(input), &out, &err); code != 1 {
		t.Fatalf("mixed annotation exit %d, stdout %q, stderr %q", code, &out, &err)
	}
	checkGolden(t, "annotate.jsonl", out.Bytes())
}
