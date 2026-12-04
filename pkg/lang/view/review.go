package view

import (
	"cmp"
	"maps"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// ReviewSchemaVersion is the version of the review document. Fields are
// added, never renamed.
const ReviewSchemaVersion = 1

// Review property values (LU-D4). A definite value is true by construction;
// anything the sources cannot decide reads unknown.
const (
	ReviewYes     = "yes"
	ReviewNo      = "no"
	ReviewUnknown = "unknown"
)

// Reasons a changed file's symbols, or a side of it, were not compared.
const (
	ReviewNotRegular        = "not-regular"
	ReviewUnreadable        = "unreadable"
	ReviewDialectUnmeasured = "dialect-unmeasured"
)

// ReviewDeps is the dependency read of one side of a file, mapped by the
// caller. Complete is review's own flag: no unknown and a measured reader,
// never a trusted one. Edges are the comparable edge identities, without a
// line.
type ReviewDeps struct {
	Complete bool
	Edges    []ReviewEdge
}

// ReviewEdge is one dependency edge without its line.
type ReviewEdge struct {
	Kind, Resolution, To, Version string
}

// ReviewResource is one resource of a static resource read, with each
// attribute path mapped to its class. Values are never carried.
type ReviewResource struct {
	Tool, Mode, Type, Name, Provider string
	Attrs                            map[string]string
}

// ReviewResources is the resource read of one side of a file. Complete is
// false when the read failed or left any section or attribute unknown.
type ReviewResources struct {
	Complete  bool
	Resources []ReviewResource
}

// ReviewRead is the evidence read for one side of a changed path. Source is
// nil when the bytes were not read. Deps and Resources are nil when the side
// has no reader for them.
type ReviewRead struct {
	Result    lang.Result
	Source    []byte
	Err       string
	Deps      *ReviewDeps
	Resources *ReviewResources
}

// ReviewFile is a path the tree delta reports as added, removed or changed,
// with what was read of each side. A side is nil when the tree lacks the path
// or the entry is not a regular file.
type ReviewFile struct {
	Path     string
	Old, New *ReviewRead
}

// ReviewInput is what Review composes: the tree delta of two roots, their
// labels and the reads of every added, removed and changed regular file.
type ReviewInput struct {
	OldLabel, NewLabel string
	Delta              DeltaResult
	Files              []ReviewFile
}

// ReviewDoc is the review of a change, schema version 1. Each section is the
// output of a source view: the files from TreeDelta, symbols from Delta,
// inputs from Inventory and resources from the static resource read. It
// carries no judgement and never says a change is safe.
type ReviewDoc struct {
	Header     ReviewHeader     `json:"header"`
	Files      ReviewFiles      `json:"files"`
	Changed    []ReviewChanged  `json:"changed_files"`
	Symbols    ReviewSymbols    `json:"symbols"`
	Inputs     []ReviewInputRow `json:"inputs"`
	Resources  []ReviewResRow   `json:"resources"`
	Properties ReviewProperties `json:"properties"`
}

// ReviewTree labels one tree and counts the files the delta decided in it.
type ReviewTree struct {
	Label string `json:"label"`
	Files int    `json:"files"`
}

// ReviewSkip is a path a source view did not read, the side and the reason.
type ReviewSkip struct {
	Path   string `json:"path"`
	Side   string `json:"side"`
	Reason string `json:"reason"`
}

// ReviewHeader is E0: the trees, the delta's completeness, the refusals, the
// trust identifiers (none), the limits hit and every skipped path.
type ReviewHeader struct {
	Old            ReviewTree   `json:"old"`
	New            ReviewTree   `json:"new"`
	Complete       bool         `json:"complete"`
	Refused        ReviewSides  `json:"refused"`
	Trust          []string     `json:"trust"`
	LimitsHit      []string     `json:"limits_hit"`
	Skipped        []ReviewSkip `json:"skipped"`
	AmbiguousMoves int          `json:"ambiguous_moves"`
}

// ReviewSides holds one string per tree.
type ReviewSides struct {
	Old string `json:"old"`
	New string `json:"new"`
}

// ReviewFiles is E1, the tree delta's decisions in path order.
type ReviewFiles struct {
	Added     []string        `json:"added"`
	Removed   []string        `json:"removed"`
	Changed   []string        `json:"changed"`
	Moved     []DeltaMove     `json:"moved"`
	Groups    []DeltaGroup    `json:"groups"`
	Residuals []DeltaResidual `json:"residuals"`
}

// ReviewSide is what one side of a changed path read as. Complete is true
// only when a dialect read the whole file: no skip, no error, no incomplete
// read.
type ReviewSide struct {
	Dialect  string `json:"dialect"`
	Complete bool   `json:"complete"`
	Skipped  string `json:"skipped,omitempty"`
}

// ReviewChanged is E2, one added, removed or changed path. A side the tree
// lacks is absent.
type ReviewChanged struct {
	Path   string      `json:"path"`
	Status string      `json:"status"`
	Old    *ReviewSide `json:"old,omitempty"`
	New    *ReviewSide `json:"new,omitempty"`
}

// ReviewSymbolFile is the Delta output of one path that has entries.
type ReviewSymbolFile struct {
	Path    string          `json:"path"`
	Entries []DeltaDocEntry `json:"entries"`
}

// ReviewResidual counts symbol occurrences Delta could not compare, by
// reason, over the whole document.
type ReviewResidual struct {
	Reason string `json:"reason"`
	Before int    `json:"before"`
	After  int    `json:"after"`
}

// ReviewUnknownFile is a changed path whose symbols were not compared.
type ReviewUnknownFile struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// ReviewSymbols is E4. Entries are Delta's: added, removed and changed by
// exact token fingerprints. Equal fingerprints read tokens-equal and carry no
// entry; nothing here says a symbol is unchanged.
type ReviewSymbols struct {
	Files    []ReviewSymbolFile  `json:"files"`
	Residual []ReviewResidual    `json:"residual"`
	Unknown  []ReviewUnknownFile `json:"unknown_files"`
}

// ReviewInputRow is E7, one inventory occurrence added, removed or with a
// different pin class. Weakened is set for a changed pin class only.
type ReviewInputRow struct {
	Kind       InputKind `json:"kind"`
	Path       string    `json:"path"`
	Entity     string    `json:"entity"`
	Fact       string    `json:"fact"`
	Occurrence int       `json:"occurrence"`
	Status     string    `json:"status"`
	PinBefore  string    `json:"pin_before,omitempty"`
	PinAfter   string    `json:"pin_after,omitempty"`
	Weakened   string    `json:"weakened,omitempty"`
}

// ReviewAttrClass is one attribute whose class differs between the sides.
// An attribute present on one side only has an empty class on the other.
type ReviewAttrClass struct {
	Path        string `json:"path"`
	ClassBefore string `json:"class_before"`
	ClassAfter  string `json:"class_after"`
}

// ReviewResRow is E8, one resource occurrence added, removed or with an
// attribute class change. No value is carried, and classes are not ranked.
type ReviewResRow struct {
	Path       string            `json:"path"`
	Tool       string            `json:"tool"`
	Mode       string            `json:"mode"`
	Type       string            `json:"type"`
	Name       string            `json:"name"`
	Provider   string            `json:"provider"`
	Occurrence int               `json:"occurrence"`
	Status     string            `json:"status"`
	Attrs      []ReviewAttrClass `json:"attrs"`
}

// ReviewProperties is E9. Each is yes, no or unknown and describes text and
// declarations, never behavior.
type ReviewProperties struct {
	SymbolSet       string `json:"symbol_set"`
	SignatureText   string `json:"signature_text"`
	DependencyEdges string `json:"dependency_edges"`
	NewSyntaxError  string `json:"new_syntax_error"`
	ExternalInputs  string `json:"external_inputs"`
}

// reviewPinOrder ranks the pin classes of a family from weakest to
// strongest. A family absent here is unranked.
var reviewPinOrder = map[InputKind][]string{
	InputImage:            {"untagged", "tag", "digest"},
	InputGitHubActionsUse: {"branch", "tag", "commit"},
}

// ReviewWeakened compares two pin classes of one input family: yes when the
// new class ranks below the old one, no when it does not, unknown when either
// class is unknown or the family is unranked.
func ReviewWeakened(kind InputKind, before, after string) string {
	order, ok := reviewPinOrder[kind]
	if !ok {
		if before == after && before != "unknown" {
			return ReviewNo
		}
		return ReviewUnknown
	}
	b, a := slices.Index(order, before), slices.Index(order, after)
	switch {
	case b < 0 || a < 0:
		return ReviewUnknown
	case a < b:
		return ReviewYes
	}
	return ReviewNo
}

// Review composes the review document. It reads nothing itself.
func Review(in ReviewInput) ReviewDoc {
	d := in.Delta
	doc := ReviewDoc{
		Header: ReviewHeader{
			Old: ReviewTree{Label: in.OldLabel}, New: ReviewTree{Label: in.NewLabel},
			Complete: d.Complete, Refused: ReviewSides{d.Old.Refused, d.New.Refused},
			Trust: []string{}, LimitsHit: []string{}, Skipped: []ReviewSkip{}, AmbiguousMoves: len(d.Groups),
		},
		Files: ReviewFiles{Added: []string{}, Removed: []string{}, Changed: []string{},
			Moved: nonNil(d.Moves), Groups: nonNil(d.Groups), Residuals: nonNil(d.Residuals)},
		Changed:   []ReviewChanged{},
		Symbols:   ReviewSymbols{Files: []ReviewSymbolFile{}, Residual: []ReviewResidual{}, Unknown: []ReviewUnknownFile{}},
		Inputs:    []ReviewInputRow{},
		Resources: []ReviewResRow{},
	}
	c := d.Counts
	doc.Header.Old.Files = c.Unchanged + c.Changed + c.Removed + c.Moved
	doc.Header.New.Files = c.Unchanged + c.Changed + c.Added + c.Moved
	status := map[string]string{}
	for _, e := range d.Entries {
		status[e.Path] = e.Status
		switch e.Status {
		case DeltaAdded:
			doc.Files.Added = append(doc.Files.Added, e.Path)
		case DeltaRemoved:
			doc.Files.Removed = append(doc.Files.Removed, e.Path)
		case DeltaChanged:
			doc.Files.Changed = append(doc.Files.Changed, e.Path)
		}
	}
	limits := map[string]bool{}
	for side, r := range map[string]DeltaRoot{"old": d.Old, "new": d.New} {
		if r.Refused != "" {
			limits[r.Refused] = true
		}
		for _, s := range append(slices.Clone(r.Skipped), r.Residuals...) {
			doc.Header.Skipped = append(doc.Header.Skipped, ReviewSkip{Path: s.Path, Side: side, Reason: s.Reason})
			if s.Reason == ResidualOversize {
				limits[s.Reason] = true
			}
		}
	}

	files := map[string]ReviewFile{}
	for _, f := range in.Files {
		files[f.Path] = f
	}
	residual := map[string][2]int{}
	covered := true // every E2 side read complete and compared by Delta
	symbolChange, signatureChange := false, false
	edgesDiffer := false
	inputsKnown, inputsChanged := true, false
	for _, e := range d.Entries {
		f := files[e.Path]
		row := ReviewChanged{Path: e.Path, Status: e.Status}
		var oldRead, newRead *ReviewRead
		if e.Old != nil {
			row.Old, oldRead = reviewSide(&doc, e.Path, "old", e.Old, f.Old, limits)
		}
		if e.New != nil {
			row.New, newRead = reviewSide(&doc, e.Path, "new", e.New, f.New, limits)
		}
		doc.Changed = append(doc.Changed, row)
		complete := (row.Old == nil || row.Old.Complete) && (row.New == nil || row.New.Complete)

		// E4: symbols, from Delta over both snapshots. An absent side is an
		// attested empty snapshot.
		dialect := ""
		for _, s := range []*ReviewSide{row.New, row.Old} {
			if s != nil && dialect == "" {
				dialect = s.Dialect
			}
		}
		switch {
		case !complete:
			covered = false
			doc.Symbols.Unknown = append(doc.Symbols.Unknown, ReviewUnknownFile{e.Path, firstSkip(row)})
		case dialect != "go" || (row.Old != nil && row.Old.Dialect != "go") || (row.New != nil && row.New.Dialect != "go"):
			covered = false
			doc.Symbols.Unknown = append(doc.Symbols.Unknown, ReviewUnknownFile{e.Path, ReviewDialectUnmeasured})
		default:
			before, after := reviewSnapshot(oldRead), reviewSnapshot(newRead)
			delta := Delta(e.Path, before.Result, after.Result, Sources{Before: before.Source, After: after.Source})
			if len(delta.Entries) != 0 {
				doc.Symbols.Files = append(doc.Symbols.Files, ReviewSymbolFile{Path: e.Path, Entries: delta.Entries})
			}
			for _, entry := range delta.Entries {
				switch entry.Kind {
				case "added", "removed":
					symbolChange = true
				case "changed":
					if entry.Before.SignatureFingerprint != entry.After.SignatureFingerprint {
						signatureChange = true
					}
				}
			}
			for _, r := range delta.Residuals {
				if r.Record == "symbol" {
					n := residual[r.Reason]
					residual[r.Reason] = [2]int{n[0] + r.Before, n[1] + r.After}
					covered = false
				}
			}
		}

		// Dependency edges: a side the tree lacks has none.
		oldDeps, newDeps := reviewDeps(row.Old, oldRead), reviewDeps(row.New, newRead)
		if oldDeps != nil && newDeps != nil && !reviewEdgesEqual(oldDeps.Edges, reviewMapMoves(newDeps.Edges, d.Moves)) {
			edgesDiffer = true
		}

		// E7 and E8, from the inventory and resource views of each side.
		if !complete {
			inputsKnown = false
		}
		rows, known := reviewInputs(e.Path, oldRead, newRead)
		inputsKnown = inputsKnown && known
		for _, r := range rows {
			if r.Status == DeltaAdded || r.Weakened == ReviewYes {
				inputsChanged = true
			}
			if r.Status == DeltaChanged && r.Weakened == ReviewUnknown {
				inputsKnown = false
			}
		}
		doc.Inputs = append(doc.Inputs, rows...)
		res, known, classChanged := reviewResources(e.Path, oldRead, newRead)
		inputsKnown = inputsKnown && known
		inputsChanged = inputsChanged || classChanged
		doc.Resources = append(doc.Resources, res...)
	}
	for _, s := range doc.Header.Skipped {
		if s.Reason == lang.SkipOversize || s.Reason == lang.SkipDeadline || s.Reason == lang.SkipBusy {
			limits[s.Reason] = true
		}
	}
	doc.Header.LimitsHit = slices.Sorted(maps.Keys(limits))
	slices.SortFunc(doc.Header.Skipped, func(a, b ReviewSkip) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Side, b.Side), cmp.Compare(a.Reason, b.Reason))
	})
	doc.Header.Skipped = slices.Compact(doc.Header.Skipped)
	for _, reason := range slices.Sorted(maps.Keys(residual)) {
		n := residual[reason]
		doc.Symbols.Residual = append(doc.Symbols.Residual, ReviewResidual{Reason: reason, Before: n[0], After: n[1]})
	}

	// E9. A tree the delta did not read fully hides changes from every
	// property.
	whole := d.Complete && covered
	p := ReviewProperties{SymbolSet: ReviewUnknown, SignatureText: ReviewUnknown,
		DependencyEdges: ReviewUnknown, NewSyntaxError: ReviewUnknown, ExternalInputs: ReviewUnknown}
	switch {
	case symbolChange:
		p.SymbolSet = ReviewNo
	case whole:
		p.SymbolSet = ReviewYes
	}
	switch {
	case signatureChange:
		p.SignatureText = ReviewNo
	case whole:
		p.SignatureText = ReviewYes
	}
	switch {
	case edgesDiffer:
		p.DependencyEdges = ReviewNo
	case d.Complete && len(d.Entries) == 0 && len(d.Moves) == 0 && len(d.Groups) == 0:
		// Identical trees: every edge is equal by construction.
		p.DependencyEdges = ReviewYes
	}
	switch {
	case inputsChanged:
		p.ExternalInputs = ReviewNo
	case d.Complete && inputsKnown:
		p.ExternalInputs = ReviewYes
	}
	doc.Properties = p
	return doc
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// reviewSide describes one side of a changed path and records its skip.
func reviewSide(doc *ReviewDoc, path, side string, id *FileIdentity, read *ReviewRead, limits map[string]bool) (*ReviewSide, *ReviewRead) {
	skip := func(reason string) (*ReviewSide, *ReviewRead) {
		doc.Header.Skipped = append(doc.Header.Skipped, ReviewSkip{Path: path, Side: side, Reason: reason})
		return &ReviewSide{Skipped: reason}, nil
	}
	switch {
	case id.Kind != "file":
		return skip(ReviewNotRegular)
	case read == nil || read.Err != "":
		return skip(ReviewUnreadable)
	case read.Result.Skipped != "":
		out, _ := skip(read.Result.Skipped)
		out.Dialect = read.Result.Dialect
		return out, nil
	}
	return &ReviewSide{Dialect: read.Result.Dialect, Complete: !read.Result.Incomplete && read.Source != nil}, read
}

