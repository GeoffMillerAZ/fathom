package main

import (
	"bufio"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const reading = "../../../../docs/bench/readings/library-platform/lp2-45b-moves.md"

type score struct{ native, fathom, falseMoved, missed int }

// add compares two move lists as multisets and returns the differences.
func (s *score) add(native, got []move) (falseMoved, missed []move) {
	left := map[move]int{}
	for _, m := range native {
		left[m]++
	}
	for _, m := range got {
		if left[m] == 0 {
			falseMoved = append(falseMoved, m)
			continue
		}
		left[m]--
	}
	for _, m := range native {
		if left[m] > 0 {
			left[m]--
			missed = append(missed, m)
		}
	}
	s.native += len(native)
	s.fathom += len(got)
	s.falseMoved += len(falseMoved)
	s.missed += len(missed)
	return falseMoved, missed
}

func (s *score) short(t *testing.T, where string, falseMoved, missed []move) {
	if len(falseMoved)+len(missed) > 0 && s.falseMoved+s.missed <= 20 {
		t.Logf("%s: false moved %v, missed %v", where, falseMoved, missed)
	}
}

func TestScoreCountsFalseAndMissed(t *testing.T) {
	a, b := move{"GoFunc", "A", "x.go", "y.go"}, move{"GoFunc", "B", "x.go", "y.go"}
	var s score
	s.add([]move{a}, []move{b, b})
	if s != (score{native: 1, fathom: 2, falseMoved: 2, missed: 1}) {
		t.Fatalf("score = %+v", s)
	}
}

// labelRead finds the move or the unknown reason of one labelled row. A Python
// label names a method without its class.
func labelRead(r commitRead, name, from, to string) string {
	same := func(got string) bool {
		return got == name || (strings.HasSuffix(from, ".py") && strings.HasSuffix(got, "."+name))
	}
	for _, m := range r.Moved {
		if same(m.Name) && m.From == from && m.To == to {
			return "moved"
		}
	}
	for _, g := range r.Gone {
		if same(g.Name) && g.From == from {
			return g.Reason
		}
	}
	return "not-listed"
}

// traceCase is what fathom calls moved in one seeded case.
func traceCase(t *testing.T, c seededCase) []move {
	read := func(tree map[string]string) []view.FileResult {
		files := fstest.MapFS{}
		for name, src := range tree {
			files[name] = &fstest.MapFile{Data: []byte(src)}
		}
		return view.ReadTree(t.Context(), files, view.TreeOptions{Workers: 1}).Files
	}
	var got []move
	for _, m := range view.TraceRenamedSymbols(read(c.Old), read(c.New)).Moved {
		got = append(got, move{m.From.Identity.Kind, m.From.Identity.Name, m.From.Path, m.To.Path})
	}
	return got
}

func TestGradeMoves(t *testing.T) {
	var fixed frozen
	if err := readJSON("frozen.json", &fixed); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{
		"seeded-native.json.gz": fixed.SeededNative, "subjects.json": fixed.Subjects,
		"native.json.gz": fixed.Packed,
	} {
		if got, err := fileDigest(name); err != nil || got != want {
			t.Fatalf("%s is not the frozen file: %s %v", name, got, err)
		}
	}
	if got, err := textDigest("labels.json.gz"); err != nil || got != fixed.Labels {
		t.Fatalf("labels.json.gz does not hold the frozen labels: %s %v", got, err)
	}
	cases := seededCorpus()
	if got := corpusDigest(cases); got != fixed.Corpus {
		t.Fatalf("seeded corpus %s, frozen %s", got, fixed.Corpus)
	}
	var seededWant [][]move
	if err := unpackJSON("seeded-native.json.gz", &seededWant); err != nil || len(seededWant) != len(cases) {
		t.Fatal(len(seededWant), err)
	}

	pass := true
	seeded := map[string]*score{"go": {}, "python": {}}
	count, decoys := map[string]int{}, map[string]int{}
	traced := make([][]move, len(cases))
	const workers = 3
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			for i := w; i < len(cases); i += workers {
				traced[i] = traceCase(t, cases[i])
			}
		})
	}
	wg.Wait()
	for i, c := range cases {
		count[c.Language]++
		if c.Class != classMove {
			decoys[c.Language]++
			if len(seededWant[i]) != 0 {
				t.Errorf("case %d: the native recount moved a %s decoy: %v", i, c.Class, seededWant[i])
			}
		} else if len(seededWant[i]) == 0 {
			t.Errorf("case %d: the native recount found no move", i)
		}
		s := seeded[c.Language]
		falseMoved, missed := s.add(seededWant[i], traced[i])
		s.short(t, c.Language+" "+c.Class, falseMoved, missed)
	}

	var native packed[commitMoves]
	var recorded packed[commitRead]
	var labels []labelled
	for _, err := range []error{unpackJSON("native.json.gz", &native), unpackJSON("record.json.gz", &recorded), unpackJSON("labels.json.gz", &labels)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(native.Commits, recorded.Commits) {
		t.Fatalf("commits recounted %v, recorded %v", native.Commits, recorded.Commits)
	}
	var subjects []subject
	if err := readJSON("subjects.json", &subjects); err != nil {
		t.Fatal(err)
	}
	language := map[string]string{}
	for _, s := range subjects {
		language[s.Name] = s.Language
	}
	real := map[string]*score{}
	commitCount, unknown, unread := map[string]int{}, map[string]map[string]int{}, map[string]map[string]int{}
	for i, l := range native.Commits {
		if i >= len(subjects) || l.Subject != subjects[i].Name || l.Count != subjects[i].Count {
			t.Fatalf("commit list %v does not follow subjects.json", l)
		}
		commitCount[l.Subject] = l.Count
		real[l.Subject], unknown[l.Subject], unread[l.Subject] = &score{}, map[string]int{}, map[string]int{}
	}
	// A listed commit without a row has no native move, or no fathom answer.
	recount := map[string][]move{}
	for _, row := range native.Rows {
		if _, twice := recount[row.Commit]; twice || real[row.Subject] == nil {
			t.Fatalf("native row %s %s is listed twice or has no subject", row.Subject, row.Commit)
		}
		recount[row.Commit] = row.Moves
	}
	byCommit := map[string]commitRead{}
	for _, r := range recorded.Rows {
		if _, twice := byCommit[r.Commit]; twice || real[r.Subject] == nil {
			t.Fatalf("recorded row %s %s is listed twice or has no subject", r.Subject, r.Commit)
		}
		byCommit[r.Commit] = r
	}
	for _, row := range native.Rows {
		if _, ok := byCommit[row.Commit]; !ok {
			byCommit[row.Commit] = commitRead{Subject: row.Subject, Commit: row.Commit}
		}
	}
	for _, commit := range slices.Sorted(maps.Keys(byCommit)) {
		r := byCommit[commit]
		falseMoved, missed := real[r.Subject].add(recount[commit], r.Moved)
		real[r.Subject].short(t, r.Subject+" "+commit, falseMoved, missed)
		for reason, n := range r.Unknown {
			unknown[r.Subject][reason] += n
		}
		for reason, n := range r.Unread {
			unread[r.Subject][reason] += n
		}
	}

	moves := map[string]int{}
	for _, lang := range []string{"go", "python"} {
		s := seeded[lang]
		t.Logf("seeded %s: cases %d, decoys %d, %+v", lang, count[lang], decoys[lang], *s)
		pass = pass && count[lang] >= 300 && decoys[lang] >= 100 && s.falseMoved == 0 && s.missed == 0
	}
	perLanguage := map[string]int{}
	for _, name := range slices.Sorted(maps.Keys(real)) {
		s := real[name]
		t.Logf("real %s: commits %d, %+v, unknown %v, unread %v", name, commitCount[name], *s, unknown[name], unread[name])
		moves[language[name]] += s.native
		perLanguage[language[name]]++
		pass = pass && commitCount[name] >= 200 && s.falseMoved == 0 && s.missed == 0
	}
	for _, lang := range []string{"go", "python"} {
		pass = pass && perLanguage[lang] >= 2 && moves[lang] >= 50
	}

	found, total, reasons := map[string]int{}, map[string]int{}, map[string]int{}
	for _, l := range labels {
		r, ok := byCommit[l.Commit]
		if !ok {
			t.Fatalf("labelled commit %s was not read", l.Commit)
		}
		for _, m := range l.Moves {
			read := labelRead(r, m.Name, m.From, m.To)
			total[language[l.Subject]]++
			if read == "moved" {
				found[language[l.Subject]]++
			} else {
				reasons[language[l.Subject]+" "+read]++
			}
		}
	}
	t.Logf("labels: commits %d, found %v of %v, others %v", len(labels), found, total, reasons)
	pass = pass && len(labels) >= 40

	file, err := os.Open(reading)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	lines.Scan()
	verdict := "PASS"
	if !pass {
		verdict = "FAIL"
	}
	if want := "LP2-45b verdict: " + verdict; lines.Text() != want {
		t.Fatalf("the reading says %q, the record gives %q", lines.Text(), want)
	}
	if !pass {
		t.Error("the bar is not met")
	}
}

// A stub declares and never defines, so it holds no symbol and hides none.
func TestStubHidesNoMove(t *testing.T) {
	const body = "def a(x):\n    return x + 1\n"
	read := func(files fstest.MapFS) []view.FileResult {
		return view.ReadTree(t.Context(), files, view.TreeOptions{Workers: 1}).Files
	}
	stub := &fstest.MapFile{Data: []byte("def a(x: int) -> int: ...\n")}
	got := view.TraceRenamedSymbols(
		read(fstest.MapFS{"one.py": {Data: []byte(body)}, "s.pyi": stub}),
		read(fstest.MapFS{"two.py": {Data: []byte(body)}, "s.pyi": stub}))
	if len(got.Moved) != 1 || len(got.Unknown) != 0 || len(got.Unread) != 0 {
		t.Fatalf("moved %v, unknown %v, unread %v", got.Moved, got.Unknown, got.Unread)
	}
}
