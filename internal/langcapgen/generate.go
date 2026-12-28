// Package langcapgen builds the standalone capability table from committed
// evidence. It is used by go generate and tests, outside the reader closure.
package langcapgen

import (
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const inputPath = "docs/bench/readings/library-excellence/lx-1-evidence.json"

type citation struct {
	Path string `json:"path"`
	Test string `json:"test,omitempty"`
}

type coverage struct {
	Measure     string  `json:"measure"`
	Numerator   int     `json:"numerator"`
	Denominator int     `json:"denominator"`
	Share       float64 `json:"share"`
	OracleTier  string  `json:"oracle_tier,omitempty"`
}

type fact struct {
	Name     string     `json:"name"`
	State    string     `json:"state"`
	Reason   string     `json:"reason"`
	Scope    string     `json:"scope,omitempty"`
	Coverage *coverage  `json:"coverage,omitempty"`
	Evidence []citation `json:"evidence,omitempty"`
}

type view struct {
	Name     string     `json:"name"`
	Needs    []string   `json:"needs"`
	AnyOf    [][]string `json:"any_of,omitempty"`
	Delivery string     `json:"delivery"`
}

// verbList names the verbs with no view, which share one reason.
type verbList struct {
	Reason string   `json:"reason"`
	Names  []string `json:"names"`
}

type verb struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type ring struct {
	Number   int      `json:"number"`
	Dialects []string `json:"dialects"`
}

type rule struct {
	fact
	Dialects      []string `json:"dialects"`
	Reading       string   `json:"reading"`
	CountMatch    string   `json:"count_match"`
	DecidingInput string   `json:"deciding_input,omitempty"`
	// OpenPart names what a reading did not measure. It holds a cell at partial
	// where every measured record agreed.
	OpenPart string `json:"open_part,omitempty"`
}

type registry struct {
	Defaults         map[string]string `json:"defaults"`
	BuiltinRead      fact              `json:"builtin_read"`
	Rings            []ring            `json:"rings"`
	OptionalDialects []string          `json:"optional_dialects"`
	// GradedDialects lie outside the rings and have a graded fact. Their other
	// facts and view caps stay those of a dialect without a table entry.
	GradedDialects []string       `json:"graded_dialects,omitempty"`
	Views          []view         `json:"views"`
	Evidence       []rule         `json:"evidence"`
	ViewEvidence   []viewEvidence `json:"view_evidence,omitempty"`
	ViewFallback   []viewFallback `json:"view_fallback,omitempty"`

	VerbsWithoutView verbList `json:"verbs_without_view"`
}

type table struct {
	Facts    []string          `json:"facts"`
	Rings    []ring            `json:"rings"`
	Views    []view            `json:"views"`
	Defaults []fact            `json:"defaults"`
	Builtin  []fact            `json:"builtin"`
	Dialects map[string][]fact `json:"dialects"`

	GradedDialects []string                  `json:"graded_dialects,omitempty"`
	ViewEvidence   map[string][]viewEvidence `json:"view_evidence,omitempty"`
	ViewFallback   map[string]viewFallback   `json:"view_fallback,omitempty"`

	VerbsWithoutView []verb `json:"verbs_without_view,omitempty"`
}

// resolveVerbs sorts the verbs with no view and gives each the shared reason.
func resolveVerbs(views []view, list verbList) ([]verb, error) {
	names := slices.Sorted(slices.Values(list.Names))
	if len(names) > 0 && strings.TrimSpace(list.Reason) == "" {
		return nil, fmt.Errorf("verbs without a view need a reason")
	}
	var out []verb
	for i, name := range names {
		if name == "" || i > 0 && names[i-1] == name || slices.ContainsFunc(views, func(v view) bool { return v.Name == name }) {
			return nil, fmt.Errorf("invalid verb without a view %q", name)
		}
		out = append(out, verb{name, list.Reason})
	}
	return out, nil
}

// Generate reads named inputs relative to the repository root, with no
// dependency on subject checkouts or the production reader.
func Generate(root fs.FS) ([]byte, error) {
	read := func(path string) ([]byte, error) { return fs.ReadFile(root, path) }
	input, err := decodeFile[registry](read, inputPath)
	if err != nil {
		return nil, err
	}
	out, err := build(read, input)
	if err != nil {
		return nil, err
	}
	return marshalTable(out)
}

func marshalTable(out table) ([]byte, error) {
	b, err := json.MarshalIndent(out, "", "  ")
	return append(b, '\n'), err
}

func build(read readSource, input registry) (table, error) {
	out := table{Rings: input.Rings, Views: input.Views, Dialects: map[string][]fact{}}
	for name := range input.Defaults {
		out.Facts = append(out.Facts, name)
	}
	slices.Sort(out.Facts)
	for _, name := range out.Facts {
		if strings.TrimSpace(input.Defaults[name]) == "" {
			return out, fmt.Errorf("%s: missing default reason", name)
		}
		out.Defaults = append(out.Defaults, fact{Name: name, State: "unmeasured", Reason: input.Defaults[name]})
	}
	idx := slices.Index(out.Facts, "read")
	if idx < 0 || input.BuiltinRead.Name != "read" || input.BuiltinRead.State != "proven" {
		return out, fmt.Errorf("missing built-in read proof")
	}
	builtin, err := resolve(read, rule{fact: input.BuiltinRead})
	if err != nil {
		return out, fmt.Errorf("built-in read proof: %w", err)
	}
	out.Builtin = slices.Clone(out.Defaults)
	out.Builtin[idx] = builtin
	for _, r := range out.Rings {
		slices.Sort(r.Dialects)
		for _, id := range r.Dialects {
			if out.Dialects[id] != nil {
				return out, fmt.Errorf("repeated ring dialect %q", id)
			}
			out.Dialects[id] = slices.Clone(out.Builtin)
		}
	}
	for _, id := range input.OptionalDialects {
		if id == "" || out.Dialects[id] != nil {
			return out, fmt.Errorf("invalid optional dialect %q", id)
		}
		out.Dialects[id] = slices.Clone(out.Defaults)
	}
	out.GradedDialects = slices.Clone(input.GradedDialects)
	slices.Sort(out.GradedDialects)
	for _, id := range out.GradedDialects {
		if id == "" || out.Dialects[id] != nil {
			return out, fmt.Errorf("invalid graded dialect %q", id)
		}
		out.Dialects[id] = slices.Clone(out.Builtin)
	}
	seen := map[[2]string]bool{}
	for _, r := range input.Evidence {
		idx := slices.Index(out.Facts, r.Name)
		if idx < 0 || len(r.Dialects) == 0 {
			return out, fmt.Errorf("invalid evidence rule for %q", r.Name)
		}
		f, err := resolve(read, r)
		if err != nil {
			return out, fmt.Errorf("%v/%s: %w", r.Dialects, r.Name, err)
		}
		for _, id := range r.Dialects {
			key := [2]string{id, r.Name}
			if out.Dialects[id] == nil || seen[key] {
				return out, fmt.Errorf("%s/%s: unknown dialect or duplicate evidence", id, r.Name)
			}
			seen[key] = true
			out.Dialects[id][idx] = f
		}
	}
	if err := validateViews(out.Views, out.Facts); err != nil {
		return out, err
	}
	if out.VerbsWithoutView, err = resolveVerbs(out.Views, input.VerbsWithoutView); err != nil {
		return out, err
	}
	if out.ViewEvidence, err = resolveViewEvidence(read, out.Views, out.Dialects, input.ViewEvidence); err != nil {
		return out, err
	}
	if out.ViewFallback, err = resolveViewFallback(out.Views, input.ViewFallback, input.ViewEvidence); err != nil {
		return out, err
	}
	return out, nil
}

func resolve(read readSource, r rule) (fact, error) {
	f := r.fact
	if f.Coverage != nil {
		return f, fmt.Errorf("use a reading for coverage")
	}
	if strings.TrimSpace(f.Reason) == "" {
		return f, fmt.Errorf("missing reason")
	}
	if r.Reading != "" {
		var measured []string
		switch r.Reading {
		case "level":
			measured = []string{"read"}
		case "range_agreement", "range_counts":
			measured = []string{"span"}
		case "complete_files":
			measured = []string{"deps"}
		case "fingerprint_eligible_symbols":
			measured = []string{"fingerprint"}
		case "record_agreement_files":
			measured = []string{"inputs", "links", "refline", "unresolved", "resources", "docspan"}
		case "resolved_link_sites":
			measured = []string{"links"}
		case "syntax_check":
			measured = []string{"check"}
		case "unit_directories":
			measured = []string{"unit"}
		case "part_records":
			measured = []string{"deps", "links", "signature"}
		default:
			return f, fmt.Errorf("unknown reading metric %q", r.Reading)
		}
		if !slices.Contains(measured, f.Name) {
			return f, fmt.Errorf("%s measures %s, not %s", r.Reading, strings.Join(measured, ", "), f.Name)
		}
		if len(f.Evidence) == 0 || f.Evidence[0].Test != "" || !isReading(f.Evidence[0].Path) {
			return f, fmt.Errorf("metric needs a primary reading as its first citation")
		}
		b, err := read(f.Evidence[0].Path)
		if err != nil {
			return f, err
		}
		switch r.Reading {
		case "level":
			err = levelProof(b, r.Dialects)
		case "range_agreement", "range_counts":
			f.Coverage, err = spanCoverage(b, r.Dialects, r.Reading == "range_counts")
			if err == nil {
				f.State = "proven"
				if f.Coverage.Numerator < f.Coverage.Denominator {
					f.State = "partial"
				}
			}
		case "complete_files":
			f.Coverage, err = fileCoverage(b, r.CountMatch)
		case "fingerprint_eligible_symbols":
			f.Coverage, err = fingerprintEligibleSymbolsCoverage(b, r.CountMatch)
		case "record_agreement_files":
			var exclusions string
			f.Coverage, exclusions, err = recordAgreementCoverage(b, r.CountMatch)
			f.Reason += exclusions
		case "syntax_check":
			receipt, readErr := read(strings.TrimSuffix(f.Evidence[0].Path, ".md") + "-cases.json")
			if readErr != nil {
				return f, readErr
			}
			f.Coverage, f.State, f.Reason, err = resolveSyntaxCheck(b, receipt, r.Dialects, f.Reason)
		case "unit_directories":
			f.Coverage, err = unitCoverage(b, r.CountMatch)
		case "part_records":
			f.Coverage, err = partCoverage(b, r.CountMatch)
		case "resolved_link_sites":
			var residue string
			f.Coverage, residue, err = resolvedLinkSitesCoverage(b, r.CountMatch)
			f.Reason += residue
			if err == nil && f.State == "proven" && f.Coverage.Numerator != f.Coverage.Denominator {
				return f, fmt.Errorf("proven link sites need full oracle agreement")
			}
		}
		if err != nil {
			return f, err
		}
	}
	switch f.State {
	case "proven", "partial":
		if len(f.Evidence) == 0 || strings.TrimSpace(f.Scope) == "" {
			return f, fmt.Errorf("%s needs evidence and proof scope", f.State)
		}
		if f.State == "proven" && r.Reading == "record_agreement_files" && f.Coverage.Numerator != f.Coverage.Denominator {
			return f, fmt.Errorf("proven needs full record agreement")
		}
		if f.State == "partial" {
			if r.Reading == "" {
				return f, fmt.Errorf("partial needs a primary committed reading")
			}
			c := f.Coverage
			if c == nil || (c.Numerator >= c.Denominator && c.Measure != "syntax_check" && r.OpenPart == "") {
				return f, fmt.Errorf("partial needs a measured share below one")
			}
			if c.Numerator == 0 && c.Measure != "syntax_check" && (c.Measure != "complete_files" || !slices.ContainsFunc(f.Evidence, func(e citation) bool { return e.Test != "" })) {
				return f, fmt.Errorf("zero complete-file share needs a named test for the partial capability")
			}
		}
	case "ceiling":
		if strings.TrimSpace(r.DecidingInput) == "" || f.Coverage != nil {
			return f, fmt.Errorf("ceiling needs a deciding input and carries no coverage")
		}
		f.Reason += " Deciding input: " + r.DecidingInput
	case "not-applicable":
		if f.Coverage != nil {
			return f, fmt.Errorf("not-applicable carries no coverage")
		}
	case "unmeasured":
		// A draft observation may carry counts without establishing coverage.
	default:
		return f, fmt.Errorf("unknown state %q", f.State)
	}
	if r.OpenPart != "" {
		if f.State != "partial" {
			return f, fmt.Errorf("open part is only for a partial")
		}
		f.Reason += " Open part: " + r.OpenPart
	}
	if f.State != "ceiling" && r.DecidingInput != "" {
		return f, fmt.Errorf("deciding input is only for a ceiling")
	}
	for _, ref := range f.Evidence {
		if err := validateCitation(read, ref); err != nil {
			return f, err
		}
	}
	slices.SortFunc(f.Evidence, func(a, b citation) int {
		if n := strings.Compare(a.Path, b.Path); n != 0 {
			return n
		}
		return strings.Compare(a.Test, b.Test)
	})
	return f, nil
}

func levelProof(b []byte, dialects []string) error {
	var reading struct {
		Dialect string
		Level   string `json:"level_met"`
	}
	if err := json.Unmarshal(b, &reading); err != nil {
		return err
	}
	if len(dialects) != 1 || dialects[0] != reading.Dialect || !slices.Contains([]string{"L1", "L2", "L3", "L4"}, reading.Level) {
		return fmt.Errorf("expected a committed level reading for %v", dialects)
	}
	return nil
}

func spanCoverage(b []byte, dialects []string, countsOnly bool) (*coverage, error) {
	var reading struct {
		Dialect string
		Counts  struct {
			OK       int `json:"range_ok"`
			Eligible int `json:"range_eligible"`
		}
		Metrics map[string]*float64
		Tiers   map[string]string `json:"metric_tiers"`
	}
	if err := json.Unmarshal(b, &reading); err != nil {
		return nil, err
	}
	const metric = "range_agreement"
	share, tier := reading.Metrics[metric], reading.Tiers[metric]
	ok, eligible := reading.Counts.OK, reading.Counts.Eligible
	if len(dialects) != 1 || dialects[0] != reading.Dialect || eligible <= 0 || ok < 0 || ok > eligible {
		return nil, fmt.Errorf("expected consistent range counts for %v", dialects)
	}
	ratio := float64(ok) / float64(eligible)
	if countsOnly && share == nil && tier == "" {
		return &coverage{"range_counts", ok, eligible, ratio, ""}, nil
	}
	if share == nil || (tier != "A" && tier != "B" && tier != "C") || math.Abs(ratio-*share) > 0.00005 {
		return nil, fmt.Errorf("expected graded %s for %v with consistent range counts and oracle tier", metric, dialects)
	}
	return &coverage{metric, ok, eligible, *share, tier}, nil
}

func fileCoverage(b []byte, pattern string) (*coverage, error) {
	counts, err := namedCounts(b, pattern, "complete", "selected")
	if err != nil {
		return nil, err
	}
	n, d := counts[0], counts[1]
	if d <= 0 || n > d {
		return nil, fmt.Errorf("invalid B4 counts")
	}
	return &coverage{"complete_files", n, d, float64(n) / float64(d), ""}, nil
}

// unitCoverage is the share of the directories a reading looked at whose unit
// members agreed with the native listing. A directory the reader left
// incomplete is in the total and not in the share.
func unitCoverage(b []byte, pattern string) (*coverage, error) {
	counts, err := namedCounts(b, pattern, "agreed", "directories")
	if err != nil {
		return nil, err
	}
	n, d := counts[0], counts[1]
	if d <= 0 || n > d {
		return nil, fmt.Errorf("invalid unit membership counts")
	}
	return &coverage{"unit_directories", n, d, float64(n) / float64(d), ""}, nil
}

func fingerprintEligibleSymbolsCoverage(b []byte, pattern string) (*coverage, error) {
	counts, err := namedCounts(b, pattern, "eligible", "emitted")
	if err != nil {
		return nil, err
	}
	eligible, emitted := counts[0], counts[1]
	if eligible <= 0 || emitted < eligible {
		return nil, fmt.Errorf("invalid fingerprint eligibility counts")
	}
	return &coverage{"fingerprint_eligible_symbols", eligible, emitted, float64(eligible) / float64(emitted), ""}, nil
}

// partCoverage is the agreeing share of the records a reading selected, for a
// reading that measured one part of a capability.
func partCoverage(b []byte, pattern string) (*coverage, error) {
	counts, err := namedCounts(b, pattern, "matched", "selected")
	if err != nil {
		return nil, err
	}
	n, d := counts[0], counts[1]
	if d <= 0 || n > d {
		return nil, fmt.Errorf("invalid part counts")
	}
	return &coverage{"part_records", n, d, float64(n) / float64(d), ""}, nil
}

func recordAgreementCoverage(b []byte, pattern string) (*coverage, string, error) {
	counts, err := namedCounts(b, pattern, "matched", "selected", "native_rejected", "outside_dispatch")
	if err != nil {
		return nil, "", err
	}
	matched, selected, rejected, outside := counts[0], counts[1], counts[2], counts[3]
	// Subtract in order so invalid large counts cannot overflow a sum.
	if selected <= 0 || matched > selected || rejected < 0 || outside < 0 {
		return nil, "", fmt.Errorf("invalid record agreement counts")
	}
	// N = R + O + M: files without exact agreement split into native parser
	// rejections, outside dialect dispatch and compared files that disagreed.
	without := selected - matched
	if rejected > without || outside > without-rejected {
		return nil, "", fmt.Errorf("invalid record agreement counts: %d rejections and %d outside dispatch exceed %d files without exact agreement, so compared with a mismatch would be negative", rejected, outside, without)
	}
	mismatched := without - rejected - outside
	reason := fmt.Sprintf(" Files without exact agreement (%d): %d native parser rejections, %d outside dialect dispatch, %d compared with a mismatch.", without, rejected, outside, mismatched)
	return &coverage{"record_agreement_files", matched, selected, float64(matched) / float64(selected), ""}, reason, nil
}

func namedCounts(b []byte, pattern string, names ...string) ([]int, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, err
	}
	rows := re.FindAllSubmatch(b, 2)
	if len(rows) != 1 || len(rows[0]) != len(names)+1 {
		return nil, fmt.Errorf("expected exactly one evidence row with counts for %s", strings.Join(names, ", "))
	}
	counts := make([]int, 0, len(names))
	for _, name := range names {
		i := re.SubexpIndex(name)
		if i < 1 {
			return nil, fmt.Errorf("evidence count needs named capture %q", name)
		}
		n, err := strconv.Atoi(strings.ReplaceAll(string(rows[0][i]), ",", ""))
		if err != nil || n < 0 {
			return nil, fmt.Errorf("invalid evidence count for %s", name)
		}
		counts = append(counts, n)
	}
	return counts, nil
}

func isReading(path string) bool {
	return fs.ValidPath(path) && strings.HasPrefix(path, "docs/bench/readings/")
}

func validateCitation(read readSource, ref citation) error {
	if ref.Test == "" {
		if isReading(ref.Path) {
			if _, err := read(ref.Path); err != nil {
				return err
			}
			return nil
		}
		if strings.HasSuffix(ref.Path, ".go") && fs.ValidPath(ref.Path) {
			_, err := read(ref.Path)
			return err
		}
		return fmt.Errorf("invalid reading or source path %q", ref.Path)
	}
	if !fs.ValidPath(ref.Path) || !strings.HasSuffix(ref.Path, "_test.go") || !strings.HasPrefix(ref.Test, "Test") {
		return fmt.Errorf("%s: invalid named test %q", ref.Path, ref.Test)
	}
	b, err := read(ref.Path)
	if err != nil {
		return err
	}
	f, err := parser.ParseFile(token.NewFileSet(), ref.Path, b, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == ref.Test {
			return nil
		}
	}
	return fmt.Errorf("%s does not declare %s", ref.Path, ref.Test)
}
