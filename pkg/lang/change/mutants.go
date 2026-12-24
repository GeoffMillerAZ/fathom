package change

import (
	"bytes"
	"cmp"
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The mutation operators. Provisional.
const (
	MutantPinToBranch = "pin-to-branch"
	MutantDropDigest  = "drop-digest"
	MutantRaiseGrant  = "raise-grant"
)

// mutantBranch is the ref that replaces a commit pin.
const mutantBranch = "refs/heads/fathom-mutant"

// Why a site has no edit, beside the reader's own reasons.
const (
	refusedOffLine    = "operand-not-on-line"
	refusedTwice      = "operand-not-unique"
	refusedNoWrite    = "scope-has-no-write"
	refusedEveryScope = "grant-of-every-scope"
	refusedRereadAs   = "reread-differs"
)

// MutantEdit replaces the bytes [Start,End) of the file with Replacement.
// Provisional.
type MutantEdit struct {
	Start       int    `json:"start"`
	End         int    `json:"end"`
	Replacement string `json:"replacement"`
}

// MutantChange is one row view.DiffFacts reports for the edited file.
// Provisional.
type MutantChange struct {
	Template string `json:"template"`
	Change   string `json:"change"`
}

// Mutant is one site. It has an Edit and the change to Expect, or the reason it
// was Refused. Direction says what the edit does to the protection: a pin is
// "weakened" and a grant is "widened". Provisional.
type Mutant struct {
	Operator  string         `json:"operator"`
	Line      int            `json:"line"`
	Edit      *MutantEdit    `json:"edit,omitempty"`
	Expect    []MutantChange `json:"expect,omitempty"`
	Direction string         `json:"direction,omitempty"`
	Refused   string         `json:"refused,omitempty"`
}

// Mutants is the sites of one file, by line. An empty list means there is no
// site only when Unknown is empty too. Provisional.
type Mutants struct {
	Mutants []Mutant `json:"mutants"`
	Unknown []string `json:"unknown"`
}

var commitRef = regexp.MustCompile(`@[[:xdigit:]]{40}$`)

// ListMutants lists one edit per site of a workflow or a Dockerfile: a commit
// pin turned into a branch, a base image digest dropped and a read grant raised
// to write. A _test.go file gets a skip per test and a dropped call per
// failure call. Nothing is written. Every edit is applied to a copy and read again,
// and one that view.DiffFacts does not report as expected is refused. The
// reader withholds a workflow with a YAML alias, so such a file reads unknown.
// Provisional.
func ListMutants(ctx context.Context, reader *lang.Reader, file lang.File) (Mutants, error) {
	out := Mutants{Mutants: []Mutant{}, Unknown: []string{}}
	if strings.HasSuffix(file.Path, "_test.go") {
		return listGoTestMutants(ctx, file.Path, file.Src)
	}
	result, err := reader.Extract(ctx, file)
	if err != nil {
		return out, err
	}
	if result.Dialect != "github-actions" && result.Dialect != "dockerfile" {
		out.Unknown = append(out.Unknown, "not-a-workflow-or-dockerfile")
		return out, nil
	}
	before := []view.FileResult{{Path: file.Path, Result: result}}
	for _, gap := range view.DiffFacts(before, before).Unknown {
		if gap.Entity == "" && gap.Template == "" {
			out.Unknown = append(out.Unknown, gap.Reason)
		}
	}
	s := mutantSites{lines: bytes.SplitAfter(file.Src, []byte("\n"))}
	if result.Dialect == "dockerfile" {
		s.images(result)
	} else {
		s.tagged = map[string]bool{}
		for _, u := range result.Unresolved {
			if u.Edge == "gha.uses.pin_class" && u.Reason == "tag-or-branch" {
				s.tagged[u.From] = true
			}
		}
		s.pins(result)
		s.grants(result)
	}
	for _, m := range s.out {
		if m.Edit != nil {
			same, err := rereads(ctx, reader, file, before, m)
			if err != nil {
				return out, err
			}
			if !same {
				m = Mutant{Operator: m.Operator, Line: m.Line, Refused: refusedRereadAs}
			}
		}
		out.Mutants = append(out.Mutants, m)
	}
	sortMutants(out.Mutants)
	return out, nil
}

func sortMutants(mutants []Mutant) {
	slices.SortStableFunc(mutants, func(a, b Mutant) int {
		return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.start(), b.start()),
			cmp.Compare(a.Operator, b.Operator), cmp.Compare(a.Refused, b.Refused))
	})
}

func (m Mutant) start() int {
	if m.Edit == nil {
		return 0
	}
	return m.Edit.Start
}

// rereads reports whether the facts of the edited copy differ from the
// original's in exactly the expected rows, on the site's line.
func rereads(ctx context.Context, reader *lang.Reader, file lang.File, before []view.FileResult, m Mutant) (bool, error) {
	src := slices.Concat(file.Src[:m.Edit.Start], []byte(m.Edit.Replacement), file.Src[m.Edit.End:])
	result, err := reader.Extract(ctx, lang.File{Path: file.Path, Src: src})
	if err != nil {
		return false, err
	}
	delta := view.DiffFacts(before, []view.FileResult{{Path: file.Path, Result: result}})
	var got []MutantChange
	for _, c := range delta.Changes {
		if c.NewLine != m.Line {
			return false, nil
		}
		got = append(got, MutantChange{c.Template, c.Change})
	}
	slices.SortFunc(got, func(a, b MutantChange) int { return cmp.Compare(a.Template, b.Template) })
	// A pin class is withheld for an owner with a tag or branch reference. The
	// original read against itself does not report that.
	base := view.DiffFacts(before, before).Unknown
	added := slices.ContainsFunc(delta.Unknown, func(u view.FactUnknown) bool {
		return u.Reason != "tag-or-branch" && !slices.Contains(base, u)
	})
	return slices.Equal(got, m.Expect) && !added, nil
}

