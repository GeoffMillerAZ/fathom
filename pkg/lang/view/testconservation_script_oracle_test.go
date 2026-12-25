package view

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	scriptTruth  = "../../../calibration/oracles/lang-library/lp2-50b/truth.tsv"
	scriptMisses = "../../../calibration/oracles/lang-library/lp2-50b/misses.tsv"
)

var scriptClasses = []string{"removed", "moved", "skipped", "weakened"}

// scriptFindings keys each finding as the recorder does: class, path and a
// digest of the full title, which is read back from the position.
func scriptFindings(t *testing.T, sources []TestSource, got TestConservation) []string {
	t.Helper()
	unescape := strings.NewReplacer(`\\`, `\`, `\'`, `'`, `\"`, `"`, "\\`", "`", `\n`, "\n", `\t`, "\t")
	title := func(p TestPosition, old bool) string {
		if p.Name != "" {
			t.Errorf("%s:%d carries a name", p.Path, p.Line)
		}
		for _, s := range sources {
			src := s.New
			if old {
				src = s.Old
			}
			if s.Path != p.Path || src == nil {
				continue
			}
			file, _ := readScriptTests(context.Background(), s.Path, src)
			for _, test := range file.tests {
				if test.line == p.Line {
					sum := sha256.Sum256([]byte(unescape.Replace(test.key[1:])))
					return hex.EncodeToString(sum[:])[:16]
				}
			}
		}
		t.Errorf("%s:%d names no test", p.Path, p.Line)
		return ""
	}
	var out []string
	add := func(class string, p TestPosition, old bool) {
		out = append(out, class+"\t"+p.Path+"\t"+title(p, old))
	}
	for _, p := range got.Removed {
		add("removed", p, true)
	}
	for _, m := range got.Renamed {
		add("moved", m.Old, true)
	}
	for _, p := range got.Skipped {
		add("skipped", p, false)
	}
	for _, w := range got.Weakened {
		add("weakened", w.TestPosition, false)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// scriptScore counts agreements by language, direction and class, and the
// missed findings by class.
type scriptScore map[string]int

// add scores one direction of one commit. want is the counts and digest of the
// oracle's lists, and missed the findings of them recorded as not read. The
// findings and the missed ones together must be exactly those lists, so no
// finding is extra and no other one is missed.
func (s scriptScore) add(t *testing.T, at, language, direction, want string, missed, got []string, unknown []ReviewSectionUnknown) {
	t.Helper()
	all := slices.Concat(got, missed)
	slices.Sort(all)
	counts := map[string]int{}
	var lines strings.Builder
	for _, f := range all {
		class, _, _ := strings.Cut(f, "\t")
		counts[class]++
		lines.WriteString(f + "\n")
	}
	have := "-"
	if len(all) > 0 {
		var n []string
		for _, class := range scriptClasses {
			n = append(n, strconv.Itoa(counts[class]))
		}
		sum := sha256.Sum256([]byte(lines.String()))
		have = strings.Join(n, ",") + ":" + hex.EncodeToString(sum[:])[:16]
	}
	if have != want {
		t.Errorf("%s %s: lists %s, oracle %s, read %q", at, direction, have, want, got)
		return
	}
	for _, f := range got {
		class, _, _ := strings.Cut(f, "\t")
		s[language+" "+direction+" "+class]++
	}
	for _, f := range missed {
		fields := strings.Split(f, "\t")
		s[fields[0]+" missed"]++
		requireScriptUnknown(t, at, direction, fields[1], unknown)
	}
}

func requireScriptUnknown(t *testing.T, at, direction, name string, unknown []ReviewSectionUnknown) {
	t.Helper()
	if !slices.ContainsFunc(unknown, func(u ReviewSectionUnknown) bool { return u.Path == name }) {
		t.Errorf("%s %s: missed with no unknown in %s", at, direction, name)
	}
}

// The fixture's lists are written by hand. FATHOM_LP250B_CORPUS names the
// clones that calibration/oracles/lang-library/lp2-50b/record.mjs read, and the
// commits of its truth.tsv are then scored against the runners' lists, which
// truth.tsv holds as counts and digests.
func TestScriptTestConservationAgreesWithRunners(t *testing.T) {
	var sources []TestSource
	for _, name := range []string{"focus.spec.js", "other.test.js", "shapes.test.ts"} {
		s := TestSource{Path: name}
		s.Old, _ = os.ReadFile(filepath.Join("testdata/scripttests/old", name))
		s.New, _ = os.ReadFile(filepath.Join("testdata/scripttests/new", name))
		sources = append(sources, s)
	}
	got := readScriptTestConservation(context.Background(), sources, nil)
	count := map[string]int{}
	for _, f := range scriptFindings(t, sources, got) {
		class, _, _ := strings.Cut(f, "\t")
		count[class]++
	}
	// One removed, one renamed and one moved away. The three skip forms, the
	// skipped group and the sibling of an only. One assertion lost in a body
	// and one with the body of a todo.
	if count["removed"] != 1 || count["moved"] != 2 || count["skipped"] != 5 || count["weakened"] != 2 || len(got.Unknown) != 0 {
		t.Errorf("fixture: %v, unknown %v", count, got.Unknown)
	}

	if root := os.Getenv("FATHOM_LP250B_CORPUS"); root != "" {
		scoreScriptCorpus(t, root)
	}
}

func gitLines(t *testing.T, dir string, args ...string) []string {
	t.Helper()
	raw, err := exec.Command("git", append([]string{"-C", dir}, args...)...).Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.Fields(string(raw))
}

// scriptRecord is one line of the recorder's records.jsonl.
type scriptRecord struct {
	New              string
	Failed           []string
	Forward, Reverse [][]string
}

// writeScriptMisses writes misses.tsv: the findings of the recorder's full
// lists that the reader does not have.
func writeScriptMisses(t *testing.T, root string) map[string]scriptRecord {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "records.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]scriptRecord{}
	for line := range strings.Lines(string(raw)) {
		var r scriptRecord
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatal(err)
		}
		out[r.New[:12]] = r
	}
	return out
}

func scoreScriptCorpus(t *testing.T, root string) {
	t.Helper()
	truth, err := os.ReadFile(scriptTruth)
	if err != nil {
		t.Fatal(err)
	}
	// FATHOM_LP250B_UPDATE writes the misses from the full lists again.
	var records map[string]scriptRecord
	if os.Getenv("FATHOM_LP250B_UPDATE") != "" {
		records = writeScriptMisses(t, root)
	}
	misses := map[string][]string{}
	if records == nil {
		raw, err := os.ReadFile(scriptMisses)
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(raw)) {
			commit, rest, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
			direction, finding, _ := strings.Cut(rest, "\t")
			misses[commit+direction] = append(misses[commit+direction], finding)
		}
	}
	var written []string
	score := scriptScore{}
	var project, dir, language string
	var blob func(string) []byte
	for line := range strings.Lines(string(truth)) {
		line = strings.TrimSuffix(line, "\n")
		if name, ok := strings.CutPrefix(line, "# "); ok {
			project, language = name, "javascript"
			dir = filepath.Join(root, project[strings.IndexByte(project, '/')+1:])
			if project == "honojs/hono" || project == "vuejs/core" {
				language = "typescript"
			}
			blob = gitBlobs(t, dir)
			continue
		}
		row := strings.Split(line, "\t")
		if len(row) != 6 {
			t.Fatalf("truth.tsv: %d fields", len(row))
		}
		commit := row[0]
		changed := gitLines(t, dir, "diff", "--no-renames", "--name-only", commit+"^", commit)
		tests := slices.DeleteFunc(slices.Clone(changed), func(name string) bool { return !ScriptTestFile(name) })
		indexed := func(field string) []string {
			var out []string
			for _, n := range strings.Split(field, ",") {
				if i, err := strconv.Atoi(n); err == nil {
					out = append(out, tests[i])
				}
			}
			return out
		}
		failed := indexed(row[3])
		for _, d := range []struct{ name, from, to, want, generated string }{
			{"f", commit + "^", commit, row[1], row[4]}, {"r", commit, commit + "^", row[2], row[5]},
		} {
			var sources, unchanged []TestSource
			for _, name := range changed {
				if scriptGrammar(filepath.Ext(name)) != "" {
					sources = append(sources, TestSource{Path: name, Old: blob(d.from + ":" + name), New: blob(d.to + ":" + name)})
				}
			}
			for _, name := range gitLines(t, dir, "ls-tree", "-r", "--name-only", d.to) {
				if ScriptTestFile(name) && !slices.Contains(changed, name) {
					unchanged = append(unchanged, TestSource{Path: name, New: blob(d.to + ":" + name)})
				}
			}
			got := readScriptTestConservation(context.Background(), sources, unchanged)
			at := project + " " + commit
			for _, name := range indexed(d.generated) {
				requireScriptUnknown(t, at, d.name, name, got.Unknown)
			}
			found := slices.DeleteFunc(scriptFindings(t, sources, got), func(f string) bool {
				return slices.Contains(failed, strings.Split(f, "\t")[1])
			})
			missed := misses[commit+d.name]
			if records != nil {
				full := records[commit].Forward
				if d.name == "r" {
					full = records[commit].Reverse
				}
				for _, e := range full {
					if f := strings.Join(e, "\t"); e[0] != "generated" && !slices.Contains(found, f) && !slices.Contains(missed, f) {
						missed = append(missed, f)
						written = append(written, commit+"\t"+d.name+"\t"+f+"\n")
					}
				}
			}
			score.add(t, at, language, d.name, d.want, missed, found, got.Unknown)
		}
	}
	if records != nil {
		slices.Sort(written)
		if err := os.WriteFile(scriptMisses, []byte(strings.Join(written, "")), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	bar := map[string]int{"removed": 60, "moved": 60, "skipped": 30, "weakened": 60}
	for _, class := range scriptClasses {
		total, agree := 0, 0
		for _, language := range []string{"typescript", "javascript"} {
			forward, reverse := score[language+" f "+class], score[language+" r "+class]
			held := forward + min(reverse, forward)
			total += held
			agree += forward + reverse
			t.Logf("%s %s: forward %d, reverse %d, counted %d", language, class, forward, reverse, held)
			if held < 15 {
				t.Errorf("%s %s: %d is below 15", language, class, held)
			}
		}
		missed, recall := score[class+" missed"], 1.0
		if agree+missed > 0 {
			recall = float64(agree) / float64(agree+missed)
		}
		t.Logf("%s: agree %d, missed %d, recall %.3f, counted %d", class, agree, missed, recall, total)
		if recall < 0.90 || total < bar[class] {
			t.Errorf("%s: below the bar", class)
		}
	}
}