func firstSkip(row ReviewChanged) string {
	for _, s := range []*ReviewSide{row.Old, row.New} {
		if s != nil && s.Skipped != "" {
			return s.Skipped
		}
	}
	return "partial-input"
}

// reviewSnapshot is a side's read, or the attested empty snapshot of a side
// the tree lacks.
func reviewSnapshot(read *ReviewRead) ReviewRead {
	if read == nil {
		return ReviewRead{Source: []byte{}}
	}
	return *read
}

// reviewDeps is a side's complete dependency read, an empty one for a side
// the tree lacks, or nil when the side is not complete.
func reviewDeps(side *ReviewSide, read *ReviewRead) *ReviewDeps {
	switch {
	case side == nil:
		return &ReviewDeps{Complete: true}
	case read == nil || read.Deps == nil || !read.Deps.Complete:
		return nil
	}
	return read.Deps
}

// reviewMapMoves writes each edge to a moved file under its old path, so a
// pure move is not an edge change.
func reviewMapMoves(edges []ReviewEdge, moves []DeltaMove) []ReviewEdge {
	back := map[string]string{}
	for _, m := range moves {
		back[m.To] = m.From
	}
	out := slices.Clone(edges)
	for i, e := range out {
		if from, ok := back[e.To]; ok && e.Resolution == "file" {
			out[i].To = from
		}
	}
	return out
}

