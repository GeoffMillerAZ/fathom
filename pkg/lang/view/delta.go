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

// DeltaDocEntry records one added, removed or token-changed occurrence.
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
	exact  bool
	reason string
}

type deltaName struct{ owner, name string }

type deltaSnapshot struct {
	groups  map[DeltaIdentity][]deltaObservation
	names   map[deltaName]bool
	unknown int
}

type deltaCounts struct{ before, after int }

var deltaFingerprint = regexp.MustCompile(`^v1:sha256:[a-f0-9]{64}$`)

// Delta compares the exact Go fingerprints supplied by the door. It uses
// source bytes only to attest the snapshots and refuse comparisons that need
// context outside the landed fingerprint. Equal tokens produce no entry.
func Delta(path string, before, after lang.Result, sources ...Sources) DeltaDoc {
	doc := DeltaDoc{
		Path: path, Partial: before.Incomplete || after.Incomplete || before.Skipped != "" || after.Skipped != "",
		Entries: []DeltaDocEntry{}, Residuals: []DeltaDocResidual{},
	}
	doc.residual("fact", "outside-exact-scope", len(before.Facts), len(after.Facts))
	doc.residual("reference", "outside-exact-scope", len(before.References), len(after.References))
	doc.residual("unresolved", "outside-exact-scope", len(before.Unresolved), len(after.Unresolved))
	var src Sources
	if len(sources) != 0 {
		src = sources[0]
	}
	switch {
	case doc.Partial:
		doc.residual("symbol", "partial-input", len(before.Symbols), len(after.Symbols))
	case src.Before == nil || src.After == nil:
		doc.residual("symbol", "missing-source", len(before.Symbols), len(after.Symbols))
	case before.Dialect != after.Dialect && len(src.Before) != 0 && len(src.After) != 0:
		doc.residual("symbol", "dialect-changed", len(before.Symbols), len(after.Symbols))
	default:
		doc.compare(deltaRead(before, src.Before), deltaRead(after, src.After))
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

func deltaRead(result lang.Result, src []byte) deltaSnapshot {
	snapshot := deltaSnapshot{groups: map[DeltaIdentity][]deltaObservation{}, names: map[deltaName]bool{}}
	var scopes map[deltaSpan]deltaScope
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
		snapshot.names[deltaName{id.Owner, id.Name}] = true
		// Preserve the LX-5a projection until delta compares context fingerprints.
		symbol.ContextFingerprint = ""
		observation := deltaObservation{symbol: symbol, reason: "no-fingerprint"}
		if symbol.FingerprintWithheld == "implicit-repeat" {
			observation.reason = "const-group-context"
		}
		if result.Dialect == "go" && symbol.Node != nil {
			span := deltaSpan{symbol.Node.StartByte, symbol.Node.EndByte}
			if scope, ok := scopes[span]; ok {
				observation.exact = true
				switch {
				case scope.reason != "":
					observation.reason = scope.reason
				case symbol.FingerprintWithheld == "" && deltaFingerprint.MatchString(symbol.SignatureFingerprint) &&
					(scope.hasBody && deltaFingerprint.MatchString(symbol.BodyFingerprint) ||
						!scope.hasBody && symbol.BodyFingerprint == ""):
					observation.reason = ""
				}
			} else if symbol.SignatureFingerprint != "" || symbol.BodyFingerprint != "" {
				observation.reason = "node-context-unavailable"
			}
		}
		snapshot.groups[id] = append(snapshot.groups[id], observation)
	}
	return snapshot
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
		return cmp.Compare(a.symbol.Node.StartByte, b.symbol.Node.StartByte)
	})
	for i := 1; i < len(rows); i++ {
		if rows[i-1].symbol.Node.EndByte > rows[i].symbol.Node.StartByte {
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
		if (len(old) == 0 && before.names[name]) || (len(new) == 0 && after.names[name]) {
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
	case entry.Before.SignatureFingerprint != entry.After.SignatureFingerprint ||
		entry.Before.BodyFingerprint != entry.After.BodyFingerprint:
		entry.Kind = "changed"
	}
	return entry, ""
}

func (doc *DeltaDoc) residual(record, reason string, before, after int) {
	if before != 0 || after != 0 {
		doc.Residuals = append(doc.Residuals, DeltaDocResidual{record, reason, before, after})
	}
}
