package main

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type member struct {
	Name, Kind, Shape string
	Line, Start, End  int
	Admitted          bool
}

type side struct {
	Src      []byte
	Members  []member
	Refused  bool
	Unusable bool
	Grammar  string
	Skip     string
}

type entry struct {
	Change, Kind, Name, Shape string
	Regions                   []string
	Before, After             []int
}

type witness struct {
	Subject, Commit, Path string
	Before, After         side
	Entries               []entry
	Equal                 []entry
	Repeat                [2]int
	RepeatIDs             []struct{ Kind, Name string } `json:"repeat_ids"`
	KindBoundaries        []struct{ Kind, Name string } `json:"kind_boundaries"`
	Seeded                bool
	CoverageResiduals     map[string][2]int `json:"coverage_residuals"`
}

type problem struct {
	Subject, Commit, Path, Issue, Detail string
	Seeded                               bool
}

type tally struct {
	Files, Seeded, NativeAdmitted, NativeWithheld                   int
	NativeReadRefusals, ResidualOnly                                int
	History, ContextOnly, SeededContextOnly                         map[string]int
	Orphans, Defects                                                map[string]int
	RepeatedExpected, RepeatedObserved, RepeatedOutsideC1           [2]int
	KindBoundaries                                                  int
	Residuals                                                       map[string][2]int
	Problems                                                        []problem `json:"-"`
	PrivateCases                                                    int
	PrivateSHA256                                                   string
	SkippedRevisions                                                int
	SkipBefore, SkipAfter                                           map[string]int
	RefusalsBySubject                                               map[string]refusal
	GrammarBefore, GrammarAfter                                     map[string]int
	HistoryPopulation, HistoryEntryEndpoints, HistoryEqualEndpoints [2]int
	HistoryCoverageResiduals                                        map[string][2]int
}

type refusal struct {
	Before, After, Files, FilesWithEntries, Entries                 int
	ExtractErrorsBefore, ExtractErrorsAfter, FilesWithExtractErrors int
}

func fresh() tally {
	return tally{History: map[string]int{}, ContextOnly: map[string]int{}, SeededContextOnly: map[string]int{},
		HistoryCoverageResiduals: map[string][2]int{}, RefusalsBySubject: map[string]refusal{}, GrammarBefore: map[string]int{}, GrammarAfter: map[string]int{}, Residuals: map[string][2]int{}, Orphans: map[string]int{}, Defects: map[string]int{}, Problems: []problem{}, SkipBefore: map[string]int{}, SkipAfter: map[string]int{}}
}

func (s *tally) fail(w witness, issue, detail string) {
	s.Defects[issue]++
	s.Problems = append(s.Problems, problem{w.Subject, w.Commit, w.Path, issue, detail, w.Seeded})
}

type identity struct{ kind, name string }

type spanID struct {
	identity
	start, end int
}

type lineID struct {
	identity
	line int
}

func publish(s *lang.Symbol) bool {
	return s != nil && s.Node != nil && s.SignatureFingerprint != "" && s.BodyFingerprint != "" &&
		s.ContextFingerprint != "" && s.FingerprintWithheld == ""
}

func (s *tally) gradeMembers(w witness, contract side, actual lang.Result, label string) {
	exactRows := map[spanID][]int{}
	withheldRows := map[lineID][]int{}
	for i := range actual.Symbols {
		symbol := &actual.Symbols[i]
		identity := identity{symbol.Kind, symbol.Name}
		if publish(symbol) {
			key := spanID{identity, symbol.Node.StartByte, symbol.Node.EndByte}
			exactRows[key] = append(exactRows[key], i)
		} else {
			key := lineID{identity, symbol.Line}
			withheldRows[key] = append(withheldRows[key], i)
		}
	}
	matched := make([]bool, len(actual.Symbols))
	for _, m := range contract.Members {
		id := identity{m.Kind, m.Name}
		var seen []int
		issue := "missing-withheld-member"
		if m.Admitted {
			s.NativeAdmitted++
			issue = "missing-admitted-span"
			seen = exactRows[spanID{id, m.Start, m.End}]
		} else {
			s.NativeWithheld++
			seen = withheldRows[lineID{id, m.Line}]
		}
		if len(seen) != 1 || matched[seen[0]] {
			s.fail(w, issue, label+":"+m.Kind+":"+m.Name+":"+strconv.Itoa(m.Line))
			continue
		}
		matched[seen[0]] = true
	}
	for i, symbol := range actual.Symbols {
		if !matched[i] {
			if publish(&symbol) {
				s.fail(w, "unexpected-admitted-span", label+":"+symbol.Kind+":"+symbol.Name+":"+strconv.Itoa(symbol.Line))
			}
			s.Orphans[symbol.Kind]++
		}
	}
}

