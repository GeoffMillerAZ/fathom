package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/langbench"
	"github.com/geoffmilleraz/fathom/internal/langcapgen"
)

// Exercise both sides of the command boundary. Only the local oracle
// invocation and tracker are substituted. The stored level is deliberately
// different from the cited historical comparison.
func TestGradeCellLevelScope(t *testing.T) {
	for _, tc := range []struct {
		name string
		exit int
		want string
	}{
		{"matched", 0, "pass sample/span"},
		{"one miss", 1, "range"},
		{"smaller denominator", 2, "scope"},
		{"different checkout", 2, "scope"},
		{"missing oracle", 2, "oracle"},
		{"skip after output limit", 2, "oracle"},
		{"older output", 2, "confirmation"},
		{"uncited path", 2, "typed"},
		{"wrong primary", 2, "evidence"},
		{"unmeasured", 2, "scope"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, before := loopFixture(t)
			const citation = "docs/bench/readings/lang/baseline/sample.json"
			write := func(rel string, b []byte) {
				t.Helper()
				p := filepath.Join(root, rel)
				if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			before.Subjects[0].SHA = strings.Repeat("1", 40)
			before.Subjects[0].Counts["range_ok"] = 100
			before.Oracles = []langbench.OracleRun{{Tier: "A", Tool: "sample", Version: "1"}}
			langbench.Regrade(&before)
			b, err := langbench.MarshalReading(before)
			if err != nil {
				t.Fatal(err)
			}
			write(citation, b)
			const registry = `{
                "defaults":{"read":"not read","span":"not measured"},
                "builtin_read":{"name":"read","state":"proven","scope":"sample","reason":"read",
                    "evidence":[{"path":"p/a_test.go","test":"TestRead"}]},
                "graded_dialects":["sample"],
                "evidence":[{"dialects":["sample"],"name":"span","reading":"range_counts",
                    "scope":"sample","reason":"native spans","evidence":[
                        {"path":"docs/bench/readings/lang/baseline/sample.json"}]}]}`
			write(cellEvidencePath, []byte(registry))
			write("p/a_test.go", []byte("package p\nfunc TestRead() {}\n"))
			table, err := langcapgen.Generate(os.DirFS(root))
			if err != nil {
				t.Fatal(err)
			}
			write("pkg/lang/capabilities.json", table)
			switch tc.name {
			case "uncited path":
				write(cellEvidencePath, []byte(strings.Replace(registry, `"reading":"range_counts"`, `"state":"proven"`, 1)))
			case "wrong primary":
				write(cellEvidencePath, []byte(strings.Replace(registry, `{"path":"docs`, `{"path":"p/a_test.go","test":"TestRead"},{"path":"docs`, 1)))
			}
			after := before
			switch tc.name {
			case "one miss":
				after.Subjects[0].Counts["range_ok"] = 99
			case "smaller denominator":
				after.Subjects[0].Counts["range_eligible"] = 99
				after.Subjects[0].Counts["range_ok"] = 99
			case "unmeasured":
				delete(after.Subjects[0].Counts, "range_ok")
				delete(after.Subjects[0].Counts, "range_eligible")
			case "different checkout":
				after.Subjects[0].SHA = strings.Repeat("2", 40)
			case "missing oracle":
				after.Oracles = nil
			}
			ops := langLoopOps{
				measure: func(_ langbench.QueueEntry, _ string, work string, w io.Writer) (string, error) {
					if tc.name == "skip after output limit" {
						io.WriteString(w, strings.Repeat("completed stage\n", 22)+"skip sample / ctags: tool not installed\n")
					}
					b, err := langbench.MarshalReading(after)
					if err != nil {
						t.Fatal(err)
					}
					p := filepath.Join(work, "measured.json")
					return p, os.WriteFile(p, b, 0600)
				},
				tracker: func(string, langbench.Reading) ([]byte, error) { return []byte("tracker"), nil },
			}
			ran := 0
			grade := GradeCell(root, "sample", "span", CellGradeOptions{}, func(dir string, args []string) ([]byte, int, error) {
				ran++
				idx := slices.Index(args, "lang-loop")
				if dir != root || idx < 0 || slices.Contains(args, "-reading") || slices.Contains(args, "-write") {
					t.Fatalf("unexpected replay %v", args)
				}
				if tc.name == "older output" {
					return []byte("  delta level_met L1 -> L1; metrics: range_agreement -0.0100\n"), 0, nil
				}
				var out bytes.Buffer
				code := runLangLoop(append([]string{"-root", root}, args[idx+1:]...), &out, &out, ops)
				return out.Bytes(), code, nil
			})
			if grade.Exit != tc.exit || !strings.Contains(grade.Report, tc.want) || grade.Exit == 0 && strings.Contains(grade.Report, "0 tests") {
				t.Fatalf("want exit %d and %q, got %d %s", tc.exit, tc.want, grade.Exit, grade.Report)
			}
			if held := tc.name == "uncited path" || tc.name == "wrong primary"; (held && ran != 0) || (!held && ran != 1) {
				t.Errorf("%d commands", ran)
			}
			got, err := os.ReadFile(filepath.Join(root, citation))
			if err != nil || !bytes.Equal(got, b) {
				t.Fatal("comparison wrote its own baseline")
			}
		})
	}
}

