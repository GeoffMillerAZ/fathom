package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var f206FixtureIdentity = view.FileIdentity{
	Kind: "file", SHA256: "2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881",
}

type f206Fixture struct {
	pair     f206Pair
	snapshot f206Snapshot
	expected f206Expected
	result   view.DeltaResult
}

func newF206Fixture(removed, added, holders int) f206Fixture {
	f := f206Fixture{pair: f206Pair{selection: "clear-positive"}}
	id := f206FixtureIdentity
	group := view.DeltaGroup{Identity: id, Unchanged: holders}
	blob := treeRow{mode: "100644", kind: "blob", object: "c1b0730e0133447badcfd47fd144e254807b06e1"}
	for i := 0; i < removed; i++ {
		name := fmt.Sprintf("old-%d", i)
		blob.path = name
		f.snapshot.old = append(f.snapshot.old, blob)
		f.snapshot.diffA = append(f.snapshot.diffA, diffRow{status: "D", from: name})
		f.result.Entries = append(f.result.Entries, view.DeltaEntry{Path: name, Status: view.DeltaRemoved, Old: &id})
		group.Removed = append(group.Removed, name)
	}
	for i := 0; i < added; i++ {
		name := fmt.Sprintf("new-%d", i)
		blob.path = name
		f.snapshot.new = append(f.snapshot.new, blob)
		f.snapshot.diffA = append(f.snapshot.diffA, diffRow{status: "A", from: name})
		f.result.Entries = append(f.result.Entries, view.DeltaEntry{Path: name, Status: view.DeltaAdded, New: &id})
		group.Added = append(group.Added, name)
	}
	for i := 0; i < holders; i++ {
		name := fmt.Sprintf("holder-%d", i)
		blob.path = name
		f.snapshot.old = append(f.snapshot.old, blob)
		f.snapshot.new = append(f.snapshot.new, blob)
		f.result.Old.Unchanged = append(f.result.Old.Unchanged, name)
		f.result.New.Unchanged = append(f.result.New.Unchanged, name)
	}
	if removed > 1 || added > 1 {
		f.pair.c4 = 1
		f.expected.groups = map[view.FileIdentity]view.DeltaGroup{id: group}
		group.Removed, group.Added = slices.Clone(group.Removed), slices.Clone(group.Added)
		f.result.Groups = []view.DeltaGroup{group}
	} else if holders == 0 {
		f.pair.c3 = 1
		f.expected.moves = map[f206Move]view.FileIdentity{{"old-0", "new-0"}: id}
	} else {
		f.pair.selection = "clear-control"
	}
	return f
}

// Replace the corresponding add/remove entries so B1/B2 still see the same paths.
func (f *f206Fixture) moveFirst() {
	f.result.Entries = slices.DeleteFunc(f.result.Entries, func(entry view.DeltaEntry) bool {
		return entry.Path == "old-0" || entry.Path == "new-0"
	})
	f.result.Moves = append(f.result.Moves, view.DeltaMove{
		From: "old-0", To: "new-0", Identity: f206FixtureIdentity,
	})
}

func assertF206PathBars(t *testing.T, g deltaGrade, refused bool) {
	t.Helper()
	if g.B1Disagree+g.B1Unclaimed+g.B2Unexplained+g.B2Extra+g.B2Twice != 0 {
		t.Fatalf("B1/B2 disagreed: %+v", g)
	}
	if !refused && (g.B1Matched == 0 || g.B2Paths == 0) {
		t.Fatal("the control did not exercise B1 and B2")
	}
}

