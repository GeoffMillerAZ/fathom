package view

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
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
	// ReviewAbsenceUnmeasured names a path whose symbol entries are listed,
	// while what has no entry is not shown to be kept (Python).
	ReviewAbsenceUnmeasured = "absence-unmeasured"
	ReviewPartialInput      = "partial-input"
	// ReviewResourcesFailed and ReviewResourcesIncomplete are why E8 did not
	// compare a path whose door read was complete: the resource reader
	// failed, or its read left a section unread or unknown.
	ReviewResourcesFailed     = "resources-failed"
	ReviewResourcesIncomplete = "resources-incomplete"
)

// ReviewCanceled is the reason a read or a dependency batch carries when the
// run was interrupted before it finished.
const ReviewCanceled = "canceled"

// Sources a header failure names.
const (
	ReviewSourceDeps      = "deps"
	ReviewSourceResources = "resources"
	// ReviewSourceSyntax is the E3 source: the check verb's second reading of
	// a side, which failed or was abandoned.
	ReviewSourceSyntax = "syntax"
)

// Reasons an E3 failure carries.
const (
	ReviewSecondReadingFailed    = "second-reading-failed"
	ReviewSecondReadingAbandoned = "second-reading-abandoned"
	// ReviewSourceNotDelta names a side whose read bytes are not the bytes
	// the tree delta hashed for it: the file changed between the two reads.
	// E3 withholds the side.
	ReviewSourceNotDelta = "source-not-delta"
)

// The cases of an E3 entry.
const (
	ReviewSyntaxChanged = "changed"
	ReviewSyntaxAdded   = "added"
)

// reviewSyntaxAdmitted is the fixed list of dialects E3 decides (LX-43e): Go
// and JavaScript. Python's check reads partial under F226. A dialect enters
// by a ruling with its own reading, and a test pins this list.
var reviewSyntaxAdmitted = []string{"go", "javascript"}

// ReviewSyntaxAdmitted returns the dialects E3 decides, sorted.
func ReviewSyntaxAdmitted() []string { return slices.Clone(reviewSyntaxAdmitted) }

// reviewLimits are the skip reasons that name a bound: a file, byte, memory
// or time limit of the read, never a property of the file.
var reviewLimits = map[string]bool{
	lang.SkipOversize: true, lang.SkipDeadline: true, lang.SkipBusy: true, "time-limit": true,
	"memory-limit": true, "byte-limit": true, "file-limit": true, "file-byte-limit": true,
}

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
// attribute path mapped to its class. Values are never carried: Marks holds a
// digest per path, which crosses the supervised child's pipe and is in no
// document.
type ReviewResource struct {
	Tool, Mode, Type, Name, Provider string
	Attrs                            map[string]string
	Marks                            map[string]string `json:",omitempty"`
}

// ReviewResources is the resource read of one side of a file. Complete is
// false when the read failed or left any section or attribute unknown; Err
// names a failed read.
type ReviewResources struct {
	Complete  bool
	Resources []ReviewResource
	Err       string
}

// ReviewClassMatch is one exact fileclass rule's verdict.
type ReviewClassMatch struct {
	Rule  string `json:"rule"`
	Class string `json:"class"`
}

// ReviewFileClass is the LX-44 fileclass fact of one side, passed through
// unchanged: Primary is test, generated, vendored or undecided, and empty
// when a read the rules needed failed, with Unknown naming why.
type ReviewFileClass struct {
	Matches         []ReviewClassMatch `json:"matches,omitempty"`
	Negations       []ReviewClassMatch `json:"negations,omitempty"`
	Primary         string             `json:"primary,omitempty"`
	Conflict        bool               `json:"conflict,omitempty"`
	ConflictUnknown bool               `json:"conflict_unknown,omitempty"`
	Unknown         []string           `json:"unknown,omitempty"`
}

