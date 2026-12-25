package langcapgen

import (
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	javaOccurrencesReading = "docs/bench/readings/library-platform/lp2-47d-java-occurrences.md"
	gitlabLinksReading     = "docs/bench/readings/library-uplift/gitlab-ci-links.md"
)

// groupCellsAgree compares the two cells with the numbers their readings state.
func groupCellsAgree(read readSource, out table) error {
	java, err := read(javaOccurrencesReading)
	if err != nil {
		return err
	}
	ranges := regexp.MustCompile(`(?m)^\| Files read with exactly the native ranges \| ([0-9,]+ of [0-9,]+) \|`).FindSubmatch(java)
	if ranges == nil {
		return fmt.Errorf("java reading has no range row")
	}
	i := slices.IndexFunc(out.ViewEvidence["java"], func(e viewEvidence) bool { return e.View == "occurrences" })
	if i < 0 {
		return fmt.Errorf("java occurrences has no view evidence")
	}
	e := out.ViewEvidence["java"][i]
	want := string(ranges[1]) + " read files"
	if e.Reading != javaOccurrencesReading || e.Cap != "" || !strings.Contains(e.Reason, want) {
		return fmt.Errorf("java occurrences does not cite %q: %+v", want, e)
	}
	if got := out.FinalViewState("java", "occurrences"); got != "proven" {
		return fmt.Errorf("java occurrences is %s", got)
	}

	gitlab, err := read(gitlabLinksReading)
	if err != nil {
		return err
	}
	links, _, err := resolvedLinkSitesCoverage(gitlab, "(?m)^The `resolved_link_sites` evidence is (?P<resolved>[0-9,]+)/(?P<sites>[0-9,]+) \\((?P<unknown>[0-9,]+) unknown, (?P<ungraded>[0-9,]+) ungraded, (?P<disagreed>[0-9,]+) disagreed\\)\\.")
	if err != nil {
		return err
	}
	for _, f := range out.Dialects["gitlab-ci"] {
		if f.Name == "links" {
			if f.State != "partial" || f.Coverage == nil || *f.Coverage != *links {
				return fmt.Errorf("gitlab-ci links %s %+v, reading has %+v", f.State, f.Coverage, links)
			}
			return nil
		}
	}
	return fmt.Errorf("gitlab-ci has no links fact")
}

func TestGroupCellsCiteReadings(t *testing.T) {
	root := os.DirFS("../..")
	read := func(path string) ([]byte, error) { return fs.ReadFile(root, path) }
	b, err := Generate(root)
	if err != nil {
		t.Fatal(err)
	}
	out, err := decodeTable(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := groupCellsAgree(read, out); err != nil {
		t.Fatal(err)
	}
	// The link reading does not grade the graph views.
	for _, name := range []string{"closure", "cycles", "paths"} {
		if got := out.FinalViewState("gitlab-ci", name); got != "unmeasured" {
			t.Errorf("gitlab-ci %s is %s", name, got)
		}
	}
	for _, change := range []struct{ path, from, to string }{
		{javaOccurrencesReading, "1,176 of 1,176", "1,176 of 1,177"},
		{gitlabLinksReading, "is 558/5596 (106 unknown, 4932", "is 559/5596 (105 unknown, 4932"},
	} {
		copied := func(path string) ([]byte, error) {
			b, err := read(path)
			if path != change.path {
				return b, err
			}
			changed := strings.Replace(string(b), change.from, change.to, 1)
			if changed == string(b) {
				t.Fatalf("%s: %q not found", path, change.from)
			}
			return []byte(changed), err
		}
		if groupCellsAgree(copied, out) == nil {
			t.Errorf("%s: a changed digit passes", change.path)
		}
	}
}