func TestLX42F206FailingControls(t *testing.T) {
	tests := []struct {
		name string
		make func() f206Fixture
		want f206Issue
	}{
		{"move-in-control", func() f206Fixture {
			f := newF206Fixture(1, 1, 1)
			f.moveFirst()
			return f
		}, f206Issue{"B3", "control-move"}},
		{"move-in-flagged", func() f206Fixture {
			f := newF206Fixture(1, 1, 0)
			f.pair.selection = "flagged-positive"
			f.moveFirst()
			return f
		}, f206Issue{"B3", "flagged-move"}},
		{"move-in-flagged-refusal", func() f206Fixture {
			f := newF206Fixture(1, 1, 0)
			f.pair.selection = "flagged-positive"
			f.moveFirst()
			f.result.Old.Refused = "file-limit"
			return f
		}, f206Issue{"B3", "flagged-move"}},
		{"moved-group-member", func() f206Fixture {
			f := newF206Fixture(1, 2, 0)
			f.moveFirst()
			return f
		}, f206Issue{"B4", "group-member-move"}},
		{"missing-group-member", func() f206Fixture {
			f := newF206Fixture(1, 2, 0)
			f.result.Groups[0].Added = f.result.Groups[0].Added[:1]
			return f
		}, f206Issue{"B4", "group-members"}},
		{"extra-group-member", func() f206Fixture {
			f := newF206Fixture(1, 2, 0)
			f.result.Groups[0].Added = append(f.result.Groups[0].Added, "new-extra")
			return f
		}, f206Issue{"B4", "group-members"}},
		{"omitted-rename", func() f206Fixture {
			return newF206Fixture(1, 1, 0)
		}, f206Issue{"B3", "missing-rename"}},
		{"repeated-record", func() f206Fixture {
			f := newF206Fixture(1, 2, 0)
			f.result.Groups = append(f.result.Groups, f.result.Groups[0])
			return f
		}, f206Issue{"B4", "duplicate-group"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.make()
			g := gradeF206Pair(f.pair, f.snapshot, f.expected, f.result)
			assertF206PathBars(t, g.paths, f.result.Old.Refused != "")
			if f.result.Old.Refused != "" {
				// B1/B2 do not grade a refusal. Verify that the stub's move
				// still preserves their independent path accounting.
				var paths deltaGrade
				gradeDeltaPaths(f.snapshot.old, f.snapshot.new, f.snapshot.diffA, f.result, &paths, func(string, ...any) {})
				assertF206PathBars(t, paths, false)
			}
			if !slices.Contains(g.issues, tc.want) {
				t.Fatalf("named disagreement %v missing from %v", tc.want, g.issues)
			}
			t.Logf("rejected by %s/%s with independent B1/B2 path checks clean", tc.want.Bar, tc.want.Check)
		})
	}
}

func TestLX42F206PassingGroupShapes(t *testing.T) {
	for _, shape := range []struct {
		name                    string
		removed, added, holders int
	}{
		{"one-to-two", 1, 2, 0},
		{"two-to-one", 2, 1, 0},
		{"two-to-two", 2, 2, 0},
		{"with-unchanged-holder", 1, 2, 1},
	} {
		t.Run(shape.name, func(t *testing.T) {
			f := newF206Fixture(shape.removed, shape.added, shape.holders)
			g := gradeF206Pair(f.pair, f.snapshot, f.expected, f.result)
			assertF206PathBars(t, g.paths, false)
			if len(g.issues) != 0 || g.c4 != 1 || g.c3 != 0 {
				t.Fatalf("correct group disagreed: %+v", g)
			}
		})
	}
}

