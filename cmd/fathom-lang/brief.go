package main

import (
	"cmp"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/depgraph/compose"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// The brief forms keep the answer of closure, affected and review and cut the
// bulk. Each is its own document, marked by "brief": true.

// briefSchemaVersion is the version of the three brief documents.
const briefSchemaVersion = 1

// briefStop is one stop code over all stoppers: how many files or directories
// carry it, and the first of them by path and line.
type briefStop struct {
	Code  string `json:"code"`
	Files int    `json:"files"`
	// FirstRoot names the tree of the first position in a graph of several roots.
	FirstRoot string `json:"first_root,omitempty"`
	FirstPath string `json:"first_path"`
	FirstLine int    `json:"first_line"`
}

type briefClosure struct {
	closureReport
	SchemaVersion int         `json:"schema_version"`
	Brief         bool        `json:"brief"`
	Stoppers      []briefStop `json:"stoppers"`
}

type briefAffected struct {
	affectedReport
	SchemaVersion int  `json:"schema_version"`
	Brief         bool `json:"brief"`
	// Widened holds the reached files only. WidenedUnreached counts the rest.
	Widened          []compose.AffectedFile `json:"widened"`
	WidenedUnreached int                    `json:"widened_unreached"`
	Stoppers         []briefStop            `json:"stoppers"`
}

type briefReview struct {
	reviewReport
	SchemaVersion int                  `json:"schema_version"`
	Brief         bool                 `json:"brief"`
	Changed       []view.ReviewChanged `json:"changed_files"`
	Symbols       briefSymbols         `json:"symbols"`
}

type briefSymbols struct {
	Entries  []briefSymbol            `json:"entries"`
	Residual []view.ReviewResidual    `json:"residual"`
	Unknown  []view.ReviewUnknownFile `json:"unknown_files"`
}

// briefSymbol is one delta entry without its records. A side the entry lacks
// has no line, and then nothing says whether a signature changed.
type briefSymbol struct {
	Path string `json:"path"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Owner and HeadingPath tell equal names apart.
	Owner            string           `json:"owner,omitempty"`
	HeadingPath      view.HeadingPath `json:"heading_path,omitempty"`
	OldLine          int              `json:"old_line,omitempty"`
	NewLine          int              `json:"new_line,omitempty"`
	SignatureChanged string           `json:"signature_changed,omitempty"`
}

// writeBriefGraph writes the brief closure. roots are the names of a graph of
// several roots, whose node IDs start with one.
func writeBriefGraph(out io.Writer, report closureReport, roots []string) error {
	report.Provenance = briefProvenance(report.Provenance)
	return writeDocument(out, "closure-brief", briefClosure{closureReport: report, SchemaVersion: briefSchemaVersion, Brief: true,
		Stoppers: briefStops(report.Stoppers, roots)})
}

func writeBriefAffected(out io.Writer, report affectedReport) error {
	doc := briefAffected{affectedReport: report, SchemaVersion: briefSchemaVersion, Brief: true,
		Widened: []compose.AffectedFile{}, Stoppers: briefStops(report.Stoppers, nil)}
	for _, f := range report.Widened {
		if f.Reached {
			doc.Widened = append(doc.Widened, f)
		} else {
			doc.WidenedUnreached++
		}
	}
	return writeDocument(out, "affected-brief", doc)
}

func writeBriefReview(out io.Writer, report reviewReport) error {
	report.Provenance = briefProvenance(report.Provenance)
	doc := briefReview{reviewReport: report, SchemaVersion: briefSchemaVersion, Brief: true,
		Changed: []view.ReviewChanged{},
		Symbols: briefSymbols{Entries: []briefSymbol{}, Residual: report.Symbols.Residual, Unknown: report.Symbols.Unknown}}
	read := func(s *view.ReviewSide) bool { return s != nil && s.Complete && s.Skipped == "" }
	for _, c := range report.Changed {
		if c.Status != "changed" || !read(c.Old) || !read(c.New) {
			doc.Changed = append(doc.Changed, c)
		}
	}
	for _, f := range report.Symbols.Files {
		for _, e := range f.Entries {
			s := briefSymbol{Path: f.Path, Kind: e.Kind, Name: e.Identity.Name,
				Owner: e.Identity.Owner, HeadingPath: e.Identity.HeadingPath}
			if e.Before != nil {
				s.OldLine = e.Before.Line
			}
			if e.After != nil {
				s.NewLine = e.After.Line
			}
			if e.Before != nil && e.After != nil {
				s.SignatureChanged = signatureChanged(*e.Before, *e.After)
			}
			doc.Symbols.Entries = append(doc.Symbols.Entries, s)
		}
	}
	return writeDocument(out, "review-brief", doc)
}

func signatureChanged(before, after lang.Symbol) string {
	switch {
	case before.SignatureFingerprint == "" || after.SignatureFingerprint == "" ||
		before.FingerprintWithheld != "" || after.FingerprintWithheld != "":
		return "unknown"
	case before.SignatureFingerprint != after.SignatureFingerprint:
		return "yes"
	}
	return "no"
}

// briefSkip is the skipped paths, or the gaps, of one reason: how many, and
// the first five paths.
type briefSkip struct {
	Reason     string   `json:"reason"`
	Count      int      `json:"count"`
	FirstPaths []string `json:"first_paths"`
	// Subtrees counts the entries that are directories left unread whole.
	Subtrees int `json:"subtrees,omitempty"`
	// Side is old or new with links -base, else empty.
	Side string `json:"side,omitempty"`
}

const (
	briefFirstPaths = 5
	briefReferrers  = 20
)

// briefTreeSkips groups skipped by reason, in reason order. A path that is not
// UTF-8 keeps the quoted form of the full output.
func briefTreeSkips(skipped []treeSkipWire) []briefSkip {
	reasons := map[string]*briefSkip{}
	paths := map[string][]string{}
	for _, s := range skipped {
		g := reasons[s.Reason]
		if g == nil {
			g = &briefSkip{Reason: s.Reason}
			reasons[s.Reason] = g
		}
		g.Count++
		if s.Subtree {
			g.Subtrees++
		}
		paths[s.Reason] = append(paths[s.Reason], s.Path)
	}
	out := make([]briefSkip, 0, len(reasons))
	for _, reason := range slices.Sorted(maps.Keys(reasons)) {
		g := reasons[reason]
		first := paths[reason]
		slices.Sort(first)
		first = slices.Compact(first)
		g.FirstPaths = first[:min(len(first), briefFirstPaths)]
		out = append(out, *g)
	}
	return out
}

// briefProvenance is p with each inputs list as its count. The tree digest
// still names the bytes.
func briefProvenance(p *provenance) *provenance {
	if p == nil {
		return nil
	}
	out := *p
	out.Trees = slices.Clone(p.Trees)
	for i, t := range out.Trees {
		if t.Inputs != nil {
			n := len(*t.Inputs)
			out.Trees[i].Inputs, out.Trees[i].InputCount = nil, &n
		}
	}
	return &out
}

// briefStops groups stoppers by stop code, in code order.
func briefStops(stoppers []compose.StopperOut, roots []string) []briefStop {
	codes := map[string]*briefStop{}
	for _, s := range stoppers {
		root, id := "", s.ID
		for _, name := range roots {
			if rest, ok := strings.CutPrefix(s.ID, name+":"); ok {
				root, id = name, rest
			}
		}
		path := id
		if n, err := compose.ParseNodeID(id); err == nil && n.Path != "" {
			path = n.Path
		}
		seen := map[string]bool{}
		for _, st := range s.Stops {
			g := codes[st.Code]
			if g == nil {
				g = &briefStop{Code: st.Code, FirstRoot: root, FirstPath: path, FirstLine: st.Line}
				codes[st.Code] = g
			} else if cmp.Or(cmp.Compare(root, g.FirstRoot), cmp.Compare(path, g.FirstPath), cmp.Compare(st.Line, g.FirstLine)) < 0 {
				g.FirstRoot, g.FirstPath, g.FirstLine = root, path, st.Line
			}
			if !seen[st.Code] {
				seen[st.Code] = true
				g.Files++
			}
		}
	}
	out := make([]briefStop, 0, len(codes))
	for _, code := range slices.Sorted(maps.Keys(codes)) {
		out = append(out, *codes[code])
	}
	return out
}