func reviewEdgesEqual(a, b []ReviewEdge) bool {
	order := func(x, y ReviewEdge) int {
		return cmp.Or(cmp.Compare(x.Kind, y.Kind), cmp.Compare(x.Resolution, y.Resolution),
			cmp.Compare(x.To, y.To), cmp.Compare(x.Version, y.Version))
	}
	a, b = slices.Clone(a), slices.Clone(b)
	slices.SortFunc(a, order)
	slices.SortFunc(b, order)
	return slices.Equal(slices.Compact(a), slices.Compact(b))
}

type reviewInputID struct {
	kind               InputKind
	path, entity, fact string
	occurrence         int
}

// reviewInventory keys a side's inventory by kind, path, entity, fact and
// occurrence in source order, never by line.
func reviewInventory(path string, read *ReviewRead) (map[reviewInputID]string, bool) {
	out := map[reviewInputID]string{}
	if read == nil {
		return out, true
	}
	known := true
	seen := map[reviewInputID]int{}
	for _, e := range Inventory([]FileResult{{Path: path, Result: read.Result}}) {
		id := reviewInputID{kind: e.Kind, path: e.Source.Path, entity: e.Source.Entity, fact: e.Source.Fact}
		seen[id]++
		id.occurrence = seen[id]
		out[id] = e.PinClass
		known = known && e.PinClass != "unknown"
	}
	return out, known
}