// ReviewRead is the evidence read for one side of a changed path. Source is
// nil when the bytes were not read, and Err names why the door did not read
// them. Deps and Resources are nil when the side has no reader for them.
// Class is the side's fileclass fact.
type ReviewRead struct {
	Result    lang.Result
	Source    []byte
	Err       string
	Deps      *ReviewDeps
	Resources *ReviewResources
	Class     *ReviewFileClass
	// Check is the check verb's observation of the side, made by the verb's
	// own code from the reading above and, for a side of a file E3 would
	// list, its second reading. Nil when the bytes were not read.
	// CheckFailure names a second reading that failed or was abandoned.
	Check        *ReviewCheck
	CheckFailure string
}

// ReviewCheck is the part of the check verb's observation E3 reads: the
// dialect, the check state, whether the check ran, whether the reading was
// incomplete and the syntax error count.
type ReviewCheck struct {
	Dialect    string
	CheckState string
	Checked    bool
	Incomplete bool
	Count      int
}

// reviewDecided is N43e-D4: a side is decided when its dialect is admitted
// and its observation reads proven, checked and complete. Unobserved,
// ceiling, partial and unmeasured states are undecided. For Go (F213-R5) a
// side that counts an error is decided though the reader marks it incomplete:
// a Go count comes only from the Go parser's own error list on the same
// bytes. A side whose second reading failed or was abandoned is undecided,
// whatever its count (N43e-D6).
func reviewDecided(read *ReviewRead) bool {
	if read == nil || read.Err != "" || read.CheckFailure != "" || read.Check == nil {
		return false
	}
	c := read.Check
	if !slices.Contains(reviewSyntaxAdmitted, c.Dialect) || c.CheckState != "proven" || !c.Checked {
		return false
	}
	return !c.Incomplete || (c.Dialect == "go" && c.Count > 0)
}

// ReviewFile is a path the tree delta reports as added, removed or changed,
// with what was read of each side. A side is nil when the tree lacks the path
// or the entry is not a regular file.
type ReviewFile struct {
	Path     string
	Old, New *ReviewRead
}

// ReviewMoveFile is a move of the tree delta with the read of its old path
// in the old tree and its new path in the new tree.
type ReviewMoveFile struct {
	From, To string
	Old, New *ReviewRead
}

// ReviewInput is what Review composes: the tree delta of two roots, their
// labels, the reads of every added, removed and changed path and of both
// paths of every move, and the reason a side's dependency batch failed.
type ReviewInput struct {
	OldLabel, NewLabel string
	Delta              DeltaResult
	Files              []ReviewFile
	Moved              []ReviewMoveFile
	DepsErr            ReviewSides
	Settings           ReviewSettings
}

// ReviewDoc is the review of a change, schema version 1. Each section is the
// output of a source view: the files from TreeDelta, symbols from Delta,
// inputs from Inventory and resources from the static resource read. It
// carries no judgement and never says a change is safe.
type ReviewDoc struct {
	Header           ReviewHeader           `json:"header"`
	Files            ReviewFiles            `json:"files"`
	Changed          []ReviewChanged        `json:"changed_files"`
	Symbols          ReviewSymbols          `json:"symbols"`
	Inputs           []ReviewInputRow       `json:"inputs"`
	InputsUnknown    []ReviewSectionUnknown `json:"inputs_unknown"`
	Resources        []ReviewResRow         `json:"resources"`
	ResourcesUnknown []ReviewSectionUnknown `json:"resources_unknown"`
	Settings         []ReviewSettingRow     `json:"settings"`
	Syntax           []ReviewSyntaxEntry    `json:"syntax"`
	Properties       ReviewProperties       `json:"properties"`
	Tests            TestConservation       `json:"tests"`
}

