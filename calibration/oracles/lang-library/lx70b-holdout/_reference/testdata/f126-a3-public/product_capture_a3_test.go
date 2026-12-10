package deps

// Test-only one-shot F113 product capture. Copy into pkg/lang/deps of an
// isolated exact candidate with both reviewed visibility diffs applied.

import (
	"encoding/json"
	"errors"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type lx70bHoldSubject struct {
	Name, Root, Provider string
}

type lx70bHoldProductJob struct {
	Subjects []lx70bHoldSubject
	Receipt  string
}

type lx70bHoldProductPair struct {
	File, Import, Directory, Class string
	Names                          []string
	Blank                          int
	Observed                       bool
}

type lx70bHoldProductSubject struct {
	Name, Provider, Module, CheckVerdict, Withheld string
	Complete                                      bool
	Pairs                                         []lx70bHoldProductPair
	Published, Observed                           []NeedsGoPackageExposure
	StoppersByCause                               map[string]int
	Error                                         string
}

type lx70bHoldProductReceipt struct {
	Subjects []lx70bHoldProductSubject
}

// The raw population is the development count's import-decision population,
// including its exact bounded-failure supplement. needsRead is called once;
// Needs merely forwards its report, so this captures the public result and
// raw denominator from the same product computation.
func lx70bHoldRawPairs(fsys fs.FS, report NeedsReport, decisions []needsDecision,
	observed map[[2]string]lx70bHoldProductPair) ([]lx70bHoldProductPair, error) {
	consumer := func(dir string) bool { return !needsUnder(dir, report.Provider) }
	provider := func(dir string) bool { return needsUnder(dir, report.Provider) }
	index := map[[2]string]lx70bHoldProductPair{}
	for _, d := range decisions {
		if d.From.Kind != NeedsImport || !consumer(path.Dir(d.From.File)) {
			continue
		}
		suffix, inside := needsSuffix(d.Target, report.Module)
		dir := path.Join(".", suffix)
		if !inside || !provider(dir) {
			continue
		}
		key := [2]string{d.From.File, dir}
		if _, exists := index[key]; exists {
			continue
		}
		row, exists := observed[key]
		if !exists {
			row = lx70bHoldProductPair{File: key[0], Import: d.Target,
				Directory: key[1], Class: "reader-unresolved"}
		}
		index[key] = row
	}
	for _, stop := range report.Stoppers {
		if !strings.HasSuffix(stop.File, ".go") || !consumer(path.Dir(stop.File)) ||
			(stop.Cause != NeedsU1Parse && stop.Cause != NeedsU6Unread && stop.Cause != NeedsU7Limit) {
			continue
		}
		src, err := fs.ReadFile(fsys, stop.File)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
		if admitted, _ := goUnionAdmits(src); !admitted {
			continue
		}
		parsed, _ := parser.ParseFile(token.NewFileSet(), stop.File, src,
			parser.ImportsOnly|parser.SkipObjectResolution)
		if parsed == nil {
			continue
		}
		for _, spec := range parsed.Imports {
			raw, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				continue
			}
			suffix, inside := needsSuffix(raw, report.Module)
			dir := path.Join(".", suffix)
			key := [2]string{stop.File, dir}
			if _, exists := index[key]; exists || !inside || !provider(dir) {
				continue
			}
			class := "reader-unresolved"
			if stop.Cause == NeedsU1Parse {
				class = "parse-error"
			}
			index[key] = lx70bHoldProductPair{File: key[0], Import: raw,
				Directory: key[1], Class: class}
		}
	}
	for key := range observed {
		if _, exists := index[key]; !exists {
			return nil, errors.New("observed exposure pair absent from raw decisions")
		}
	}
	rows := make([]lx70bHoldProductPair, 0, len(index))
	for _, pair := range index {
		rows = append(rows, pair)
	}
	slices.SortFunc(rows, func(a, b lx70bHoldProductPair) int {
		if a.File != b.File {
			return strings.Compare(a.File, b.File)
		}
		return strings.Compare(a.Directory, b.Directory)
	})
	return rows, nil
}

func TestLX70BHoldoutProductCapture(t *testing.T) {
	jobfile := os.Getenv("FATHOM_LX70B_HOLD_PRODUCT_JOB")
	if jobfile == "" {
		t.Skip("opt-in LX-70b holdout capture")
	}
	buf, err := os.ReadFile(jobfile)
	if err != nil {
		t.Fatal(err)
	}
	var job lx70bHoldProductJob
	if err := json.Unmarshal(buf, &job); err != nil {
		t.Fatal(err)
	}
	if len(job.Subjects) != 4 || job.Receipt == "" {
		t.Fatal("expected exactly four registered subjects and a receipt")
	}
	result := lx70bHoldProductReceipt{Subjects: []lx70bHoldProductSubject{}}
	for _, subject := range job.Subjects {
		seen := map[[2]string]lx70bHoldProductPair{}
		duplicate := false
		lx70bProductRows = nil
		lx70bProductObserver = func(imp needsGoExposureImport, names map[string]bool, blank int, reason string) {
			class := reason
			if reason == "" {
				class = "qualified"
				if blank > 0 && len(names) == 0 {
					class = "side-effect"
				}
			}
			pair := lx70bHoldProductPair{File: imp.file, Import: imp.importPath,
				Directory: imp.directory, Class: class, Blank: blank, Observed: true}
			if reason == "" {
				pair.Names = slices.AppendSeq([]string{}, maps.Keys(names))
				slices.Sort(pair.Names)
			}
			key := [2]string{imp.file, imp.directory}
			if _, exists := seen[key]; exists {
				duplicate = true
			}
			seen[key] = pair
		}
		opt := NeedsOptions{Provider: subject.Provider, Check: true, Exposure: true}
		fsys := os.DirFS(subject.Root)
		report, decisions, readErr := needsRead(t.Context(), fsys, opt)
		lx70bProductObserver = nil
		row := lx70bHoldProductSubject{Name: subject.Name, Provider: subject.Provider,
			Module: report.Module, Complete: report.Complete,
			Pairs: []lx70bHoldProductPair{}, StoppersByCause: map[string]int{}}
		if duplicate {
			row.Error = "duplicate observed file/package pair"
		}
		if readErr != nil {
			row.Error = readErr.Error()
		}
		if report.Check != nil {
			row.CheckVerdict = report.Check.Verdict
		} else {
			row.Error = "check missing"
		}
		if report.Exposure != nil {
			row.Withheld = report.Exposure.Withheld
			row.Published = report.Exposure.GoPackages
			if row.Withheld != "" && len(row.Published) != 0 {
				row.Error = "withheld report published package names"
			}
			if row.Withheld != "" {
				row.Observed = lx70bProductRows
			} else {
				row.Observed = row.Published
			}
		} else {
			row.Error = "exposure missing"
		}
		lx70bProductRows = nil
		for _, stop := range report.Stoppers {
			row.StoppersByCause[stop.Cause]++
		}
		var populationErr error
		row.Pairs, populationErr = lx70bHoldRawPairs(fsys, report, decisions, seen)
		if populationErr != nil {
			row.Error = populationErr.Error()
		}
		result.Subjects = append(result.Subjects, row)
		t.Logf("%s: %d observed pairs, withheld=%q", subject.Name, len(row.Pairs), row.Withheld)
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Clean(job.Receipt), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	count, err := file.Write(data)
	if err == nil && count != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	for _, row := range result.Subjects {
		if row.Error != "" {
			t.Errorf("%s: product capture failed: %s", row.Name, row.Error)
		}
	}
}
