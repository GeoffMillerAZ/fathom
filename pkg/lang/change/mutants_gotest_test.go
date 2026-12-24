package change_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

func goMutantRows(t *testing.T, path, src string) (rows, unknown []string) {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	listed, err := change.ListMutants(context.Background(), reader, lang.File{Path: path, Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range listed.Mutants {
		row := fmt.Sprintf("%d %s %s", m.Line, m.Operator, m.Refused)
		if m.Edit != nil {
			row = fmt.Sprintf("%d %s %q>%q %s", m.Line, m.Operator, src[m.Edit.Start:m.Edit.End], m.Edit.Replacement, m.Expect[0].Change)
		}
		rows = append(rows, row)
	}
	return rows, listed.Unknown
}

func TestListGoTestMutants(t *testing.T) {
	const src = `package p

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestA(x *testing.T) {
	x.Run("s", func(t *testing.T) {
		t.Errorf("%d", 1)
		x.Fail()
	})
	check := func() { x.FailNow() }
	check()
	args := []any{1}
	x.Fatal(args...)
	assert.True(x, true)
	a := assert.New(x)
	a.True(true)
	{
		x := fake{}
		x.Error("no")
	}
	other.Fatalf("no")
	_ = err.Error()
}

func TestB(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	t.Fatal("x")
}

func TestC(_ *testing.T) {}

func helper(t *testing.T) { t.Fatal("outside a test") }
`
	rows, unknown := goMutantRows(t, "a_test.go", src)
	want := []string{
		`9 add-skip "">"x.Skip();" skipped`,
		`10 add-skip "">"t.Skip();" skipped`,
		`11 drop-assertion "t.Errorf">"func(...interface{}) {}" weakened`,
		`12 drop-assertion "x.Fail">"func(...interface{}) {}" weakened`,
		`14 drop-assertion "x.FailNow">"func(...interface{}) {}" weakened`,
		`17 drop-assertion spread-call`,
		`18 drop-assertion assertion-library`,
		`20 drop-assertion assertion-library`,
		`23 drop-assertion shadowed-receiver`,
		`25 drop-assertion not-the-tests-testing-t`,
		`29 add-skip test-already-skips`,
		`33 drop-assertion "t.Fatal">"func(...interface{}) {}" weakened`,
		`36 add-skip unnamed-testing-parameter`,
	}
	if !slices.Equal(rows, want) || len(unknown) != 0 {
		t.Errorf("rows:\n%s\nunknown %v", strings.Join(rows, "\n"), unknown)
	}
}

func TestListGoTestMutantsLibraries(t *testing.T) {
	const src = `package p

import (
	"testing"

	qt "github.com/frankban/quicktest"
	a "github.com/stretchr/testify/assert"
)

func TestA(t *testing.T) {
	a.Equal(t, 1, 2)
	c := qt.New(t)
	c.Assert(1, qt.Equals, 2)
	c.Run("s", func(q *qt.C) { q.Check(1, qt.Equals, 2) })
	var v = a.New(t)
	v.True(false)
	a.New(t).True(false)
}
`
	rows, unknown := goMutantRows(t, "a_test.go", src)
	want := []string{
		`10 add-skip "">"t.Skip();" skipped`,
		`11 drop-assertion assertion-library`,
		`13 drop-assertion assertion-library`,
		`14 drop-assertion assertion-library`,
		`16 drop-assertion assertion-library`,
		`17 drop-assertion assertion-library`,
	}
	if !slices.Equal(rows, want) || len(unknown) != 0 {
		t.Errorf("rows:\n%s\nunknown %v", strings.Join(rows, "\n"), unknown)
	}
}

func TestListGoTestMutantsUnknown(t *testing.T) {
	const helper = "package p\nimport (\"testing\"; \"example.com/check\")\nfunc TestA(t *testing.T) { check.Same(t, 1, 2) }"
	if _, unknown := goMutantRows(t, "a_test.go", helper); !slices.Equal(unknown, []string{"imported-helper-not-read"}) {
		t.Errorf("unread helper: unknown %v", unknown)
	}
	for _, c := range []struct{ path, src, unknown string }{
		{"a_test.go", "package p\nfunc (", "parse-failed"},
		{"a_test.go", "package p\nimport \"testing\"\nfunc FuzzA(f *testing.F) {}", "fuzz-target-not-listed"},
		{"a_test.go", "package p\nfunc (s *S) TestA() {}", "suite-method-not-listed"},
		{"a_test.go", "package p\nimport . \"github.com/onsi/gomega\"", "dot-imported-assertions"},
		{"a.go", "package p", "not-a-workflow-or-dockerfile"},
	} {
		if rows, unknown := goMutantRows(t, c.path, c.src); len(rows) != 0 || !slices.Equal(unknown, []string{c.unknown}) {
			t.Errorf("%s %q: rows %v unknown %v", c.path, c.src, rows, unknown)
		}
	}
}