func TestCellLoopRejectsReplayAndWrite(t *testing.T) {
	root, _ := loopFixture(t)
	for _, args := range [][]string{{"-write", "sample"}, {"sample", "WRITE=1"}, {"-reading", "recorded.json", "sample"}} {
		var errb bytes.Buffer
		code := runLangLoop(append([]string{"-root", root, "-cell", "span"}, args...), io.Discard, &errb, langLoopOps{})
		if code != 2 || !strings.Contains(errb.String(), "requires fresh evidence") {
			t.Fatalf("accepted or misrouted %v: %d %s", args, code, &errb)
		}
	}
}

func TestCellLoopCountsMustDescribeTheSubjects(t *testing.T) {
	reading := func() langbench.Reading {
		_, r := loopFixture(t)
		r.Subjects[0].SHA = strings.Repeat("a", 40)
		r.Subjects[0].Counts["range_ok"] = 100
		r.Oracles = []langbench.OracleRun{{Tier: "A", Tool: "sample", Version: "1"}}
		langbench.Regrade(&r)
		return r
	}
	for _, tc := range []struct {
		name, fact string
		change     func(*langbench.Reading)
	}{
		{"range subject", "span", func(r *langbench.Reading) { r.Subjects[0].Counts["range_ok"] = 99 }},
		{"negative", "span", func(r *langbench.Reading) { r.Subjects[0].Counts["range_ok"] = -1 }},
		{"missing recall denominator", "read", func(r *langbench.Reading) { delete(r.Subjects[0].Counts, "oracle_defs") }},
		{"no coverage", "read", func(r *langbench.Reading) { r.Subjects[0].Counts["matched"] = 0 }},
		{"wrong precision scope", "read", func(r *langbench.Reading) { r.Subjects[0].Counts["fathom_defs"] = 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, after := reading(), reading()
			if m, u := measureCellLoop(tc.fact, before, after, "", false); m != "" || u != "" {
				t.Fatalf("control: %q %q", m, u)
			}
			tc.change(&after)
			if m, u := measureCellLoop(tc.fact, before, after, "", false); m == "" && u == "" {
				t.Fatal("accepted inconsistent evidence")
			}
		})
	}
}

func TestCellSubjectMustStayClean(t *testing.T) {
	root := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s %v", args, out, err)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q")
	write("sample.go", "package a\n")
	run("add", "sample.go")
	run("-c", "user.name=Test", "-c", "user.email=test@example.org", "commit", "-qm", "test: seed a single subject")
	sha := run("rev-parse", "HEAD")
	if !cleanCellSubject(root, sha) || cleanCellSubject(root, strings.Repeat("0", 40)) {
		t.Fatal("subject revision was not bound")
	}
	write("sample.go", "package b\n")
	if cleanCellSubject(root, sha) {
		t.Fatal("same-length edit accepted")
	}
	run("add", "sample.go")
	if cleanCellSubject(root, sha) {
		t.Fatal("staged change accepted")
	}
	write("sample.go", "package a\n")
	run("add", "sample.go")
	write("extra.go", "package a\n")
	if cleanCellSubject(root, sha) {
		t.Fatal("untracked input accepted")
	}
}

func TestCellOracleBeforeMerge(t *testing.T) {
	ok := langbench.OracleRun{Tier: "A", Tool: "parser", Version: "1"}
	update, absent := ok, ok
	update.Version = "2"
	absent.Status = "unavailable: parser failed"
	noParser := langbench.OracleRun{Tier: "B", Tool: "universal-ctags", Status: "unavailable: universal-ctags has no parser for this dialect"}
	runs := []langbench.OracleRun{ok, noParser}
	if !cellOracles(runs, runs, false) || !cellOracles(runs, []langbench.OracleRun{ok}, false) {
		t.Fatal("the primary parser ran and the baseline documents that ctags has no parser")
	}
	for _, bad := range [][]langbench.OracleRun{{noParser}, {absent}, {update}, {ok, ok}, {ok, absent}, {}} {
		if cellOracles(runs, bad, false) {
			t.Fatalf("unmeasured or mismatched subject passed: %v", bad)
		}
	}
	if cellOracles(runs, runs, true) {
		t.Fatal("required oracle omitted")
	}
	if cellOracles([]langbench.OracleRun{ok}, runs, false) {
		t.Fatal("new unavailability treated as documented")
	}
	if !slices.Equal(mergeOracles([]langbench.OracleRun{ok}, []langbench.OracleRun{absent}), []langbench.OracleRun{ok}) {
		t.Fatal("the merged result no longer masks the failed subject")
	}
}

func TestCellSubjectCannotBorrowAnOracle(t *testing.T) {
	a := langbench.OracleRun{Tier: "A", Tool: "parser", Version: "1"}
	b := langbench.OracleRun{Tier: "B", Tool: "verifier", Version: "2"}
	baseline := []langbench.OracleRun{a, b}
	if !cellOracles(baseline, []langbench.OracleRun{b, a}, false) {
		t.Fatal("same tools in another order should compare")
	}
	for _, single := range baseline {
		if cellOracles(baseline, []langbench.OracleRun{single}, false) {
			t.Error("an oracle reported only on another subject could fill a silent omission")
		}
	}
}