func reviewInputs(path string, oldRead, newRead *ReviewRead) ([]ReviewInputRow, bool) {
	before, k1 := reviewInventory(path, oldRead)
	after, k2 := reviewInventory(path, newRead)
	var rows []ReviewInputRow
	row := func(id reviewInputID, status string) ReviewInputRow {
		return ReviewInputRow{Kind: id.kind, Path: id.path, Entity: id.entity, Fact: id.fact,
			Occurrence: id.occurrence, Status: status, PinBefore: before[id], PinAfter: after[id]}
	}
	for id, pin := range before {
		switch next, ok := after[id]; {
		case !ok:
			rows = append(rows, row(id, DeltaRemoved))
		case next != pin:
			r := row(id, DeltaChanged)
			r.Weakened = ReviewWeakened(id.kind, pin, next)
			rows = append(rows, r)
		}
	}
	for id := range after {
		if _, ok := before[id]; !ok {
			rows = append(rows, row(id, DeltaAdded))
		}
	}
	slices.SortFunc(rows, func(a, b ReviewInputRow) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Entity, b.Entity),
			cmp.Compare(a.Fact, b.Fact), cmp.Compare(a.Occurrence, b.Occurrence))
	})
	return rows, k1 && k2
}

type reviewResID struct {
	tool, mode, typ, name, provider string
	occurrence                      int
}