func symbolSpan(s *lang.Symbol) []int {
	if s == nil || s.Node == nil {
		return nil
	}
	return []int{s.Node.StartByte, s.Node.EndByte}
}

func regionChanges(before, after *lang.Symbol) []string {
	var changed []string
	if before == nil || after == nil {
		return changed
	}
	if before.BodyFingerprint != after.BodyFingerprint {
		changed = append(changed, "body")
	}
	if before.ContextFingerprint != after.ContextFingerprint {
		changed = append(changed, "context")
	}
	if before.SignatureFingerprint != after.SignatureFingerprint {
		changed = append(changed, "signature")
	}
	return changed
}

func (s *tally) gradeDelta(w witness, doc view.DeltaDoc, counts [2]map[identity]int) {
	witnessedRepeats := make(map[identity]bool, len(w.RepeatIDs))
	for _, row := range w.RepeatIDs {
		witnessedRepeats[identity{row.Kind, row.Name}] = true
	}
	repeatCounts := [2]int{}
	seenRepeats := [2]int{}
	for i, side := range counts {
		for key, count := range side {
			if count > 1 || counts[1-i][key] > 1 {
				repeatCounts[i] += count
				if witnessedRepeats[key] {
					seenRepeats[i] += count
				}
			}
		}
	}
	if w.Before.Unusable || w.After.Unusable {
		repeatCounts, seenRepeats = [2]int{}, [2]int{}
	}
	if seenRepeats[0] < w.Repeat[0] || seenRepeats[1] < w.Repeat[1] {
		s.fail(w, "missing-native-repeat", "")
	}
	s.KindBoundaries += len(w.KindBoundaries)
	expected := map[identity]entry{}
	for _, item := range w.Entries {
		key := identity{item.Kind, item.Name}
		if _, exists := expected[key]; exists {
			log.Fatal("duplicate native entry")
		}
		expected[key] = item
	}
	if w.Before.Unusable || w.After.Unusable {
		if len(doc.Entries) > 0 {
			s.fail(w, "entry-from-unusable-side", "")
		}
	}
	base := path.Base(strings.ReplaceAll(w.Path, "\\", "/"))
	owner := strings.TrimSuffix(base, path.Ext(base))
	seen := map[identity]bool{}
	for _, item := range doc.Entries {
		id := item.Identity
		key := identity{id.Kind, id.Name}
		detail := id.Kind + ":" + id.Name
		if witnessedRepeats[key] || counts[0][key] > 1 || counts[1][key] > 1 {
			s.fail(w, "entry-in-repeat", detail)
		}
		if seen[key] {
			s.fail(w, "duplicate-entry", detail)
			continue
		}
		seen[key] = true
		want, ok := expected[key]
		if !ok || id.Dialect != "python" || id.Owner != owner || id.Occurrence != 1 {
			s.fail(w, "false-entry", detail)
			continue
		}
		if item.Kind != want.Change {
			s.fail(w, "wrong-entry-kind", detail)
		}
		if !slices.Equal(symbolSpan(item.Before), want.Before) || !slices.Equal(symbolSpan(item.After), want.After) {
			s.fail(w, "wrong-entry-span", detail)
		}
		if !slices.Equal(regionChanges(item.Before, item.After), want.Regions) {
			s.fail(w, "wrong-entry-region", detail)
		}
	}
	for key := range expected {
		if !seen[key] {
			s.fail(w, "missing-entry", key.kind+":"+key.name)
		}
	}
	repeated := [2]int{}
	module := false
	var kindBoundary [2]int
	for _, row := range doc.Residuals {
		key := row.Record + ":" + row.Reason
		combined := s.Residuals[key]
		s.Residuals[key] = [2]int{combined[0] + row.Before, combined[1] + row.After}
		if row.Record == "symbol" && row.Reason == "kind-changed" {
			kindBoundary[0] += row.Before
			kindBoundary[1] += row.After
		}
		if row.Record == "symbol" && row.Reason == "unknown-occurrence" {
			repeated[0] += row.Before
			repeated[1] += row.After
		}
		if row.Record == "<module>" && row.Reason == "outside-exact-scope" {
			module = true
		}
	}
	if !module {
		s.fail(w, "missing-module-residual", "")
	}
	// The native partition counts admitted-side endpoints. Another kind
	// may be outside its scope or already covered by a repeat residual.
	wantBoundary := w.CoverageResiduals["kind-changed"]
	if kindBoundary[0] < wantBoundary[0] || kindBoundary[1] < wantBoundary[1] {
		s.fail(w, "missing-kind-boundary-residual", "")
	}
	if repeated != repeatCounts {
		s.fail(w, "repeat-residual-mismatch",
			strconv.Itoa(repeated[0])+"/"+strconv.Itoa(repeated[1])+" expected "+
				strconv.Itoa(repeatCounts[0])+"/"+strconv.Itoa(repeatCounts[1]))
	}
	for i := range repeated {
		s.RepeatedExpected[i] += w.Repeat[i]
		s.RepeatedObserved[i] += repeated[i]
		s.RepeatedOutsideC1[i] += repeatCounts[i] - w.Repeat[i]
	}
}

