package view

import (
	"cmp"
	"regexp"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// Sources supplies the bytes for the two corresponding door results. A
// non-nil empty slice attests an empty snapshot. Delta uses the first pair.
type Sources struct {
	Before, After []byte
}

// DeltaDoc is the provisional exact comparison of two file snapshots.
type DeltaDoc struct {
	Path      string             `json:"path"`
	Partial   bool               `json:"partial"`
	Entries   []DeltaDocEntry    `json:"entries"`
	Residuals []DeltaDocResidual `json:"residuals"`
}

// DeltaIdentity identifies an occurrence by dialect, kind, written name,
// known owner and one-based exact-node order among identical identities.
type DeltaIdentity struct {
	Dialect    string `json:"dialect"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	Owner      string `json:"owner"`
	Occurrence int    `json:"occurrence"`
}

// DeltaDocEntry records one added, removed or changed occurrence.
type DeltaDocEntry struct {
	Kind     string        `json:"kind"`
	Identity DeltaIdentity `json:"identity"`
	Before   *lang.Symbol  `json:"before,omitempty"`
	After    *lang.Symbol  `json:"after,omitempty"`
}

// DeltaDocResidual counts records lacking evidence for exact comparison. Counts
// on either side are observations and do not assert a change.
type DeltaDocResidual struct {
	Record string `json:"record"`
	Reason string `json:"reason"`
	Before int    `json:"before"`
	After  int    `json:"after"`
}

type deltaObservation struct {
	symbol lang.Symbol
	span   deltaSpan
	exact  bool
	reason string
}

type deltaName struct{ owner, name string }

type deltaSnapshot struct {
	groups  map[DeltaIdentity][]deltaObservation
	names   map[deltaName]bool // every exact occurrence of this name has contextual evidence
	unknown int
}

type deltaCounts struct{ before, after int }

var deltaFingerprint = regexp.MustCompile(`^v1:sha256:[a-f0-9]{64}$`)

// Delta compares the exact Go fingerprints supplied by the door. It uses
// source bytes to attest exact occurrence positions. Equal tokens and
// admitted context produce no entry.
func Delta(path string, before, after lang.Result, sources ...Sources) DeltaDoc {
	var src Sources
	if len(sources) != 0 {
		src = sources[0]
	}
	return compareFileDelta(path, before, after, src, true)
}

func compareFileDelta(path string, before, after lang.Result, src Sources, includeContext bool) DeltaDoc {
	doc := DeltaDoc{
		Path: path, Partial: before.Incomplete || after.Incomplete || before.Skipped != "" || after.Skipped != "",
		Entries: []DeltaDocEntry{}, Residuals: []DeltaDocResidual{},
	}
	doc.residual("fact", "outside-exact-scope", len(before.Facts), len(after.Facts))
	doc.residual("reference", "outside-exact-scope", len(before.References), len(after.References))
	doc.residual("unresolved", "outside-exact-scope", len(before.Unresolved), len(after.Unresolved))
	switch {
	case doc.Partial:
		doc.residual("symbol", "partial-input", len(before.Symbols), len(after.Symbols))
	case src.Before == nil || src.After == nil:
		doc.residual("symbol", "missing-source", len(before.Symbols), len(after.Symbols))
	case before.Dialect != after.Dialect && len(src.Before) != 0 && len(src.After) != 0:
		doc.residual("symbol", "dialect-changed", len(before.Symbols), len(after.Symbols))
	default:
		doc.compare(deltaRead(before, src.Before, includeContext), deltaRead(after, src.After, includeContext))
	}
	slices.SortFunc(doc.Entries, func(a, b DeltaDocEntry) int {
		x, y := a.Identity, b.Identity
		return cmp.Or(cmp.Compare(x.Dialect, y.Dialect), cmp.Compare(x.Kind, y.Kind), cmp.Compare(x.Name, y.Name),
			cmp.Compare(x.Owner, y.Owner), cmp.Compare(x.Occurrence, y.Occurrence))
	})
	slices.SortFunc(doc.Residuals, func(a, b DeltaDocResidual) int {
		return cmp.Or(cmp.Compare(a.Record, b.Record), cmp.Compare(a.Reason, b.Reason))
	})
	return doc
}

func deltaRead(result lang.Result, src []byte, includeContext bool) deltaSnapshot {
	snapshot := deltaSnapshot{groups: map[DeltaIdentity][]deltaObservation{}, names: map[deltaName]bool{}}
	var scopes deltaScopes
	if result.Dialect == "go" && len(result.Symbols) != 0 {
		scopes = goDeltaScopes(src)
	}
	for _, symbol := range result.Symbols {
		if result.Dialect == "" || symbol.Kind == "" || symbol.Name == "" || symbol.Package == "" ||
			symbol.Key != symbol.Package+"."+symbol.Name {
			snapshot.unknown++
			continue
		}
		id := DeltaIdentity{Dialect: result.Dialect, Kind: symbol.Kind, Name: symbol.Name, Owner: symbol.Package}
		if !includeContext {
			symbol.ContextFingerprint = ""
		}
		observation := deltaReadOccurrence(symbol, result.Dialect, scopes)
		name := deltaName{id.Owner, id.Name}
		hasContext := observation.hasContext()
		if previous, seen := snapshot.names[name]; seen {
			hasContext = previous && hasContext
		}
		snapshot.names[name] = hasContext
		snapshot.groups[id] = append(snapshot.groups[id], observation)
	}
	return snapshot
}

func deltaReadOccurrence(s lang.Symbol, dialect string, scopes deltaScopes) deltaObservation {
	observation := deltaObservation{symbol: s, reason: "no-fingerprint"}
	if dialect != "go" {
		return observation
	}
	contextual := deltaFingerprint.MatchString(s.ContextFingerprint)
	if s.FingerprintWithheld == "implicit-repeat" {
		observation.reason = "const-group-context"
		if contextual && s.Kind == "GoConst" && s.Node == nil &&
			s.SignatureFingerprint == "" && s.BodyFingerprint == "" {
			key := deltaRepeat{owner: s.Package, name: s.Name, line: s.Line, endLine: s.EndLine}
			if span, ok := scopes.repeats[key]; ok && span.start >= 0 {
				observation.span, observation.exact, observation.reason = span, true, ""
			}
		}
		return observation
	}
	if s.Node == nil {
		return observation
	}
	span := deltaSpan{s.Node.StartByte, s.Node.EndByte}
	scope, ok := scopes.spans[span]
	if !ok {
		if s.SignatureFingerprint != "" || s.BodyFingerprint != "" {
			observation.reason = "node-context-unavailable"
		}
		return observation
	}
	observation.span, observation.exact = span, true
	switch {
	case s.ContextFingerprint != "" && !contextual:
		observation.reason = "context-unavailable"
	case scope.reason != "" && !contextual:
		observation.reason = scope.reason
	case s.FingerprintWithheld == "" && deltaFingerprint.MatchString(s.SignatureFingerprint) &&
		(scope.hasBody && deltaFingerprint.MatchString(s.BodyFingerprint) || !scope.hasBody && s.BodyFingerprint == ""):
		observation.reason = ""
	}
	return observation
}

func (d deltaObservation) hasContext() bool {
	return d.exact && d.reason == "" && deltaFingerprint.MatchString(d.symbol.ContextFingerprint)
}

// orderDeltaGroup proves the ordinal in a repeated identity by disjoint
// native syntax-node offsets. A missing or overlapping node has no ordinal.
func orderDeltaGroup(rows []deltaObservation) bool {
	if len(rows) < 2 {
		return true
	}
	for _, row := range rows {
		if !row.exact {
			return false
		}
	}
	slices.SortFunc(rows, func(a, b deltaObservation) int {
		return cmp.Compare(a.span.start, b.span.start)
	})
	for i := 1; i < len(rows); i++ {
		if rows[i-1].span.end > rows[i].span.start {
			return false
		}
	}
	return true
}

func (doc *DeltaDoc) compare(before, after deltaSnapshot) {
	doc.residual("symbol", "unknown-identity", before.unknown, after.unknown)
	residuals := map[string]deltaCounts{}
	add := func(reason string, b, a int) {
		c := residuals[reason]
		residuals[reason] = deltaCounts{c.before + b, c.after + a}
	}
	compare := func(id DeltaIdentity, old, new []deltaObservation) {
		name := deltaName{id.Owner, id.Name}
		oldContext, oldName := before.names[name]
		newContext, newName := after.names[name]
		kindBoundary := len(old) == 0 && oldName || len(new) == 0 && newName
		if kindBoundary && (!oldContext || !newContext) {
			add("kind-changed", len(old), len(new))
			return
		}
		if !orderDeltaGroup(old) || !orderDeltaGroup(new) {
			add("unknown-occurrence", len(old), len(new))
			return
		}
		for i := range max(len(old), len(new)) {
			id.Occurrence = i + 1
			var left, right *deltaObservation
			var leftCount, rightCount int
			if i < len(old) {
				left, leftCount = &old[i], 1
			}
			if i < len(new) {
				right, rightCount = &new[i], 1
			}
			entry, reason := compareDeltaOccurrence(id, left, right)
			if reason != "" {
				add(reason, leftCount, rightCount)
			} else if entry.Kind != "" {
				doc.Entries = append(doc.Entries, entry)
			}
		}
	}
	for id, rows := range before.groups {
		compare(id, rows, after.groups[id])
	}
	for id, rows := range after.groups {
		if len(before.groups[id]) == 0 {
			compare(id, nil, rows)
		}
	}
	for reason, counts := range residuals {
		doc.residual("symbol", reason, counts.before, counts.after)
	}
}

func compareDeltaOccurrence(id DeltaIdentity, before, after *deltaObservation) (DeltaDocEntry, string) {
	entry := DeltaDocEntry{Identity: id}
	if before != nil {
		if before.reason != "" {
			return DeltaDocEntry{}, before.reason
		}
		entry.Before = &before.symbol
	}
	if after != nil {
		if after.reason != "" {
			return DeltaDocEntry{}, after.reason
		}
		entry.After = &after.symbol
	}
	switch {
	case entry.Before == nil:
		entry.Kind = "added"
	case entry.After == nil:
		entry.Kind = "removed"
	case before.hasContext() != after.hasContext():
		return DeltaDocEntry{}, "context-unavailable"
	case entry.Before.SignatureFingerprint != entry.After.SignatureFingerprint ||
		entry.Before.BodyFingerprint != entry.After.BodyFingerprint ||
		entry.Before.ContextFingerprint != entry.After.ContextFingerprint:
		entry.Kind = "changed"
	}
	return entry, ""
}

func (doc *DeltaDoc) residual(record, reason string, before, after int) {
	if before != 0 || after != 0 {
		doc.Residuals = append(doc.Residuals, DeltaDocResidual{record, reason, before, after})
	}
}
