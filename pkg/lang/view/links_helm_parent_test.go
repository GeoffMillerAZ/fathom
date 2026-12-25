package view_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func helmReadLinks(t *testing.T, files map[string]string) []string {
	t.Helper()
	rd, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	var input []view.FileResult
	for path, src := range files {
		res, err := rd.Extract(context.Background(), lang.File{Path: path, Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		file := view.FileResult{Path: path, Result: res}
		if view.NeedsSource(path) {
			file.Src = []byte(src)
		}
		input = append(input, file)
	}
	var rows []string
	for _, link := range view.Links(input) {
		if link.Family != "helm-values" {
			continue
		}
		to := link.Reason
		if link.To != nil {
			to = link.To.Path + " " + link.To.Key
		}
		rows = append(rows, link.From.Path+":"+strconv.Itoa(link.Line)+" "+link.From.Key+" "+link.Status+" "+to)
	}
	slices.Sort(rows)
	return rows
}

func helmFixture(t *testing.T) map[string]string {
	t.Helper()
	root := os.DirFS("testdata/helmsub")
	files := map[string]string{}
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		src, err := fs.ReadFile(root, path)
		files[path] = string(src)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// Every value Helm hands a subchart template has a candidate row at the file and
// key Helm takes it from. the recording is written by
// calibration/oracles/lang-library/lp2-88/ from Helm's own loader and coalescing.
func TestHelmSubchartValuesAgreeWithHelm(t *testing.T) {
	data, err := os.ReadFile("../../../calibration/oracles/lang-library/lp2-88/fixture-subvalues.json")
	if err != nil {
		t.Fatal(err)
	}
	var native []struct{ Chart, Key, File, Source string }
	if err := json.Unmarshal(data, &native); err != nil {
		t.Fatal(err)
	}
	dirs := map[string]string{"primary": "database", "replica": "database", "web": "web"}
	rows := helmReadLinks(t, helmFixture(t))
	graded := 0
	for _, value := range native {
		from := "charts/" + dirs[value.Chart] + "/templates/s.yaml:"
		want := " values." + value.Key + " candidate " + value.File + " values." + value.Source
		if !slices.ContainsFunc(rows, func(row string) bool { return strings.HasPrefix(row, from) && strings.HasSuffix(row, want) }) {
			t.Errorf("%s reads %s from %s %s: no such row", value.Chart, value.Key, value.File, value.Source)
		}
		graded++
	}
	if graded < 8 {
		t.Fatalf("graded %d reads", graded)
	}
}

// A key nothing declares stays unknown, a parent's override is listed beside the
// default, and a parent values file that was not read is unknown.
func TestHelmSubchartValuesRows(t *testing.T) {
	files := map[string]string{
		"Chart.yaml":            "apiVersion: v2\nname: shop\nversion: 0.1.0\n",
		"values.yaml":           "db: {port: 1}\n",
		"charts/db/Chart.yaml":  "apiVersion: v2\nname: db\nversion: 0.1.0\n",
		"charts/db/values.yaml": "port: 2\n",
		"charts/db/templates/s": "{{ .Values.port }}\n{{ .Values.gone }}",
	}
	want := []string{
		"charts/db/templates/s:1 values.port candidate charts/db/values.yaml values.port",
		"charts/db/templates/s:1 values.port candidate values.yaml values.db.port",
		"charts/db/templates/s:2 values.gone unknown key-not-declared",
	}
	if got := helmReadLinks(t, files); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	files["values.yaml"] = "db: {port: 1\n"
	want = []string{
		"charts/db/templates/s:1 values.port candidate charts/db/values.yaml values.port",
		"charts/db/templates/s:1 values.port unknown unreadable",
		"charts/db/templates/s:2 values.gone unknown key-not-declared",
		"charts/db/templates/s:2 values.gone unknown unreadable",
	}
	if got := helmReadLinks(t, files); !slices.Equal(got, want) {
		t.Errorf("unreadable parent: got %q", got)
	}
}