// ReviewSyntaxEntry is E3, one file whose new side has a syntax error the old
// side did not: changed with a clean old side, or added with bytes the old
// tree does not hold. It carries the new side's error count and no position.
type ReviewSyntaxEntry struct {
	Path             string `json:"path"`
	Dialect          string `json:"dialect"`
	Case             string `json:"case"`
	SyntaxErrorCount int    `json:"syntax_error_count"`
}

// ReviewSyntax is E3 over the reads given (N43e-D5). A file is listed when it
// is changed in E1, both sides are decided, read the same dialect, the old
// side counts no error and the new side counts one or more; or when it is
// added in E1, its new side is decided and counts one or more, and the old
// tree, read whole, holds no file with its bytes. A moved, removed or skipped
// file is never listed. A side counts only when the bytes its check read
// hash to the delta's identity for that side, so a verdict is never stated
// under another snapshot's hash. The caller runs it on the first readings to
// learn which sides need the second one, and Review runs it on the final reads.
func ReviewSyntax(in ReviewInput) []ReviewSyntaxEntry {
	files := map[string]ReviewFile{}
	for _, f := range in.Files {
		files[f.Path] = f
	}
	out := []ReviewSyntaxEntry{}
	for _, e := range in.Delta.Entries {
		f := files[e.Path]
		switch {
		case e.Status == DeltaChanged && e.Old.Kind == "file" && e.New.Kind == "file" &&
			reviewDecided(f.Old) && reviewDecided(f.New) && f.Old.Check.Dialect == f.New.Check.Dialect &&
			f.Old.Check.Count == 0 && f.New.Check.Count > 0 && reviewBound(f.Old, e.Old) && reviewBound(f.New, e.New):
			out = append(out, ReviewSyntaxEntry{Path: e.Path, Dialect: f.New.Check.Dialect,
				Case: ReviewSyntaxChanged, SyntaxErrorCount: f.New.Check.Count})
		case e.Status == DeltaAdded && e.New.Kind == "file" && reviewDecided(f.New) && f.New.Check.Count > 0 &&
			in.Delta.oldContent != nil && !in.Delta.oldHidden && !in.Delta.oldContent[e.New.SHA256] &&
			reviewBound(f.New, e.New):
			out = append(out, ReviewSyntaxEntry{Path: e.Path, Dialect: f.New.Check.Dialect,
				Case: ReviewSyntaxAdded, SyntaxErrorCount: f.New.Check.Count})
		}
	}
	slices.SortFunc(out, func(a, b ReviewSyntaxEntry) int { return cmp.Compare(a.Path, b.Path) })
	return out
}

// reviewBound reports whether the bytes a side's check read are the bytes the
// tree delta hashed for that side.
func reviewBound(read *ReviewRead, id *FileIdentity) bool {
	if read == nil || read.Source == nil || id == nil {
		return false
	}
	sum := sha256.Sum256(read.Source)
	return hex.EncodeToString(sum[:]) == id.SHA256
}

// reviewUnbound reports whether E3 withholds a side it could otherwise decide
// because its read bytes are not the delta's, so the header can say so.
func reviewUnbound(read *ReviewRead, id *FileIdentity) bool {
	return reviewDecided(read) && read.Source != nil && !reviewBound(read, id)
}

// ReviewSectionUnknown is a path E7 or E8 did not compare, the side that was
// not read complete and why. No row is built for it.
type ReviewSectionUnknown struct {
	Path   string `json:"path"`
	Side   string `json:"side"`
	Reason string `json:"reason"`
}