type extractionReader interface {
	Extract(context.Context, lang.File) (lang.Result, error)
}

func skipEvidence(result lang.Result) []string {
	var fields []string
	if len(result.Symbols) > 0 {
		fields = append(fields, "symbols")
	}
	if len(result.Facts) > 0 {
		fields = append(fields, "facts")
	}
	if len(result.References) > 0 {
		fields = append(fields, "references")
	}
	if len(result.Unresolved) > 0 {
		fields = append(fields, "unresolved")
	}
	if len(result.Notes) > 0 {
		fields = append(fields, "notes")
	}
	if result.Dialect != "" {
		fields = append(fields, "dialect")
	}
	if result.Level != "" {
		fields = append(fields, "level")
	}
	if result.Incomplete {
		fields = append(fields, "incomplete")
	}
	return fields
}

func (s *tally) checkSkip(w witness, label string, expected string, report lang.Result, readErr error) bool {
	if expected == "" && report.Skipped == "" {
		return false
	}
	var observed string
	switch report.Skipped {
	case "binary", "oversize", "generated", "ambiguous", "unclassified", "no-extractor", "deadline", "not-linked":
		observed = report.Skipped
	case "":
		observed = "read"
	default:
		observed = "other-skip"
	}
	if readErr != nil {
		observed = "error"
	} else if report.Incomplete {
		observed = "incomplete"
	}
	detail := label + ":expected=" + expected + ":observed=" + observed
	if expected == "" {
		s.fail(w, "unexpected-product-skip", detail)
	} else if readErr == nil && report.Skipped == "" && report.Dialect == "python" && !report.Incomplete {
		s.fail(w, "predicted-skip-was-read", detail)
	} else if fields := skipEvidence(report); readErr != nil || report.Skipped != expected || len(fields) != 0 {
		s.fail(w, "wrong-skip-outcome", detail+":evidence="+strings.Join(fields, ","))
	}
	return true
}

func consume(ctx context.Context, reader extractionReader, w witness, result *tally) {
	read := func(raw []byte) (lang.Result, error) {
		if len(raw) == 0 {
			return lang.Result{}, nil
		}
		return reader.Extract(ctx, lang.File{Path: w.Path, Src: raw})
	}
	before, beforeErr := read(w.Before.Src)
	after, afterErr := read(w.After.Src)
	beforeSkip := result.checkSkip(w, "before", w.Before.Skip, before, beforeErr)
	afterSkip := result.checkSkip(w, "after", w.After.Skip, after, afterErr)
	if w.Before.Skip != "" {
		result.SkipBefore[w.Before.Skip]++
	}
	if w.After.Skip != "" {
		result.SkipAfter[w.After.Skip]++
	}
	if w.Before.Skip != "" || w.After.Skip != "" {
		result.SkippedRevisions++
		return
	}
	result.GrammarBefore[w.Before.Grammar]++
	result.GrammarAfter[w.After.Grammar]++

	var doc view.DeltaDoc
	if !beforeSkip && !afterSkip && beforeErr == nil && afterErr == nil {
		doc = view.Delta(w.Path, before, after, view.Sources{Before: w.Before.Src, After: w.After.Src})
	}
	// H4 counts native refusals independently of a product skip mismatch.
	if w.Before.Refused || w.After.Refused {
		result.recordRefusal(w, doc, beforeErr, afterErr)
		return
	}
	if beforeSkip || afterSkip {
		return
	}
	badBefore := beforeErr != nil || before.Incomplete || len(w.Before.Src) != 0 && before.Dialect != "python"
	badAfter := afterErr != nil || after.Incomplete || len(w.After.Src) != 0 && after.Dialect != "python"
	if badBefore {
		result.fail(w, "incomplete-reader-outcome", "before")
	}
	if badAfter {
		result.fail(w, "incomplete-reader-outcome", "after")
	}
	if badBefore || badAfter {
		return
	}
	if w.Seeded {
		result.Seeded++
	} else {
		result.Files++
	}
	result.gradeMembers(w, w.Before, before, "before")
	result.gradeMembers(w, w.After, after, "after")
	counts := [2]map[identity]int{{}, {}}
	for i, side := range []lang.Result{before, after} {
		for _, symbol := range side.Symbols {
			if symbol.Kind != "" && symbol.Name != "" && symbol.Package != "" &&
				symbol.Key == symbol.Package+"."+symbol.Name {
				counts[i][identity{symbol.Kind, symbol.Name}]++
			}
		}
	}
	result.gradeDelta(w, doc, counts)
	result.gradeCoverage(w, doc, before, after)
	if !w.Seeded && len(doc.Entries) == 0 {
		result.ResidualOnly++
	}
	for _, e := range w.Entries {
		if !w.Seeded {
			result.History[e.Change+":"+e.Shape]++
		}
		if slices.Equal(e.Regions, []string{"context"}) {
			if w.Seeded {
				result.SeededContextOnly[e.Shape]++
			} else {
				result.ContextOnly[e.Shape]++
			}
		}
	}
}