type mutantSites struct {
	lines [][]byte
	// tagged is the owners whose pin classes view.DiffFacts withholds, for a
	// reference of theirs that names a tag or a branch.
	tagged map[string]bool
	out    []Mutant
}

func (s *mutantSites) refuse(operator string, line int, reason string) {
	s.out = append(s.out, Mutant{Operator: operator, Line: line, Refused: reason})
}

// add finds the one match of pattern on the line and replaces its first group.
func (s *mutantSites) add(operator string, line int, pattern *regexp.Regexp, replacement, direction string, expect ...MutantChange) {
	if line < 1 || line > len(s.lines) {
		s.refuse(operator, line, refusedOffLine)
		return
	}
	found := pattern.FindAllSubmatchIndex(s.lines[line-1], 2)
	if len(found) != 1 {
		reason := refusedOffLine
		if len(found) > 1 {
			reason = refusedTwice
		}
		s.refuse(operator, line, reason)
		return
	}
	offset := 0
	for _, before := range s.lines[:line-1] {
		offset += len(before)
	}
	s.out = append(s.out, Mutant{
		Operator: operator, Line: line, Expect: expect, Direction: direction,
		Edit: &MutantEdit{Start: offset + found[0][2], End: offset + found[0][3], Replacement: replacement},
	})
}

func (s *mutantSites) pins(result lang.Result) {
	for _, fact := range result.Facts {
		if fact.Key != "gha.uses.reference" || !commitRef.MatchString(fact.Value) {
			continue
		}
		name, commit := fact.Value[:len(fact.Value)-40], fact.Value[len(fact.Value)-40:]
		pattern := regexp.MustCompile(regexp.QuoteMeta(name) + "(" + commit + `)(?:[\s"',}\]]|$)`)
		expect := []MutantChange{{"gha.uses.reference", view.DeltaChanged}}
		if !s.tagged[fact.Entity] {
			expect = slices.Insert(expect, 0, MutantChange{"gha.uses.pin_class", view.DeltaChanged})
		}
		s.add(MutantPinToBranch, fact.Line, pattern, mutantBranch, "weakened", expect...)
	}
	for _, u := range result.Unresolved {
		// A reference that is an expression or an alias has no bytes to replace.
		if u.Edge == "gha.uses.pin_class" && u.Reason != "tag-or-branch" {
			s.refuse(MutantPinToBranch, u.Line, u.Reason)
		}
	}
}

func (s *mutantSites) grants(result lang.Result) {
	for _, fact := range result.Facts {
		// One word grants a read of every scope. No native record proves an edit of it, so it is refused, not left out.
		if (fact.Key == "gha.workflow.permissions" || fact.Key == "gha.job.permissions") && fact.Value == "read-all" {
			s.refuse(MutantRaiseGrant, fact.Line, refusedEveryScope)
		}
		key, ok := strings.CutSuffix(fact.Key, ".grant")
		level, scope, found := strings.Cut(key, ".permissions.")
		if !ok || !found || fact.Value != "read" {
			continue
		}
		if scope == "models" || scope == "vulnerability-alerts" {
			s.refuse(MutantRaiseGrant, fact.Line, refusedNoWrite)
			continue
		}
		pattern := regexp.MustCompile(`(?:^|[\s{,])["']?` + regexp.QuoteMeta(scope) + `["']?[ \t]*:[ \t]+["']?(read)(?:[\s"',}]|$)`)
		s.add(MutantRaiseGrant, fact.Line, pattern, "write", "widened",
			MutantChange{level + ".permissions.{scope}.grant", view.DeltaChanged})
	}
	for _, u := range result.Unresolved {
		if strings.HasSuffix(u.Edge, ".permissions") {
			s.refuse(MutantRaiseGrant, u.Line, u.Reason)
		}
	}
}

func (s *mutantSites) images(result lang.Result) {
	for _, fact := range result.Facts {
		if fact.Key != "image.digest" || fact.Value == "" || fact.Value == "none" {
			continue
		}
		pattern := regexp.MustCompile("(@" + regexp.QuoteMeta(fact.Value) + `)(?:\s|$)`)
		s.add(MutantDropDigest, fact.Line, pattern, "", "weakened",
			MutantChange{"image.digest", view.DeltaChanged}, MutantChange{"image.pin_class", view.DeltaChanged})
	}
	// A base that was not read may hold a digest.
	refused := map[int]bool{}
	for _, u := range result.Unresolved {
		if u.Edge == "docker.from" && u.Reason != "ambiguous-stage" && !refused[u.Line] {
			refused[u.Line] = true
			s.refuse(MutantDropDigest, u.Line, u.Reason)
		}
	}
}
