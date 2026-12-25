package lang_test

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

var cohortExt = map[string]string{
	"go": ".go", "python": ".py", "typescript": ".ts", "java": ".java", "csharp": ".cs",
	"terraform": ".tf", "dockerfile": ".dockerfile", "docker-compose": ".yaml",
}

func TestLoadCohortsFirstTablesHaveFixtures(t *testing.T) {
	tables, err := lang.LoadCohorts()
	if err != nil {
		t.Fatal(err)
	}
	if len(tables) != len(cohortExt) {
		t.Errorf("%d tables, want %d", len(tables), len(cohortExt))
	}
	var want []string
	for id, ext := range cohortExt {
		if len(tables[id]) == 0 {
			t.Errorf("%s has no table", id)
		}
		for _, c := range tables[id] {
			for _, name := range c.Constructs {
				p := filepath.Join("testdata", "cohorts", id, name+ext)
				want = append(want, p)
				b, err := os.ReadFile(p)
				if err != nil {
					t.Error(err)
					continue
				}
				if n := bytes.Count(b, []byte("\n")); n == 0 || n >= 15 {
					t.Errorf("%s has %d lines, want 1 to 14", p, n)
				}
			}
		}
	}
	got, err := filepath.Glob(filepath.Join("testdata", "cohorts", "*", "*"))
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(want)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("fixtures %v, constructs name %v", got, want)
	}
}

func TestCohortStateOfTables(t *testing.T) {
	proven := lang.Cohort{State: lang.CohortProven}
	for _, c := range []struct {
		in   []lang.Cohort
		want string
	}{
		{nil, lang.CohortUnmeasured},
		{[]lang.Cohort{proven}, lang.CohortProven},
		{[]lang.Cohort{proven, {State: lang.CohortUnmeasured}}, lang.CohortUnmeasured},
	} {
		if got := lang.CohortState(c.in); got != c.want {
			t.Errorf("%d cohorts: state %q, want %q", len(c.in), got, c.want)
		}
	}
}

func TestLoadCohortsReturnsCopies(t *testing.T) {
	first, err := lang.LoadCohorts()
	if err != nil {
		t.Fatal(err)
	}
	first["go"][0].Constructs[0] = ""
	second, err := lang.LoadCohorts()
	if err != nil {
		t.Fatal(err)
	}
	if second["go"][0].Constructs[0] == "" {
		t.Error("LoadCohorts shares its tables with the caller")
	}
}