func reviewResourceSet(read *ReviewRead) (map[reviewResID]map[string]string, bool) {
	out := map[reviewResID]map[string]string{}
	if read == nil || read.Resources == nil {
		return out, true
	}
	known := read.Resources.Complete
	seen := map[reviewResID]int{}
	for _, r := range read.Resources.Resources {
		id := reviewResID{r.Tool, r.Mode, r.Type, r.Name, r.Provider, 0}
		seen[id]++
		id.occurrence = seen[id]
		out[id] = r.Attrs
		for _, class := range r.Attrs {
			known = known && class != "unknown"
		}
	}
	return out, known
}

func reviewResources(path string, oldRead, newRead *ReviewRead) ([]ReviewResRow, bool, bool) {
	before, k1 := reviewResourceSet(oldRead)
	after, k2 := reviewResourceSet(newRead)
	var rows []ReviewResRow
	classChanged := false
	row := func(id reviewResID, status string) ReviewResRow {
		return ReviewResRow{Path: path, Tool: id.tool, Mode: id.mode, Type: id.typ, Name: id.name,
			Provider: id.provider, Occurrence: id.occurrence, Status: status, Attrs: []ReviewAttrClass{}}
	}
	for id, attrs := range before {
		next, ok := after[id]
		if !ok {
			rows = append(rows, row(id, DeltaRemoved))
			continue
		}
		r := row(id, DeltaChanged)
		for _, name := range slices.Sorted(maps.Keys(attrs)) {
			if attrs[name] != next[name] {
				r.Attrs = append(r.Attrs, ReviewAttrClass{Path: name, ClassBefore: attrs[name], ClassAfter: next[name]})
				// A change is definite only between two known classes of two
				// complete reads: a class that became unknown is not one.
				if k1 && k2 && next[name] != "" && next[name] != "unknown" && attrs[name] != "unknown" {
					classChanged = true
				}
			}
		}
		for _, name := range slices.Sorted(maps.Keys(next)) {
			if _, ok := attrs[name]; !ok {
				r.Attrs = append(r.Attrs, ReviewAttrClass{Path: name, ClassAfter: next[name]})
			}
		}
		if len(r.Attrs) != 0 {
			rows = append(rows, r)
		}
	}
	for id := range after {
		if _, ok := before[id]; !ok {
			rows = append(rows, row(id, DeltaAdded))
		}
	}
	slices.SortFunc(rows, func(a, b ReviewResRow) int {
		return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Mode, b.Mode), cmp.Compare(a.Type, b.Type),
			cmp.Compare(a.Name, b.Name), cmp.Compare(a.Provider, b.Provider), cmp.Compare(a.Occurrence, b.Occurrence))
	})
	return rows, k1 && k2, classChanged
}
