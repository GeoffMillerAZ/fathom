package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/geoffmilleraz/fathom/internal/langcapgen"
)

const (
	cellEvidencePath = "docs/bench/readings/library-excellence/lx-1-evidence.json"
	cellReportCap    = 3 * 1024
	cellTimeout      = 20 * time.Minute
)

// CellRunner runs one command in dir and returns its combined output and exit
// code. err means the command did not run to an exit.
type CellRunner func(dir string, argv []string) (out []byte, exit int, err error)

// CellGradeOptions are passed to the lang-loop comparison of a level fact.
type CellGradeOptions struct {
	OracleConfig string
	Subject      string
}

// CellGrade is one verdict. Exit is 0 for pass, 1 for a miss and 2 when the
// cell could not be graded.
type CellGrade struct {
	Exit   int
	Report string
}

// cellMiss is one mismatch class with its count and one example.
type cellMiss struct {
	class   string
	count   int
	example string
}

// cmdCellGrade is `indexbench cell-grade` (docs/design/language-bringup.md §6).
func cmdCellGrade(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("cell-grade", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "repository root")
	dialect := flags.String("dialect", "", "dialect of the cell")
	fact := flags.String("fact", "", "fact of the cell")
	config := flags.String("oracle-config", "", "local oracle runner JSON for a level fact (see lang-loop)")
	subject := flags.String("subject", "", "one local calibration subject for a level fact")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *dialect == "" || *fact == "" || flags.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: indexbench cell-grade -dialect <id> -fact <name> [-root <dir>] [-oracle-config <file>] [-subject <dir>]")
		return 2
	}
	res := GradeCell(*root, *dialect, *fact, CellGradeOptions{OracleConfig: *config, Subject: *subject}, execRunner)
	fmt.Fprint(stdout, res.Report)
	return res.Exit
}

func execRunner(dir string, argv []string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), cellTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil {
		return out, exit.ExitCode(), nil
	}
	return out, 0, err
}

// GradeCell runs the evidence tests of one proven cell. Any other state is
// unknown. A level fact, one that cites a level reading, also runs the lang-loop comparison without
// write. A known miss wins over an unknown, and an unknown wins over pass.
func GradeCell(root, dialect, fact string, opt CellGradeOptions, run CellRunner) CellGrade {
	tests, level, err := cellProof(root, dialect, fact)
	if err != nil {
		return cellReport(dialect, fact, 0, nil, []string{err.Error()})
	}
	var misses []cellMiss
	var unknown []string
	ran := 0
	dirs := make([]string, 0, len(tests))
	for d := range tests {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		names := tests[dir]
		ran += len(names)
		out, exit, err := run(root, []string{"go", "test", "-count=1", "-v", "-run", "^(" + strings.Join(names, "|") + ")$", "./" + dir})
		if err != nil {
			unknown = append(unknown, "go test did not finish in "+dir)
			continue
		}
		m, u := readGoTest(dir, names, string(out), exit)
		misses, unknown = append(misses, m...), append(unknown, u...)
	}
	if level != "" {
		argv := []string{"go", "run", "./cmd/indexbench", "lang-loop", "-cell", fact}
		if opt.OracleConfig != "" {
			argv = append(argv, "-oracle-config", opt.OracleConfig)
		}
		if opt.Subject != "" {
			argv = append(argv, "-subject", opt.Subject)
		}
		out, exit, err := run(root, append(argv, dialect))
		if err != nil {
			unknown = append(unknown, "the oracle comparison did not finish")
		} else {
			m, u := readLangLoop(string(out), exit)
			if len(m) == 0 && len(u) == 0 && !bytes.HasSuffix(out, []byte(cellConfirmation(dialect, fact, level))) {
				u = append(u, "missing confirmation for the cited measurement")
			}
			misses, unknown = append(misses, m...), append(unknown, u...)
		}
	}
	return cellReport(dialect, fact, ran, misses, unknown)
}

