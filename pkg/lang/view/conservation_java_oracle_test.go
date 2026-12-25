package view_test

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type javacTest struct {
	name                             string
	start, end, at, dropFrom, dropTo int
	disabled                         bool
}

// TestJavaTestsAgreeWithJavac lists every .java file of JAVA_CORPUS with javac
// and with the reader, then seeds faults into the tests javac found.
// JAVA_HOME names a JDK of version 21 or later.
func TestJavaTestsAgreeWithJavac(t *testing.T) {
	corpus, home := os.Getenv("JAVA_CORPUS"), os.Getenv("JAVA_HOME")
	if corpus == "" || home == "" {
		t.Skip("set JAVA_CORPUS and JAVA_HOME")
	}
	lister, err := filepath.Abs("../../../calibration/oracles/lang-library/lp2-181/ListTests.java")
	if err != nil {
		t.Fatal(err)
	}
	projects, err := os.ReadDir(corpus)
	if err != nil {
		t.Fatal(err)
	}
	ctx, total := context.Background(), map[string]int{}
	for _, project := range projects {
		root := filepath.Join(corpus, project.Name())
		var paths []string
		if err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() && strings.HasSuffix(p, ".java") {
				paths = append(paths, p)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(filepath.Join(home, "bin", "java"), lister)
		cmd.Stdin = strings.NewReader(strings.Join(paths, "\n"))
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		parsed, listed := map[string]bool{}, map[string][]javacTest{}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			f := strings.Split(line, "\t")
			if f[0] == "file" {
				parsed[f[1]] = f[2] == "true"
				continue
			}
			n := func(i int) int { v, _ := strconv.Atoi(f[i]); return v }
			listed[f[1]] = append(listed[f[1]], javacTest{f[2], n(3), n(4), n(5), n(7), n(8), f[6] == "true"})
		}

		count := map[string]int{}
		type candidate struct {
			path string
			src  []byte
			test javacTest
		}
		var candidates []candidate
		for _, p := range paths {
			src, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			rel, _ := filepath.Rel(root, p)
			tests, reason := extractor.ScanJavaTests(ctx, src)
			if reason != "" {
				count["unread "+reason]++
				continue
			}
			if !parsed[p] {
				count["read, javac refuses"]++
				continue
			}
			count["files read"]++
			var ours, theirs []string
			for _, x := range tests {
				ours = append(ours, x.Name)
			}
			for _, x := range listed[p] {
				theirs = append(theirs, x.name)
				candidates = append(candidates, candidate{rel, src, x})
			}
			slices.Sort(ours)
			slices.Sort(theirs)
			count["tests"] += len(theirs)
			if slices.Equal(ours, theirs) {
				count["files equal"]++
			} else {
				t.Errorf("%s: reader %v javac %v", rel, ours, theirs)
			}
			same := view.ReadJavaTests(ctx, []view.TestSource{{Path: rel, Old: src, New: src}})
			count["untouched reports"] += len(same.Removed) + len(same.Renamed) + len(same.Skipped) + len(same.Weakened) + len(same.Unknown)
		}

		// Every step-th test of each kind, so that one project seeds about 160.
		step := max(1, len(candidates)/40)
		for i := 0; i < len(candidates); i += step {
			c := candidates[i]
			units := utf16.Encode([]rune(string(c.src)))
			splice := func(from, to int, with string) []byte {
				return []byte(string(utf16.Decode(units[:from])) + with + string(utf16.Decode(units[to:])))
			}
			x := c.test
			bare := x.name[strings.LastIndexByte(x.name, '.')+1:]
			faults := map[string][]byte{"delete": splice(x.start, x.end, "")}
			if !x.disabled {
				faults["disable"] = splice(x.start, x.start, "@org.junit.jupiter.api.Disabled ")
			}
			if x.at >= 0 {
				faults["rename"] = splice(x.at, x.at+len(utf16.Encode([]rune(bare))), bare+"Seeded")
			}
			if x.dropFrom >= 0 {
				faults["weaken"] = splice(x.dropFrom, x.dropTo, ";")
			}
			for kind, mutated := range faults {
				if bytes.Equal(mutated, c.src) {
					t.Fatalf("%s: %s changed nothing", c.path, kind)
				}
				got := view.ReadJavaTests(ctx, []view.TestSource{{Path: c.path, Old: c.src, New: mutated}})
				var found []string
				for _, r := range got.Removed {
					found = append(found, "delete "+r.Name)
				}
				for _, r := range got.Renamed {
					found = append(found, "rename "+r.Old.Name)
				}
				for _, r := range got.Skipped {
					found = append(found, "disable "+r.Name)
				}
				for _, r := range got.Weakened {
					found = append(found, "weaken "+r.Name)
				}
				count["seeded "+kind]++
				switch {
				case slices.Equal(found, []string{kind + " " + x.name}) && len(got.Unknown) == 0:
					count["reported "+kind]++
				case kind == "delete" && slices.Equal(found, []string{"rename " + x.name}):
					count["delete reported as renamed to a twin body"]++
				default:
					t.Errorf("%s: %s %s: found %v unknown %v", c.path, kind, x.name, found, got.Unknown)
				}
			}
		}
		keys := make([]string, 0, len(count))
		for k, v := range count {
			keys = append(keys, k)
			total[k] += v
		}
		slices.Sort(keys)
		for _, k := range keys {
			t.Logf("%s: %s = %d", project.Name(), k, count[k])
		}
	}
	for _, kind := range []string{"delete", "disable", "rename", "weaken"} {
		total["seeded"] += total["seeded "+kind]
	}
	t.Logf("total: %v", total)
}