// ReviewFailure is a source read that failed: the dependency batch of a side
// (no path) or the resource read of one path. Each section that leans on it
// reads unknown.
type ReviewFailure struct {
	Source string `json:"source"`
	Side   string `json:"side"`
	Path   string `json:"path,omitempty"`
	Reason string `json:"reason"`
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
// trust identifiers (none), the limits hit, every skipped path and every
// failed source read.
type ReviewHeader struct {
	Old            ReviewTree      `json:"old"`
	New            ReviewTree      `json:"new"`
	Complete       bool            `json:"complete"`
	Refused        ReviewSides     `json:"refused"`
	Trust          []string        `json:"trust"`
	LimitsHit      []string        `json:"limits_hit"`
	Skipped        []ReviewSkip    `json:"skipped"`
	AmbiguousMoves int             `json:"ambiguous_moves"`
	Failures       []ReviewFailure `json:"failures"`
	Canceled       bool            `json:"canceled"`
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
// read. FileClass is the side's fileclass fact.
type ReviewSide struct {
	Dialect   string           `json:"dialect"`
	Complete  bool             `json:"complete"`
	Skipped   string           `json:"skipped,omitempty"`
	FileClass *ReviewFileClass `json:"file_class,omitempty"`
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
// exact token and authored context fingerprints. Equal fingerprints carry no entry.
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
			Failures: []ReviewFailure{},
		},
		Files: ReviewFiles{Added: []string{}, Removed: []string{}, Changed: []string{},
			Moved: nonNil(d.Moves), Groups: nonNil(d.Groups), Residuals: nonNil(d.Residuals)},
		Changed:          []ReviewChanged{},
		Symbols:          ReviewSymbols{Files: []ReviewSymbolFile{}, Residual: []ReviewResidual{}, Unknown: []ReviewUnknownFile{}},
		Inputs:           []ReviewInputRow{},
		InputsUnknown:    []ReviewSectionUnknown{},
		Resources:        []ReviewResRow{},
		ResourcesUnknown: []ReviewSectionUnknown{},
		Settings:         reviewSettingReads(in.Settings),
	}
	c := d.Counts
	doc.Header.Old.Files = c.Unchanged + c.Changed + c.Removed + c.Moved
	doc.Header.New.Files = c.Unchanged + c.Changed + c.Added + c.Moved
	for _, e := range d.Entries {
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
	depsFailed := false
	for _, f := range []struct{ side, reason string }{{"old", in.DepsErr.Old}, {"new", in.DepsErr.New}} {
		if f.reason != "" {
			depsFailed = true
			doc.Header.Failures = append(doc.Header.Failures, ReviewFailure{Source: ReviewSourceDeps, Side: f.side, Reason: f.reason})
		}
	}

	files := map[string]ReviewFile{}
	for _, f := range in.Files {
		files[f.Path] = f
		for _, s := range []struct {
			side string
			read *ReviewRead
		}{{"old", f.Old}, {"new", f.New}} {
			if s.read != nil && s.read.CheckFailure != "" {
				doc.Header.Failures = append(doc.Header.Failures,
					ReviewFailure{Source: ReviewSourceSyntax, Side: s.side, Path: f.Path, Reason: s.read.CheckFailure})
			}
		}
	}
	for _, e := range d.Entries {
		f := files[e.Path]
		if e.Old != nil && reviewUnbound(f.Old, e.Old) {
			doc.Header.Failures = append(doc.Header.Failures,
				ReviewFailure{Source: ReviewSourceSyntax, Side: "old", Path: e.Path, Reason: ReviewSourceNotDelta})
		}
		if e.New != nil && reviewUnbound(f.New, e.New) {
			doc.Header.Failures = append(doc.Header.Failures,
				ReviewFailure{Source: ReviewSourceSyntax, Side: "new", Path: e.Path, Reason: ReviewSourceNotDelta})
		}
	}
	doc.Syntax = ReviewSyntax(in)
	doc.Tests = reviewTests(in)
	st := reviewState{doc: &doc, residual: map[string][2]int{}, covered: true, inputsKnown: true}
	edgesDiffer := false
	for _, e := range d.Entries {
		f := files[e.Path]
		row := ReviewChanged{Path: e.Path, Status: e.Status}
		var oldRead, newRead *ReviewRead
		if e.Old != nil {
			row.Old, oldRead = reviewSide(&doc, e.Path, "old", e.Old, f.Old)
		}
		if e.New != nil {
			row.New, newRead = reviewSide(&doc, e.Path, "new", e.New, f.New)
		}
		doc.Changed = append(doc.Changed, row)
		st.compare(e.Path, row.Old, row.New, oldRead, newRead)

		// Dependency edges: a side the tree lacks has none.
		oldDeps, newDeps := reviewDeps(row.Old, oldRead), reviewDeps(row.New, newRead)
		if oldDeps != nil && newDeps != nil && !reviewEdgesEqual(oldDeps.Edges, reviewMapMoves(newDeps.Edges, d.Moves)) {
			edgesDiffer = true
		}
	}

	// Moves: both paths are read. A move whose paths route to different
	// dialects, or whose sides carry symbols, inputs or resources, or that
	// was not read complete, is a change under its path identity: its old
	// path removed and its new path added. Any other move leaves symbol_set
	// and external_inputs unknown, since the trees around it differ.
	moved := map[[2]string]ReviewMoveFile{}
	for _, m := range in.Moved {
		moved[[2]string{m.From, m.To}] = m
	}
	uncountedMove := false
	for _, m := range d.Moves {
		read, ok := moved[[2]string{m.From, m.To}]
		if !ok {
			uncountedMove = true
			continue
		}
		id := m.Identity
		oldSide, oldRead := reviewSide(&doc, m.From, "old", &id, read.Old)
		newSide, newRead := reviewSide(&doc, m.To, "new", &id, read.New)
		if oldSide.Complete && newSide.Complete && oldSide.Dialect == newSide.Dialect &&
			!reviewCarries(m.From, oldRead) && !reviewCarries(m.To, newRead) {
			uncountedMove = true
			continue
		}
		st.compare(m.From, oldSide, nil, oldRead, nil)
		st.compare(m.To, nil, newSide, nil, newRead)
	}

	for _, s := range doc.Header.Skipped {
		if reviewLimits[s.Reason] {
			limits[s.Reason] = true
		}
	}
	// A source read that failed on a limit (a dependency batch past the tree
	// deadline) is a limit hit too; its failure row stays as it is.
	for _, f := range doc.Header.Failures {
		if reviewLimits[f.Reason] {
			limits[f.Reason] = true
		}
		doc.Header.Canceled = doc.Header.Canceled || f.Reason == ReviewCanceled
	}
	// An interrupted run skips its remaining reads as canceled: the header
	// says the run was canceled.
	for _, s := range doc.Header.Skipped {
		doc.Header.Canceled = doc.Header.Canceled || s.Reason == ReviewCanceled
	}
	doc.Header.LimitsHit = nonNil(slices.Sorted(maps.Keys(limits)))
	slices.SortFunc(doc.Header.Skipped, func(a, b ReviewSkip) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Side, b.Side), cmp.Compare(a.Reason, b.Reason))
	})
	doc.Header.Skipped = slices.Compact(doc.Header.Skipped)
	slices.SortFunc(doc.Header.Failures, func(a, b ReviewFailure) int {
		return cmp.Or(cmp.Compare(a.Source, b.Source), cmp.Compare(a.Side, b.Side), cmp.Compare(a.Path, b.Path))
	})
	for _, list := range []*[]ReviewSectionUnknown{&doc.InputsUnknown, &doc.ResourcesUnknown} {
		slices.SortFunc(*list, func(a, b ReviewSectionUnknown) int {
			return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Side, b.Side))
		})
	}
	slices.SortFunc(doc.Inputs, func(a, b ReviewInputRow) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Entity, b.Entity),
			cmp.Compare(a.Fact, b.Fact), cmp.Compare(a.Occurrence, b.Occurrence))
	})
	slices.SortStableFunc(doc.Resources, func(a, b ReviewResRow) int { return cmp.Compare(a.Path, b.Path) })
	slices.SortFunc(doc.Symbols.Files, func(a, b ReviewSymbolFile) int { return cmp.Compare(a.Path, b.Path) })
	slices.SortFunc(doc.Symbols.Unknown, func(a, b ReviewUnknownFile) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	for _, reason := range slices.Sorted(maps.Keys(st.residual)) {
		n := st.residual[reason]
		doc.Symbols.Residual = append(doc.Symbols.Residual, ReviewResidual{Reason: reason, Before: n[0], After: n[1]})
	}

	// E9. A tree the delta did not read fully hides changes from every
	// property.
	whole := d.Complete && st.covered
	p := ReviewProperties{SymbolSet: ReviewUnknown, SignatureText: ReviewUnknown,
		DependencyEdges: ReviewUnknown, NewSyntaxError: ReviewUnknown, ExternalInputs: ReviewUnknown}
	switch {
	case st.symbolChange:
		p.SymbolSet = ReviewNo
	case whole && !uncountedMove:
		p.SymbolSet = ReviewYes
	}
	switch {
	case st.signatureChange:
		p.SignatureText = ReviewNo
	case whole:
		p.SignatureText = ReviewYes
	}
	switch {
	case depsFailed:
		// A side whose dependency batch failed decides nothing about edges.
	case edgesDiffer:
		p.DependencyEdges = ReviewNo
	case d.Complete && len(d.Entries) == 0 && len(d.Moves) == 0 && len(d.Groups) == 0:
		// Identical trees: every edge is equal by construction.
		p.DependencyEdges = ReviewYes
	}
	// N43e-D8: yes when E3 lists a file, otherwise unknown, never no. The
	// check can miss an error the old side already had.
	if len(doc.Syntax) != 0 {
		p.NewSyntaxError = ReviewYes
	}
	switch {
	case st.inputsChanged:
		p.ExternalInputs = ReviewNo
	case d.Complete && st.inputsKnown && !uncountedMove:
		p.ExternalInputs = ReviewYes
	}
	doc.Properties = p
	return doc
}