// cellProof returns the evidence tests of a cell by package directory, and
// the primary level reading whose oracle comparison must also run.
func cellProof(root, dialect, fact string) (map[string][]string, string, error) {
	raw, err := os.ReadFile(filepath.Join(root, cellEvidencePath))
	if err != nil {
		return nil, "", errors.New("the evidence file is not readable")
	}
	var doc struct {
		Evidence []struct {
			Dialects []string `json:"dialects"`
			Name     string   `json:"name"`
			State    string   `json:"state"`
			Reading  string   `json:"reading"`
			Evidence []struct {
				Path string `json:"path"`
				Test string `json:"test"`
			} `json:"evidence"`
		} `json:"evidence"`
	}
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, "", errors.New("the evidence file is not valid JSON")
	}
	for _, e := range doc.Evidence {
		if e.Name != fact || !slices.Contains(e.Dialects, dialect) {
			continue
		}
		tests, level := map[string][]string{}, ""
		for i, c := range e.Evidence {
			if strings.HasPrefix(c.Path, "docs/bench/readings/lang/") {
				if i != 0 || c.Test != "" {
					return nil, "", errors.New("the level evidence must be the primary reading")
				}
				level = c.Path
			}
			if c.Test != "" {
				dir := path.Dir(c.Path)
				tests[dir] = append(tests[dir], c.Test)
			}
		}
		state := e.State
		if e.Reading != "" {
			derived, err := matrixState(root, dialect, fact)
			if err != nil {
				return nil, "", err
			}
			if state != "" && state != derived {
				return nil, "", errors.New("the evidence state disagrees with the measured state")
			}
			state = derived
		}
		if state == "" {
			return nil, "", errors.New("the cell state is not known")
		}
		if state != "proven" {
			return nil, "", errors.New("the cell state is " + state)
		}
		if level != "" && !(fact == "read" && e.Reading == "level" || fact == "span" && (e.Reading == "range_counts" || e.Reading == "range_agreement")) {
			return nil, "", errors.New("the level evidence needs a typed primary reading")
		}
		if len(tests) == 0 && (level == "" || fact != "span") {
			return nil, "", errors.New("the evidence entry names no test")
		}
		for _, names := range tests {
			sort.Strings(names)
		}
		return tests, level, nil
	}
	return nil, "", errors.New("no evidence entry for this cell")
}

// matrixState uses the same readings and freshness check as
// TestCapabilitiesTableMatchesEvidence. A reading can supply the state
// even outside the level corpus. It never replaces a missing test.
func matrixState(root, dialect, fact string) (string, error) {
	measured, err := langcapgen.Generate(os.DirFS(root))
	if err != nil {
		return "", errors.New("the evidence does not generate a capability matrix")
	}
	table, err := os.ReadFile(filepath.Join(root, "pkg", "lang", "capabilities.json"))
	if err != nil || !bytes.Equal(table, measured) {
		return "", errors.New("the capability matrix is missing or stale")
	}
	var m CapabilityMatrix
	if err := json.Unmarshal(measured, &m); err != nil {
		return "", errors.New("the measured matrix is not readable")
	}
	for _, c := range m.Dialects[dialect] {
		if c.Name == fact {
			return c.State, nil
		}
	}
	return "", errors.New("the measured matrix has no matching cell")
}

var (
	goTestAt     = regexp.MustCompile(`^=== (?:RUN|CONT|NAME)\s+(\S+)`)
	goTestResult = regexp.MustCompile(`^\s*--- (PASS|FAIL|SKIP): (\S+)`)
	goTestLine   = regexp.MustCompile(`^\s+([\w.-]+_test\.go:\d+):`)
	goBuildLine  = regexp.MustCompile(`^(\S+\.go:\d+:\d+):`)
)

