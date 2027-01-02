package main

import (
	"fmt"
	"io"
	"net/url"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/boundaries"
	"github.com/geoffmilleraz/fathom/pkg/lang/export"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// writeVerbSARIF is the -sarif output of a verb: its findings and, as kind "open", what it could not decide, with
// the provenance header in run properties. The automation id is the verb's category with no run id.
func writeVerbSARIF(out io.Writer, verb string, header *provenance, results []export.Result) error {
	return export.WriteSARIF(out, export.Run{
		Tool:         "fathom-lang " + verb,
		Version:      header.ReaderIdentity.LibraryVersion,
		AutomationID: "fathom-lang-" + verb + "/",
		Properties:   map[string]any{"provenance": header},
		Results:      results,
	})
}

// sarifResult places a result at a repository-relative path as a URI reference. An empty path, or "***" for a
// withheld one, has no location.
func sarifResult(rule, name, message string, line int) export.Result {
	r := export.Result{RuleID: rule, Message: message, Line: line}
	if name == "" || name == "***" {
		r.NoLocation = true
		return r
	}
	r.File = (&url.URL{Path: name}).String()
	return r
}

func sarifOpen(rule, name, message string) export.Result {
	r := sarifResult(rule, name, message, 0)
	r.Kind = export.KindOpen
	return r
}

// boundarySARIF maps each violating edge to an error and each gap in a rule's evidence to an open result.
func boundarySARIF(rules []boundaries.Result) []export.Result {
	var out []export.Result
	for _, rule := range rules {
		for _, e := range rule.Violations {
			out = append(out, sarifResult(rule.ID, e.From, fmt.Sprintf("%s: %s imports %s", rule.ID, e.From, e.To), e.Line))
		}
		for _, c := range rule.Chains {
			out = append(out, sarifResult(rule.ID, c.File, rule.ID+": "+chainText(c), c.Steps[0].Line))
		}
		for _, name := range rule.Undecided {
			out = append(out, sarifOpen(rule.ID, name, rule.ID+": unverified, no chain found but the walk is incomplete"))
		}
		for _, f := range rule.Unverified {
			out = append(out, sarifOpen(rule.ID, f.Path, rule.ID+": unverified, the file's dependency evidence is incomplete"))
		}
		if rule.MatchedFiles == 0 {
			out = append(out, sarifOpen(rule.ID, "", rule.ID+": unverified, no governed files in scope"))
		}
	}
	return out
}

// linksSARIF maps each missing reference to an error and each unread path to an open result.
func linksSARIF(links []view.Link, unread []linksSkip) []export.Result {
	var out []export.Result
	for _, l := range links {
		message := fmt.Sprintf("%s: %s is not in the tree", l.Edge, l.Target.Path)
		if l.Target.Key != "" && l.Edge == "anchor" {
			message = fmt.Sprintf("%s: %s has no anchor %s", l.Edge, l.Target.Path, l.Target.Key)
		}
		if l.Family == "html" && l.Target.Key != "" {
			message = fmt.Sprintf("%s: %s has no id %s", l.Edge, l.Target.Path, l.Target.Key)
		}
		if l.Family == "go-template" {
			message = fmt.Sprintf("%s: no template named %s is defined", l.Edge, l.Target.Key)
		}
		out = append(out, sarifResult("broken-link/"+l.Family, l.From.Path, message, l.Line))
	}
	for _, s := range unread {
		message := "not read: " + s.Reason
		if s.Side != "" {
			message = s.Side + " side " + message
		}
		out = append(out, sarifOpen("broken-link/unread", s.Path, message))
	}
	return out
}

// reviewSARIF maps the review's syntax errors, weakened pins, hazards and weakened tests to warnings and each
// unknown the document states to an open result. Changes that are not findings are left to the JSON document. A path
// removed by the change is a path of the old tree.
func reviewSARIF(doc view.ReviewDoc, hazards change.Hazards) []export.Result {
	var out []export.Result
	warn := func(rule, name, message string, line int) {
		r := sarifResult(rule, name, message, line)
		r.Level = "warning"
		out = append(out, r)
	}
	open := func(name, message string) { out = append(out, sarifOpen("review/coverage", name, message)) }

	for _, s := range doc.Syntax {
		warn("review/syntax-error", s.Path, fmt.Sprintf("%d syntax errors, case %s", s.SyntaxErrorCount, s.Case), 0)
	}
	for _, in := range doc.Inputs {
		switch in.Weakened {
		case view.ReviewYes:
			warn("review/input-weakened", in.Path, fmt.Sprintf("%s: pin class %s to %s", in.Entity, in.PinBefore, in.PinAfter), 0)
		case view.ReviewUnknown:
			open(in.Path, in.Entity+": whether the pin weakened is unknown")
		}
	}

	for _, f := range hazards.Findings {
		message := string(f.Class)
		if f.Job != "" {
			message += " in job " + f.Job
		}
		warn("review/"+string(f.Class), f.Path, message, f.NewLine)
	}
	for _, u := range hazards.Unknown {
		open(u.Path, strings.TrimSpace(string(u.Class)+" "+u.Job)+" unknown: "+u.Reason)
	}
	for _, r := range hazards.Replacements {
		switch r.Forecast {
		case change.ForecastUnknown:
			open(r.Path, "replacement of "+strings.TrimSuffix(r.Resource+"."+r.Property, ".")+" unknown: "+r.Reason)
		case change.ForecastReplaces, change.ForecastMayReplace:
			warn("review/"+string(change.ReplacementForecasted), r.Path, r.Resource+": "+string(r.Forecast), r.NewLine)
		}
	}
	tests := doc.Tests
	for _, t := range tests.Removed {
		// The line of a removed test is in the old tree, so it is not the line of the result.
		warn("review/test-removed", t.Path, fmt.Sprintf("%s was removed, old line %d", t.Name, t.Line), 0)
	}
	for _, t := range tests.Skipped {
		warn("review/test-skipped", t.Path, t.Name+" is now skipped", t.Line)
	}
	for _, t := range tests.Weakened {
		warn("review/test-weakened", t.Path, fmt.Sprintf("%s: assertions %d to %d", t.Name, t.Before, t.After), t.Line)
	}
	for _, u := range tests.Unknown {
		open(u.Path, u.Side+" side tests unknown: "+u.Reason)
	}

	h := doc.Header
	for _, side := range []struct{ name, reason string }{{"old", h.Refused.Old}, {"new", h.Refused.New}} {
		if side.reason != "" {
			open("", side.name+" tree refused: "+side.reason)
		}
	}
	for _, limit := range h.LimitsHit {
		open("", "limit hit: "+limit)
	}
	if h.Canceled {
		open("", "the review was canceled")
	}
	for _, s := range h.Skipped {
		open(s.Path, s.Side+" side skipped: "+s.Reason)
	}
	for _, f := range h.Failures {
		open(f.Path, f.Source+" failed on the "+f.Side+" side: "+f.Reason)
	}
	for _, r := range doc.Files.Residuals {
		open(r.Path, r.Side+" side not compared: "+r.Reason)
	}
	for _, c := range doc.Changed {
		for _, side := range []struct {
			name string
			read *view.ReviewSide
		}{{"old", c.Old}, {"new", c.New}} {
			if side.read == nil {
				continue
			}
			// Reasons can contain raw attribute values and host read errors.
			// Preserve the two independent unknowns without copying those bytes.
			if class := side.read.FileClass; class != nil {
				if len(class.Unknown) > 0 {
					open(c.Path, side.name+" side file classification unknown")
				}
				if class.ConflictUnknown {
					open(c.Path, side.name+" side file classification conflict unknown")
				}
			}
			switch {
			case side.read.Skipped != "":
				open(c.Path, side.name+" side skipped: "+side.read.Skipped)
			case !side.read.Complete:
				open(c.Path, side.name+" side read is incomplete")
			}
		}
	}
	for _, u := range doc.Symbols.Unknown {
		open(u.Path, "symbols unknown: "+u.Reason)
	}
	for _, r := range doc.Symbols.Residual {
		open("", fmt.Sprintf("symbols not compared: %s, %d before, %d after", r.Reason, r.Before, r.After))
	}
	for _, u := range doc.InputsUnknown {
		open(u.Path, u.Side+" side inputs unknown: "+u.Reason)
	}
	for _, u := range doc.ResourcesUnknown {
		open(u.Path, u.Side+" side resources unknown: "+u.Reason)
	}
	p := doc.Properties
	for _, property := range []struct{ name, value string }{
		{"symbol_set", p.SymbolSet}, {"signature_text", p.SignatureText}, {"dependency_edges", p.DependencyEdges},
		{"new_syntax_error", p.NewSyntaxError}, {"external_inputs", p.ExternalInputs},
	} {
		if property.value == view.ReviewUnknown {
			open("", "property "+property.name+" is unknown")
		}
	}
	return out
}
