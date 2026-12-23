package lang

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// Cohort states. No reading is CohortUnmeasured, never a claim of support.
const (
	CohortUnmeasured = "unmeasured"
	CohortProven     = "proven"
)

const (
	maxCohorts     = 8
	cohortReadings = "docs/bench/readings/language-bringup/"
)

// Cohort is a range of releases of a dialect that share syntax. Provisional.
type Cohort struct {
	ID string `json:"id"`
	// From and To are the first and last release of the range, dotted numbers, both inclusive. A release outside every
	// range, older or newer, is in no cohort and reads CohortUnmeasured.
	From string `json:"from"`
	To   string `json:"to"`
	// Constructs names the syntax the range introduced.
	Constructs []string `json:"constructs"`
	// Oracle names the tool that can measure the range.
	Oracle string `json:"oracle"`
	// State is CohortUnmeasured or CohortProven.
	State string `json:"state"`
	// Reading is the committed reading that proves the range, set only when State is CohortProven.
	Reading string `json:"reading,omitempty"`
}

var loadCohortsOnce = sync.OnceValues(func() (map[string][]Cohort, error) { return parseCohorts(extractor.CohortFS()) })

// LoadCohorts reads the embedded cohort tables, keyed by dialect id, each oldest first. A dialect with no table has
// no key, and its state is CohortUnmeasured. Provisional.
func LoadCohorts() (map[string][]Cohort, error) {
	tables, err := loadCohortsOnce()
	if err != nil {
		return nil, err
	}
	out := make(map[string][]Cohort, len(tables))
	for id, cohorts := range tables {
		out[id] = cloneCohorts(cohorts)
	}
	return out, nil
}

func cloneCohorts(in []Cohort) []Cohort {
	out := slices.Clone(in)
	for i := range out {
		out[i].Constructs = slices.Clone(out[i].Constructs)
	}
	return out
}

// CohortState is the state of one dialect's table: CohortProven only when there is a table and every range in it is
// proven, else CohortUnmeasured. Provisional.
func CohortState(cohorts []Cohort) string {
	if len(cohorts) == 0 || slices.ContainsFunc(cohorts, func(c Cohort) bool { return c.State != CohortProven }) {
		return CohortUnmeasured
	}
	return CohortProven
}

func parseCohorts(fsys fs.FS) (map[string][]Cohort, error) {
	names, err := fs.Glob(fsys, "dialects/*/versions.json")
	if err != nil {
		return nil, err
	}
	out := make(map[string][]Cohort, len(names))
	for _, name := range names {
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		var table struct {
			Cohorts []Cohort `json:"cohorts"`
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		err = dec.Decode(&table)
		if err == nil {
			if _, end := dec.Token(); end != io.EOF {
				err = errors.New("data after the table")
			}
		}
		if err == nil {
			err = checkCohorts(table.Cohorts)
		}
		if err != nil {
			return nil, fmt.Errorf("lang: cohort table %s: %w", name, err)
		}
		out[path.Base(path.Dir(name))] = table.Cohorts
	}
	return out, nil
}

func checkCohorts(cohorts []Cohort) error {
	if len(cohorts) == 0 || len(cohorts) > maxCohorts {
		return fmt.Errorf("%d cohorts, want 1 to %d", len(cohorts), maxCohorts)
	}
	ids := map[string]bool{}
	var last []int
	for i, c := range cohorts {
		from, okFrom := release(c.From)
		to, okTo := release(c.To)
		switch {
		case c.ID == "" || ids[c.ID]:
			return fmt.Errorf("cohort %d: id is empty or repeated", i)
		case !okFrom || !okTo || slices.Compare(from, to) > 0:
			return fmt.Errorf("cohort %d: from and to are not an ordered release range", i)
		case i > 0 && slices.Compare(from, last) <= 0:
			return fmt.Errorf("cohort %d: overlaps or precedes the one before it", i)
		case len(c.Constructs) == 0 || slices.Contains(c.Constructs, ""):
			return fmt.Errorf("cohort %d: no constructs, or an empty one", i)
		case c.Oracle == "":
			return fmt.Errorf("cohort %d: no oracle", i)
		case c.State != CohortUnmeasured && c.State != CohortProven:
			return fmt.Errorf("cohort %d: state is not %s or %s", i, CohortUnmeasured, CohortProven)
		case c.State == CohortProven && (!strings.HasPrefix(c.Reading, cohortReadings) || path.Clean(c.Reading) != c.Reading):
			return fmt.Errorf("cohort %d: claims %s without a reading under %s", i, CohortProven, cohortReadings)
		case c.State == CohortUnmeasured && c.Reading != "":
			return fmt.Errorf("cohort %d: names a reading but is %s", i, CohortUnmeasured)
		}
		ids[c.ID], last = true, to
	}
	return nil
}

// release splits a dotted release number. Trailing zeros are dropped, so 1 and 1.0 compare as one release.
func release(s string) ([]int, bool) {
	var out []int
	for _, part := range strings.Split(s, ".") {
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 {
			return nil, false
		}
		out = append(out, n)
	}
	for len(out) > 0 && out[len(out)-1] == 0 {
		out = out[:len(out)-1]
	}
	return out, true
}
