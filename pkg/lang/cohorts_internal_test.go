package lang

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadCohortsRefusesBadTables(t *testing.T) {
	const good = `{"id":"a","from":"1.0","to":"1.9","constructs":["x"],"oracle":"o","state":"unmeasured"}`
	row := func(old, new string) string { return strings.Replace(good, old, new, 1) }
	next := row(`"id":"a","from":"1.0","to":"1.9"`, `"id":"b","from":"1.10","to":"2.0"`)
	load := func(rows ...string) error {
		_, err := parseCohorts(fstest.MapFS{"dialects/d/versions.json": {Data: []byte(`{"cohorts":[` + strings.Join(rows, ",") + `]}`)}})
		return err
	}
	proven := row(`"unmeasured"`, `"proven","reading":"docs/bench/readings/language-bringup/d.md"`)
	for _, rows := range [][]string{{good, next}, {proven}} {
		if err := load(rows...); err != nil {
			t.Fatalf("good table: %v", err)
		}
	}
	for name, rows := range map[string][]string{
		"empty":                  {},
		"nine":                   {good, good, good, good, good, good, good, good, good},
		"repeated id":            {good, row(`"from":"1.0","to":"1.9"`, `"from":"2.0","to":"2.1"`)},
		"backwards range":        {row(`"to":"1.9"`, `"to":"0.9"`)},
		"open range":             {row(`"to":"1.9"`, `"to":""`)},
		"overlap":                {good, strings.Replace(next, `"1.10"`, `"1.9"`, 1)},
		"same release":           {row(`"to":"1.9"`, `"to":"1"`), strings.Replace(next, `"1.10"`, `"1.0"`, 1)},
		"out of order":           {next, good},
		"no constructs":          {row(`["x"]`, `[]`)},
		"no oracle":              {row(`"o"`, `""`)},
		"other state":            {row(`"unmeasured"`, `"supported"`)},
		"proven without reading": {row(`"unmeasured"`, `"proven"`)},
		"reading elsewhere":      {strings.Replace(proven, "language-bringup/", "language-bringup/../", 1)},
		"unmeasured reading":     {strings.Replace(proven, `"proven"`, `"unmeasured"`, 1)},
		"unknown field":          {row(`"oracle"`, `"extra":1,"oracle"`)},
	} {
		if load(rows...) == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

func TestLoadCohortsProvenReadingsExist(t *testing.T) {
	tables, err := LoadCohorts()
	if err != nil {
		t.Fatal(err)
	}
	for id, cohorts := range tables {
		for _, c := range cohorts {
			if c.State != CohortProven {
				continue
			}
			if _, err := os.Stat(filepath.Join("..", "..", filepath.FromSlash(c.Reading))); err != nil {
				t.Errorf("%s %s: %v", id, c.ID, err)
			}
		}
	}
}
