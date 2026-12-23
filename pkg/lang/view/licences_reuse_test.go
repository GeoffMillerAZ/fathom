package view_test

import (
	"context"
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// compareWithReuse requires every file reuse listed to state the same set of
// expressions. A native value that does not parse or names an unlisted id is
// the set member "custom" on both sides.
func compareWithReuse(t *testing.T, name string, got view.LicenceTreeResult, native map[string][]string) map[string]view.LicenceFile {
	t.Helper()
	files := map[string]view.LicenceFile{}
	for _, file := range got.Files {
		files[file.Path] = file
	}
	differ := 0
	for _, path := range slices.Sorted(maps.Keys(native)) {
		file, ok := files[path]
		if ok && file.State == view.LicenceUnknown {
			continue // Counted against the unknown bound, never as an answer.
		}
		want, have := map[string]bool{}, map[string]bool{}
		for _, value := range native[path] {
			expression := view.ReadLicenceValue(strings.TrimLeft(value, " \t"))
			if expression == "" {
				expression = "custom"
			}
			want[expression] = true
		}
		for _, e := range file.Expressions {
			if e.State == view.LicenceCustom {
				have["custom"] = true
			} else {
				have[e.Expression] = true
			}
		}
		if ok && maps.Equal(want, have) {
			continue
		}
		if differ++; differ <= 20 {
			t.Errorf("%s: %s: read %v, reuse %v", name, path,
				slices.Sorted(maps.Keys(have)), slices.Sorted(maps.Keys(want)))
		}
	}
	if differ != 0 {
		t.Errorf("%s: %d files differ", name, differ)
	}
	return files
}

// TestLicenceHeadersAgreeWithReuse compares the reader with reuse's recorded
// per-file listing of hand-written fixtures. With FATHOM_LP2_56D_CORPUS set
// to the record that reuse_oracle.py wrote, it also grades the pinned
// projects against the bar of the reading.
func TestLicenceHeadersAgreeWithReuse(t *testing.T) {
	raw, err := os.ReadFile("testdata/licences/reuse.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Files map[string][]string `json:"files"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil || len(fixture.Files) == 0 {
		t.Fatalf("fixture record: %v", err)
	}
	read := view.ReadLicences(context.Background(), os.DirFS("testdata/licences/tree"), view.TreeOptions{})
	compareWithReuse(t, "fixtures", read, fixture.Files)

	t.Run("corpus", func(t *testing.T) {
		record := os.Getenv("FATHOM_LP2_56D_CORPUS")
		if record == "" {
			t.Skip("FATHOM_LP2_56D_CORPUS not set")
		}
		raw, err := os.ReadFile(record)
		if err != nil {
			t.Fatal(err)
		}
		var subjects []struct {
			Name, Commit, Root string
			Files              map[string]struct {
				Values []string
				Text   bool
			}
		}
		if err := json.Unmarshal(raw, &subjects); err != nil {
			t.Fatal(err)
		}
		tagged, bare, compound := 0, 0, 0
		distinct := map[string]bool{}
		for _, s := range subjects {
			native := map[string][]string{}
			for path, file := range s.Files {
				native[path] = file.Values
			}
			got := view.ReadLicences(context.Background(), os.DirFS(s.Root), view.TreeOptions{
				MaxEntries: 1 << 20, MaxFiles: 1 << 20, MaxBytes: 4 << 30, Timeout: 10 * time.Minute,
			})
			files := compareWithReuse(t, s.Name, got, native)
			text, unknown, header, without := 0, 0, 0, 0
			for path, file := range s.Files {
				read := files[path]
				if file.Text {
					text++
					if read.State == view.LicenceUnknown {
						unknown++
					}
				}
				switch read.State {
				case view.LicenceNoneWritten:
					without++
				case view.LicenceWritten:
					header++
				}
				for _, e := range read.Expressions {
					if e.Expression == "" {
						continue
					}
					distinct[e.Expression] = true
					if strings.Contains(e.Expression, " ") {
						compound++
					}
				}
			}
			t.Logf("%s %s: native %d, text %d, unknown %d, with header %d, without %d",
				s.Name, s.Commit, len(s.Files), text, unknown, header, without)
			if text == 0 || float64(unknown) > 0.02*float64(text) {
				t.Errorf("%s: %d of %d native text files read unknown", s.Name, unknown, text)
			}
			tagged, bare = tagged+header, bare+without
		}
		t.Logf("total: %d projects, with header %d, without %d, distinct %d, compound uses %d",
			len(subjects), tagged, bare, len(distinct), compound)
		if len(subjects) < 3 || tagged < 2000 || bare < 200 || len(distinct) < 10 || compound < 20 {
			t.Error("the population is below the bar")
		}
	})
}