func (s *tally) recordRefusal(w witness, doc view.DeltaDoc, beforeErr, afterErr error) {
	s.NativeReadRefusals++
	excluded := s.RefusalsBySubject[w.Subject]
	excluded.Files++
	if w.Before.Refused {
		excluded.Before++
	}
	if w.After.Refused {
		excluded.After++
	}
	if len(doc.Entries) > 0 {
		excluded.FilesWithEntries++
		excluded.Entries += len(doc.Entries)
	}
	if beforeErr != nil {
		excluded.ExtractErrorsBefore++
	}
	if afterErr != nil {
		excluded.ExtractErrorsAfter++
	}
	if beforeErr != nil || afterErr != nil {
		excluded.FilesWithExtractErrors++
	}
	s.RefusalsBySubject[w.Subject] = excluded
}

func (s *tally) gradeCoverage(w witness, doc view.DeltaDoc, before, after lang.Result) {
	var entries, equal [2]int
	changed := map[identity]bool{}
	for _, e := range doc.Entries {
		changed[identity{e.Identity.Kind, e.Identity.Name}] = true
		if e.Before != nil {
			entries[0]++
		}
		if e.After != nil {
			entries[1]++
		}
	}
	index := [2]map[spanID]*lang.Symbol{{}, {}}
	for i, result := range []lang.Result{before, after} {
		for j := range result.Symbols {
			symbol := &result.Symbols[j]
			if publish(symbol) {
				key := spanID{identity{symbol.Kind, symbol.Name}, symbol.Node.StartByte, symbol.Node.EndByte}
				index[i][key] = symbol
			}
		}
	}
	for _, e := range w.Equal {
		key := identity{e.Kind, e.Name}
		left := index[0][spanID{key, e.Before[0], e.Before[1]}]
		right := index[1][spanID{key, e.After[0], e.After[1]}]
		if left == nil || right == nil || changed[key] || len(regionChanges(left, right)) != 0 {
			s.fail(w, "invalid-equal-pair", e.Kind+":"+e.Name)
			continue
		}
		equal[0]++
		equal[1]++
	}
	var residuals [2]int
	for reason, pair := range w.CoverageResiduals {
		for i, count := range pair {
			residuals[i] += count
		}
		if !w.Seeded {
			old := s.HistoryCoverageResiduals[reason]
			s.HistoryCoverageResiduals[reason] = [2]int{old[0] + pair[0], old[1] + pair[1]}
		}
	}
	for i, total := range []int{len(w.Before.Members), len(w.After.Members)} {
		if entries[i]+equal[i]+residuals[i] != total {
			s.fail(w, "coverage-partition-mismatch", strconv.Itoa(i))
		}
		if !w.Seeded {
			s.HistoryPopulation[i] += total
			s.HistoryEntryEndpoints[i] += entries[i]
			s.HistoryEqualEndpoints[i] += equal[i]
		}
	}
}

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: grade witness.jsonl.gz private-cases.json")
	}
	file, err := os.Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	input, err := gzip.NewReader(file)
	if err != nil {
		log.Fatal(err)
	}
	defer input.Close()
	reader, err := lang.New()
	if err != nil {
		log.Fatal(err)
	}
	defer reader.Close()
	dec := json.NewDecoder(input)
	result := fresh()
	for {
		var site witness
		err := dec.Decode(&site)
		if err == io.EOF {
			break
		}
		if err != nil {
			log.Fatal(err)
		}
		consume(context.Background(), reader, site, &result)
	}
	private, err := os.OpenFile(os.Args[2], os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		log.Fatal(err)
	}
	digest := sha256.New()
	if err := json.NewEncoder(io.MultiWriter(private, digest)).Encode(result.Problems); err != nil {
		log.Fatal(err)
	}
	if err := private.Close(); err != nil {
		log.Fatal(err)
	}
	result.PrivateCases = len(result.Problems)
	result.PrivateSHA256 = fmt.Sprintf("%x", digest.Sum(nil))
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	if err := out.Encode(result); err != nil {
		log.Fatal(err)
	}
	if len(result.Defects) != 0 {
		log.Fatal("native comparison disagreements")
	}
	if 100*result.NativeReadRefusals > 2*(result.Files+result.NativeReadRefusals) {
		log.Fatal("H4 inconclusive: more than 2 percent of revisions excluded")
	}
}