// reviewsDeltaDialect reports whether review lists a dialect's Delta entries.
func reviewsDeltaDialect(dialect string) bool {
	switch dialect {
	case "go", "java", "kotlin", "php", "python", "cue", "javascript", "bash", "markdown", "typescript":
		return true
	default:
		return reviewsBlockDialect(dialect)
	}
}

// reviewState accumulates what the per-path comparisons found.
type reviewState struct {
	doc                           *ReviewDoc
	residual                      map[string][2]int
	covered                       bool // every compared side read complete and compared by Delta
	symbolChange, signatureChange bool
	inputsKnown, inputsChanged    bool
}

// compare adds one path's E4, E7 and E8 to the document. A nil side is one
// the tree lacks: an attested empty side.
func (st *reviewState) compare(path string, oldSide, newSide *ReviewSide, oldRead, newRead *ReviewRead) {
	doc := st.doc
	sides := []struct {
		name string
		side *ReviewSide
		read *ReviewRead
	}{{"old", oldSide, oldRead}, {"new", newSide, newRead}}
	var unread []ReviewSectionUnknown
	for _, s := range sides {
		if s.side != nil && !s.side.Complete {
			unread = append(unread, ReviewSectionUnknown{Path: path, Side: s.name, Reason: cmp.Or(s.side.Skipped, ReviewPartialInput)})
		}
	}

	// E4: symbols, from Delta over both snapshots.
	dialect := ""
	for _, s := range []*ReviewSide{newSide, oldSide} {
		if s != nil && dialect == "" {
			dialect = s.Dialect
		}
	}
	switch {
	case len(unread) != 0:
		st.covered = false
		doc.Symbols.Unknown = append(doc.Symbols.Unknown, ReviewUnknownFile{path, unread[0].Reason})
	case !reviewsDeltaDialect(dialect) || (oldSide != nil && oldSide.Dialect != dialect) || (newSide != nil && newSide.Dialect != dialect):
		st.covered = false
		doc.Symbols.Unknown = append(doc.Symbols.Unknown, ReviewUnknownFile{path, ReviewDialectUnmeasured})
	case reviewsBlockDialect(dialect):
		st.covered = false
		doc.Symbols.Unknown = append(doc.Symbols.Unknown, ReviewUnknownFile{path, ReviewAbsenceUnmeasured})
		st.reviewBlockEntries(path, reviewSnapshot(oldRead), reviewSnapshot(newRead))
	default:
		// Outside Go an entry is a change delta found. That nothing else
		// changed is not measured: an import or an assignment can add a name
		// delta does not compare, and CUE is compared only in part. So such a
		// file never helps a property read yes.
		if dialect != "go" {
			st.covered = false
			doc.Symbols.Unknown = append(doc.Symbols.Unknown, ReviewUnknownFile{path, ReviewAbsenceUnmeasured})
		}
		before, after := reviewSnapshot(oldRead), reviewSnapshot(newRead)
		sources := Sources{Before: before.Source, After: after.Source}
		delta := Delta(path, before.Result, after.Result, sources)
		if dialect == "python" || dialect == "javascript" || dialect == "typescript" {
			// These signatures hold the comments and default values written
			// inside their brackets.
			for i, e := range delta.Entries {
				delta.Entries[i].Before, delta.Entries[i].After = unsigned(e.Before), unsigned(e.After)
			}
		}
		if len(delta.Entries) != 0 {
			doc.Symbols.Files = append(doc.Symbols.Files, ReviewSymbolFile{Path: path, Entries: delta.Entries})
		}
		for _, entry := range delta.Entries {
			// The properties speak of code, so a Markdown heading turns none.
			if dialect == "markdown" {
				break
			}
			switch entry.Kind {
			case "added", "removed":
				st.symbolChange = true
			case "changed":
				if entry.Before.SignatureFingerprint != entry.After.SignatureFingerprint {
					st.signatureChange = true
				}
			}
		}
		for _, r := range delta.Residuals {
			if r.Record == "symbol" {
				n := st.residual[r.Reason]
				st.residual[r.Reason] = [2]int{n[0] + r.Before, n[1] + r.After}
				st.covered = false
			}
		}
	}

	// A failed resource read is a header failure wherever it happens.
	for _, s := range sides {
		if s.read != nil && s.read.Resources != nil && s.read.Resources.Err != "" {
			doc.Header.Failures = append(doc.Header.Failures,
				ReviewFailure{Source: ReviewSourceResources, Side: s.name, Path: path, Reason: s.read.Resources.Err})
		}
	}

	// E7 and E8 compare only sides read complete: a side the door skipped,
	// could not read or read incomplete is unknown, never an empty side.
	if len(unread) != 0 {
		st.inputsKnown = false
		doc.InputsUnknown = append(doc.InputsUnknown, unread...)
		doc.ResourcesUnknown = append(doc.ResourcesUnknown, unread...)
		return
	}
	rows, known := reviewInputs(path, oldRead, newRead)
	st.inputsKnown = st.inputsKnown && known
	for _, r := range rows {
		if r.Status == DeltaAdded || r.Weakened == ReviewYes {
			st.inputsChanged = true
		}
		if r.Status == DeltaChanged && r.Weakened == ReviewUnknown {
			st.inputsKnown = false
		}
	}
	doc.Inputs = append(doc.Inputs, rows...)
	for _, s := range sides {
		if s.read == nil || s.read.Resources == nil {
			continue
		}
		switch {
		case s.read.Resources.Err != "":
			unread = append(unread, ReviewSectionUnknown{Path: path, Side: s.name, Reason: ReviewResourcesFailed})
		case !s.read.Resources.Complete:
			unread = append(unread, ReviewSectionUnknown{Path: path, Side: s.name, Reason: ReviewResourcesIncomplete})
		}
	}
	if len(unread) != 0 {
		st.inputsKnown = false
		doc.ResourcesUnknown = append(doc.ResourcesUnknown, unread...)
		return
	}
	res, known, classChanged := reviewResources(path, oldRead, newRead)
	st.inputsKnown = st.inputsKnown && known
	st.inputsChanged = st.inputsChanged || classChanged
	doc.Resources = append(doc.Resources, res...)
}