func TestLX42F206GitExpectations(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := t.TempDir()
	gitBytes(t, repo, nil, "init", "--quiet")
	write := func(name string, data []byte, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(repo, name), data, mode); err != nil {
			t.Fatal(err)
		}
	}
	commit := func(message string) string {
		t.Helper()
		gitBytes(t, repo, nil, "add", "-A")
		gitBytes(t, repo, nil, "-c", "maintenance.auto=false", "-c", "gc.auto=0", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "--quiet", "-m", message)
		return strings.TrimSpace(string(gitBytes(t, repo, nil, "rev-parse", "HEAD")))
	}

	write("old-rename", []byte("rename"), 0o644)
	write("old-group", []byte("group"), 0o644)
	write("group-holder", []byte("group"), 0o644)
	write("old-copy", []byte("copy"), 0o644)
	write("copy-holder", []byte("copy"), 0o644)
	write("old-mode", []byte("mode"), 0o755)
	write("old-big", bytes.Repeat([]byte("x"), lang.DefaultMaxFileBytes+1), 0o644)
	old := commit("old")
	for _, name := range []string{"rename", "group", "copy", "mode", "big"} {
		if err := os.Rename(filepath.Join(repo, "old-"+name), filepath.Join(repo, "new-"+name)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(repo, "new-mode"), 0o644); err != nil {
		t.Fatal(err)
	}
	write("group-extra", []byte("group"), 0o644)
	next := commit("new")
	pair := f206Pair{deltaPair: deltaPair{parent: old, child: next}, selection: "clear-positive", c3: 1, c4: 1}
	snapshot := f206Snapshot{old: lsTree(t, repo, old), new: lsTree(t, repo, next),
		diffA: gitDiff(t, repo, pair.deltaPair, "--no-renames")}
	got := deriveF206Expected(t, repo, pair, snapshot)
	if len(got.identities) != 3 || got.moves[f206Move{"old-rename", "new-rename"}].Kind != "file" {
		t.Fatalf("rename, C4 and oversize identities: %+v", got)
	}
	for _, group := range got.groups {
		if group.Unchanged != 1 || !f206SamePaths(group.Added, []string{"new-group", "group-extra"}) {
			t.Fatalf("native group or holder differs: %+v", group)
		}
	}
	var oversize int
	for _, identity := range got.identities {
		if identity.Class == "C3-oversize" {
			oversize++
			if identity.Bytes != lang.DefaultMaxFileBytes+1 || identity.SHA256 != "" {
				t.Fatalf("bad oversize size or identity: %+v", identity)
			}
		}
	}
	if oversize != 1 {
		t.Fatalf("oversize identities = %d", oversize)
	}
}

func TestLX42F206Summary(t *testing.T) {
	var first []f206PairReceipt
	var second []f206RepeatReceipt
	for _, repo := range []string{"ordinary", "coverage"} {
		for i := 0; i < 4; i++ {
			isCoverage := repo == "coverage"
			first = append(first, f206PairReceipt{
				Repo: repo, Coverage: isCoverage, C3Credit: 8, C4Credit: 3,
				Paths: deltaGrade{PairsRead: 1, ReadOraclePaths: 30},
			})
			second = append(second, f206RepeatReceipt{Repo: repo, Coverage: isCoverage})
		}
	}
	first[0].Issues = append(first[0].Issues, f206Issue{"B3", "missing-rename"})
	second[len(second)-1].TimeDifference = true
	all := summarizeF206(first, second, false)
	without := summarizeF206(first, second, true)
	if all.CappedC3 != 24 || all.CappedC4 != 10 || without.CappedC3 != 12 || without.CappedC4 != 5 {
		t.Fatalf("caps or exclusion changed: all=%+v without=%+v", all, without)
	}
	if all.B3.Verdict != "FAIL" || all.B4.Verdict != "not measured" ||
		all.B5.Verdict != "time-budget difference" || without.B5.Verdict != "PASS" {
		t.Fatalf("failure, floor or budget precedence changed: all=%+v without=%+v", all, without)
	}
}

func TestLX42F206Registry(t *testing.T) {
	file := filepath.Join("..", "..", "calibration", "oracles", "git-diff", "f205-pairs.tsv")
	pairs := readF206Pairs(t, file)
	var rows []f206PairReceipt
	strata := map[string]int{}
	for _, p := range pairs {
		strata[p.selection]++
		row := f206PairReceipt{Repo: p.repo, Coverage: p.coverage, Selection: p.selection}
		if !p.flagged() {
			row.C3Credit, row.C4Credit = p.c3, p.c4
		}
		rows = append(rows, row)
	}
	if strata["clear-positive"] != 184 || strata["clear-control"] != 500 ||
		strata["flagged-positive"] != 2 || strata["flagged-control"] != 26 {
		t.Fatalf("F206 strata %v", strata)
	}
	all, without := summarizeF206(rows, nil, false), summarizeF206(rows, nil, true)
	if all.CappedC3 != 224 || all.CappedC4 != 22 || without.CappedC3 != 178 || without.CappedC4 != 17 {
		t.Fatalf("F206 registry caps: primary %+v, without the five %+v", all, without)
	}
}
