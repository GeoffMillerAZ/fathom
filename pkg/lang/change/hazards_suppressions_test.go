package change_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// suppressionRowsOf reads the suppression hazards of path to source pairs. An
// empty source is a side the tree lacks.
func suppressionRowsOf(t *testing.T, files ...[3]string) []string {
	t.Helper()
	reader := hazardReader(t)
	in := view.ReviewInput{Delta: view.DeltaResult{Complete: true}}
	for _, f := range files {
		file := view.ReviewFile{Path: f[0]}
		if f[1] != "" {
			file.Old = hazardRead(t, reader, f[0], []byte(f[1]))
		}
		if f[2] != "" {
			file.New = hazardRead(t, reader, f[0], []byte(f[2]))
		}
		in.Files = append(in.Files, file)
	}
	got := change.ReadHazards(in)
	rows := []string{}
	for _, f := range got.Findings {
		if f.Class == change.SuppressionAdded {
			rows = append(rows, fmt.Sprintf("%s %s %s %d %d %t", f.Path, f.Tool, f.Rule, f.OldLine, f.NewLine, f.Ungraded))
		}
	}
	for _, u := range got.Unknown {
		if u.Class == change.SuppressionAdded {
			rows = append(rows, fmt.Sprintf("unknown %s %s", u.Path, u.Reason))
		}
	}
	return rows
}

func TestAddedSuppressions(t *testing.T) {
	const head = "package p\n\n"
	long := "func a() {\n\tx() //nolint:errcheck\n}\n"
	for _, c := range []struct {
		name  string
		files [][3]string
		want  []string
	}{
		{"one marker three rules", [][3]string{{"a.py", "x = 1\n", "x = 1  # noqa: E1,E2,E3 SECRET\n"}},
			[]string{"a.py noqa E1 0 1 false", "a.py noqa E2 0 1 false", "a.py noqa E3 0 1 false"}},
		{"added file", [][3]string{{"a.go", "", head + long}}, []string{"a.go nolint errcheck 0 4 false"}},
		{"widened", [][3]string{{"a.py", "x = 1  # noqa: E1\n", "x = 1  # noqa\n"}}, []string{"a.py noqa  1 1 false"}},
		{"narrowed", [][3]string{{"a.py", "x = 1  # noqa\n", "x = 1  # noqa: E1\n"}}, []string{}},
		{"edited line in its symbol", [][3]string{{"a.go", head + long, head + "func a() {\n\ty()\n\tz() //nolint:errcheck\n}\n"}}, []string{}},
		{"moved to another file", [][3]string{
			{"a.go", head + long, head},
			{"b.go", head, head + long}}, []string{}},
		{"moved with its symbol, line edited", [][3]string{
			{"a.go", head + long, head},
			{"b.go", head, head + "func a() {\n\ty() //nolint:errcheck\n}\n"}}, []string{}},
		{"declaration renamed under its marker", [][3]string{
			{"a.go", head + "//nolint:unused\nfunc a() {}\n", head + "//nolint:unused\nfunc b() {}\n"}}, []string{}},
		{"another function", [][3]string{
			{"a.go", head + long + "func b() {\n}\n", head + "func a() {\n}\nfunc b() {\n\ty() //nolint:errcheck\n}\n"}},
			[]string{"a.go nolint errcheck 0 6 false"}},
		// Unrelated symbols that share a name hide nothing.
		{"same method name in two classes", [][3]string{
			{"a.py", "class A:\n    def __init__(self):\n        a = 1  # noqa: E1\n", "class A:\n    def __init__(self):\n        a = 1\n"},
			{"b.py", "class B:\n    def __init__(self):\n        b = 2\n", "class B:\n    def __init__(self):\n        b = 2  # noqa: E1\n"}},
			[]string{"b.py noqa E1 0 3 false"}},
		{"same function in two files that both keep it", [][3]string{
			{"a/a.go", head + long, head + "func a() {\n}\n"},
			{"b/a.go", head + "func a() {\n}\n", head + "func a() {\n\ty() //nolint:errcheck\n}\n"}},
			[]string{"b/a.go nolint errcheck 0 4 false"}},
		{"same method name on two types of one file", [][3]string{
			{"a.go", head + "func (x) String() {\n\ta() //nolint:errcheck\n}\nfunc (y) String() {\n}\n",
				head + "func (x) String() {\n}\nfunc (y) String() {\n\tb() //nolint:errcheck\n}\n"}},
			[]string{"a.go nolint errcheck 0 6 false"}},
		{"terraform", [][3]string{{"a.tf", "", "# tfsec:ignore:aws-x\nresource \"a\" \"b\" {}\n"}},
			[]string{"a.tf tfsec-ignore aws-x 0 1 true"}},
		{"new side partial", [][3]string{{"a.go", head, head + "func ( {\n"}}, []string{"unknown a.go incomplete"}},
		{"old side partial", [][3]string{{"a.go", head + "func ( {\n", head}}, []string{"unknown a.go incomplete"}},
	} {
		got := suppressionRowsOf(t, c.files...)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
		if strings.Contains(strings.Join(got, "\n"), "SECRET") {
			t.Errorf("%s: reason text printed", c.name)
		}
	}
}