// readGoTest reads `go test -v` output. It keeps names and positions only.
func readGoTest(dir string, names []string, out string, exit int) (misses []cellMiss, unknown []string) {
	at := map[string]string{}
	result := map[string]string{}
	var failed, skipped, build []string
	cur, panicked := "", false
	for _, l := range strings.Split(out, "\n") {
		if m := goTestAt.FindStringSubmatch(l); m != nil {
			cur = m[1]
		} else if m := goTestResult.FindStringSubmatch(l); m != nil {
			result[m[2]] = m[1]
			switch m[1] {
			case "FAIL":
				failed = append(failed, m[2])
			case "SKIP":
				skipped = append(skipped, m[2])
			}
		} else if m := goTestLine.FindStringSubmatch(l); m != nil {
			if at[cur] == "" {
				at[cur] = dir + "/" + m[1]
			}
		} else if m := goBuildLine.FindStringSubmatch(l); m != nil {
			build = append(build, path.Base(path.Dir(m[1]))+"/"+path.Base(m[1]))
		} else if strings.HasPrefix(l, "panic:") {
			panicked = true
		}
	}
	if strings.Contains(out, "[setup failed]") {
		return nil, []string{"go test setup failed in " + dir}
	}
	sort.Strings(failed)
	sort.Strings(build)
	for _, name := range names {
		var leaves []string
		for _, f := range failed {
			parent := slices.ContainsFunc(failed, func(g string) bool { return strings.HasPrefix(g, f+"/") })
			if !parent && (f == name || strings.HasPrefix(f, name+"/")) {
				leaves = append(leaves, f)
			}
		}
		if len(leaves) == 0 {
			continue
		}
		where := at[leaves[0]]
		if where == "" {
			where = at[name]
		}
		misses = append(misses, cellMiss{name, len(leaves), strings.TrimSpace(leaves[0] + " " + where)})
	}
	switch {
	case len(misses) > 0:
	case exit != 0 && len(build) > 0:
		misses = append(misses, cellMiss{"build", len(build), build[0]})
	case exit != 0 && panicked:
		misses = append(misses, cellMiss{"panic", 1, dir})
	case exit != 0:
		unknown = append(unknown, "go test failed with no failing test in "+dir)
	}
	for _, s := range skipped {
		unknown = append(unknown, "oracle missing: "+s+" was skipped")
	}
	if exit == 0 {
		for _, name := range names {
			if result[name] == "" {
				unknown = append(unknown, "oracle missing: "+name+" did not run")
			}
		}
	}
	return misses, unknown
}

var loopClass = regexp.MustCompile(`^    (.+): (\d+)$`)

// readLangLoop reads the lang-loop summary. It reports counts and no
// positions, so the example of a level class is the regressed level.
func readLangLoop(out string, exit int) (misses []cellMiss, unknown []string) {
	regression, compared, classes := "", false, false
	var found []cellMiss
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(l, "cell unavailable: "):
			unknown = append(unknown, strings.TrimPrefix(l, "cell unavailable: "))
		case strings.HasPrefix(l, "  skip "):
			unknown = append(unknown, "oracle missing: lang-loop skipped one")
		case strings.HasPrefix(l, "  delta level_met "):
			compared = true
		case l == "  top mismatch classes:":
			classes = true
		case strings.HasPrefix(l, "regression: "):
			regression = strings.TrimPrefix(l, "regression: ")
		case classes:
			if m := loopClass.FindStringSubmatch(l); m != nil {
				n, _ := strconv.Atoi(m[2])
				found = append(found, cellMiss{class: m[1], count: n})
			} else {
				classes = false
			}
		}
	}
	switch {
	case len(unknown) > 0:
		return nil, unknown
	case compared && regression != "":
		if len(found) == 0 {
			found = []cellMiss{{class: "level regression", count: 1}}
		}
		for i := range found {
			found[i].example = regression
		}
		return found, nil
	case !compared || exit != 0:
		return nil, []string{"the oracle comparison did not compare with a committed reading"}
	}
	return nil, nil
}

// cellReport renders a verdict in at most cellReportCap bytes.
func cellReport(dialect, fact string, tests int, misses []cellMiss, unknown []string) CellGrade {
	cell := dialect + "/" + fact
	res := CellGrade{}
	var lines []string
	switch {
	case len(misses) > 0:
		res.Exit = 1
		lines = append(lines, "miss "+cell)
	case len(unknown) > 0:
		res.Exit = 2
		lines = append(lines, "unknown "+cell)
	case tests == 0:
		lines = append(lines, "pass "+cell+": 1 oracle comparison")
	default:
		lines = append(lines, fmt.Sprintf("pass %s: %d tests", cell, tests))
	}
	sort.Slice(misses, func(i, j int) bool {
		if misses[i].count != misses[j].count {
			return misses[i].count > misses[j].count
		}
		return misses[i].class < misses[j].class
	})
	for _, m := range misses[:min(len(misses), 3)] {
		lines = append(lines, firstLine(fmt.Sprintf("  %s: %d, example %s", m.class, m.count, m.example), 240))
	}
	sort.Strings(unknown)
	for _, u := range slices.Compact(unknown) {
		lines = append(lines, firstLine("  "+u, 240))
	}
	for _, l := range lines {
		if len(res.Report)+len(l)+1 > cellReportCap {
			break
		}
		res.Report += l + "\n"
	}
	return res
}
