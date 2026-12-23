package change_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
)

func listMutants(t *testing.T, path, src string) change.Mutants {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	got, err := change.ListMutants(context.Background(), reader, lang.File{Path: path, Src: []byte(src)})
	if err != nil {
		t.Fatal(err)
	}
	again, err := change.ListMutants(context.Background(), reader, lang.File{Path: path, Src: []byte(src)})
	if err != nil || !reflect.DeepEqual(got, again) {
		t.Fatalf("not equal on rerun: %v", err)
	}
	return got
}

// shape is "operator line old>new" or "operator line refused reason".
func shape(src string, m change.Mutant) string {
	head := m.Operator + " " + strings.Repeat("|", m.Line)
	if m.Edit == nil {
		return head + " refused " + m.Refused
	}
	return head + " " + src[m.Edit.Start:m.Edit.End] + ">" + m.Edit.Replacement
}

func TestListMutants(t *testing.T) {
	sha := strings.Repeat("a", 40)
	digest := "sha256:" + strings.Repeat("b", 64)
	branch := "refs/heads/fathom-mutant"
	for name, c := range map[string]struct {
		path, src string
		want      []string
	}{
		"quoted pin with a version comment and a flow map": {
			".github/workflows/a.yml",
			"on: push\npermissions: {contents: read, issues: 'read'}\njobs:\n  a:\n    runs-on: x\n    steps:\n      - uses: \"o/r@" + sha + "\" # v4\n      - uses: o/r@v4\n",
			[]string{"raise-grant || read>write", "raise-grant || read>write", "pin-to-branch ||||||| " + sha + ">" + branch},
		},
		"expressions are listed and refused": {
			".github/workflows/a.yml",
			"on: push\njobs:\n  a:\n    runs-on: x\n    permissions:\n      contents: ${{ env.P }}\n    steps:\n      - uses: o/r@${{ env.V }}\n",
			[]string{"raise-grant |||||| refused unsupported-permission-grant", "pin-to-branch |||||||| refused expression"},
		},
		"a scope with no write and a value on the next line": {
			".github/workflows/a.yml",
			"on: push\npermissions:\n  models: read\n  contents:\n    read\njobs:\n  a:\n    runs-on: x\n    steps:\n      - run: true\n",
			[]string{"raise-grant ||| refused scope-has-no-write", "raise-grant |||| refused operand-not-on-line"},
		},
		"a read of every scope": {
			".github/workflows/a.yml",
			"on: push\npermissions: read-all\njobs:\n  a:\n    runs-on: x\n    steps:\n      - run: true\n",
			[]string{"raise-grant || refused grant-of-every-scope"},
		},
		"digests": {
			"Dockerfile",
			"ARG BASE=img@" + digest + "\nFROM alpine:3@" + digest + " AS a\nFROM ${BASE}\nFROM a\nFROM ${NOPE}\n",
			[]string{"drop-digest || @" + digest + ">", "drop-digest ||| refused operand-not-on-line", "drop-digest ||||| refused build-arg-value"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := listMutants(t, c.path, c.src)
			var shapes []string
			for _, m := range got.Mutants {
				shapes = append(shapes, shape(c.src, m))
			}
			if !reflect.DeepEqual(shapes, c.want) || len(got.Unknown) != 0 {
				t.Errorf("got %q unknown %v\nwant %q", shapes, got.Unknown, c.want)
			}
		})
	}
	for path, src := range map[string]string{
		".github/workflows/b.yml": "on: push\njobs:\n  a:\n    runs-on: x\n    permissions: &p\n      contents: read\n    steps: []\n  b:\n    runs-on: x\n    permissions: *p\n    steps: []\n",
		"a.py":                    "x = 1\n", ".github/workflows/a.yml": "jobs: [\n",
	} {
		if got := listMutants(t, path, src); len(got.Unknown) == 0 || len(got.Mutants) != 0 {
			t.Errorf("%s: want unknown, got %+v", path, got)
		}
	}
}