// reviewCarries reports whether a read side holds any symbol, inventory
// entry or resource.
func reviewCarries(path string, read *ReviewRead) bool {
	if read == nil {
		return false
	}
	return len(read.Result.Symbols) != 0 || len(Inventory([]FileResult{{Path: path, Result: read.Result}})) != 0 ||
		(read.Resources != nil && len(read.Resources.Resources) != 0)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// reviewSide describes one side of a path and records its skip. A read's
// Err is the door's reason for not reading the bytes.
func reviewSide(doc *ReviewDoc, path, side string, id *FileIdentity, read *ReviewRead) (*ReviewSide, *ReviewRead) {
	var class *ReviewFileClass
	if read != nil {
		class = read.Class
	}
	skip := func(reason, dialect string) (*ReviewSide, *ReviewRead) {
		doc.Header.Skipped = append(doc.Header.Skipped, ReviewSkip{Path: path, Side: side, Reason: reason})
		return &ReviewSide{Dialect: dialect, Skipped: reason, FileClass: class}, nil
	}
	switch {
	case id.Kind != "file":
		return skip(ReviewNotRegular, "")
	case read == nil:
		return skip(ReviewUnreadable, "")
	case read.Err != "":
		return skip(read.Err, "")
	case read.Result.Skipped != "":
		return skip(read.Result.Skipped, read.Result.Dialect)
	}
	return &ReviewSide{Dialect: read.Result.Dialect, Complete: !read.Result.Incomplete && read.Source != nil, FileClass: class}, read
}

// unsigned is the symbol without its signature text.
func unsigned(s *lang.Symbol) *lang.Symbol {
	if s == nil {
		return nil
	}
	c := *s
	c.Signature = ""
	return &c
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

func reviewResourceSet(read *ReviewRead) (map[reviewResID]ReviewResource, bool) {
	out := map[reviewResID]ReviewResource{}
	if read == nil || read.Resources == nil {
		return out, true
	}
	known := read.Resources.Complete
	seen := map[reviewResID]int{}
	for _, r := range read.Resources.Resources {
		id := reviewResID{r.Tool, r.Mode, r.Type, r.Name, r.Provider, 0}
		seen[id]++
		id.occurrence = seen[id]
		out[id] = r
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
	for id, was := range before {
		now, ok := after[id]
		attrs, next := was.Attrs, now.Attrs
		if !ok {
			rows = append(rows, row(id, DeltaRemoved))
			continue
		}
		r := row(id, DeltaChanged)
		for _, name := range slices.Sorted(maps.Keys(attrs)) {
			mark, marked := was.Marks[name]
			other, otherMarked := now.Marks[name]
			switch {
			case attrs[name] != next[name]:
				r.Attrs = append(r.Attrs, ReviewAttrClass{Path: name, ClassBefore: attrs[name], ClassAfter: next[name]})
				// A change is definite only between two known classes of two
				// complete reads: a class that became unknown is not one.
				if k1 && k2 && next[name] != "" && next[name] != "unknown" && attrs[name] != "unknown" {
					classChanged = true
				}
			case marked && otherMarked && (mark == "" || other == ""):
				r.Attrs = append(r.Attrs, ReviewAttrClass{Path: name, ClassBefore: "unknown", ClassAfter: "unknown"})
			case mark != other:
				r.Attrs = append(r.Attrs, ReviewAttrClass{Path: name, ClassBefore: attrs[name], ClassAfter: next[name]})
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
