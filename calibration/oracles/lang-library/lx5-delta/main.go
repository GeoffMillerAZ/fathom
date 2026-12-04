// Command lx5-delta checks both directions against independent native nodes.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type revision struct {
	Commit string `json:"commit"`
	Parent string `json:"parent"`
	Path   string `json:"path"`
	Before []byte `json:"before"`
	After  []byte `json:"after"`
}

type reading struct {
	Commit              string `json:"commit"`
	Path                string `json:"path"`
	Partial             bool   `json:"partial"`
	Added               int    `json:"added"`
	Removed             int    `json:"removed"`
	Changed             int    `json:"changed"`
	TokensEqual         int    `json:"tokens_equal"`
	NativeBefore        int    `json:"native_before"`
	NativeAfter         int    `json:"native_after"`
	ResidualBefore      int    `json:"residual_before"`
	ResidualAfter       int    `json:"residual_after"`
	InvalidEntries      int    `json:"invalid_entries"`
	MissingEntries      int    `json:"missing_entries"`
	ResidualMismatch    bool   `json:"residual_mismatch,omitempty"`
	PopulationMismatch  bool   `json:"population_mismatch,omitempty"`
	InvalidNativeChange bool   `json:"invalid_native_change,omitempty"`
}

type nativeOccurrence struct {
	nativeName
	ordinal int
}

type nativeChange struct {
	kind          string
	before, after *nativeNode
}

type residualClass struct{ record, reason string }
type sideCounts struct{ before, after int }

func expectedNative(old, next nativeSnapshot) (map[nativeOccurrence]nativeChange, map[residualClass]sideCounts, int) {
	expected := map[nativeOccurrence]nativeChange{}
	residuals := map[residualClass]sideCounts{}
	same := 0
	count := func(reason string, a, b int) {
		key := residualClass{"symbol", reason}
		r := residuals[key]
		residuals[key] = sideCounts{r.before + a, r.after + b}
	}
	type stem struct{ owner, name string }
	names := func(snapshot nativeSnapshot) map[stem]bool {
		out := make(map[stem]bool, len(snapshot.names))
		for id, group := range snapshot.names {
			key := stem{id.owner, id.name}
			present, seen := out[key]
			all := !seen || present
			for _, n := range group {
				all = all && n.context != nil && n.refusal == "" && n.exact
			}
			out[key] = all
		}
		return out
	}
	beforeNames, afterNames := names(old), names(next)
	groups := make(map[nativeName]bool, len(old.names)+len(next.names))
	for id := range old.names {
		groups[id] = true
	}
	for id := range next.names {
		groups[id] = true
	}
	for id := range groups {
		a, b := old.names[id], next.names[id]
		key := stem{id.owner, id.name}
		oldContext, oldName := beforeNames[key]
		nextContext, nextName := afterNames[key]
		crossKind := len(a) == 0 && oldName || len(b) == 0 && nextName
		switch {
		case id.owner == "":
			count("unknown-identity", len(a), len(b))
		case crossKind && (!oldContext || !nextContext):
			count("kind-changed", len(a), len(b))
		case unresolvedOrdinal(a) || unresolvedOrdinal(b):
			count("unknown-occurrence", len(a), len(b))
		default:
			for n := range max(len(a), len(b)) {
				before, after := at(a, n), at(b, n)
				want := nativeChange{before: before, after: after}
				switch {
				case before != nil && before.refusal != "":
					count(before.refusal, 1, boolCount(after != nil))
					continue
				case after != nil && after.refusal != "":
					count(after.refusal, boolCount(before != nil), 1)
					continue
				case before == nil:
					want.kind = "added"
				case after == nil:
					want.kind = "removed"
				case (before.context == nil) != (after.context == nil):
					count("context-unavailable", 1, 1)
					continue
				case slices.Equal(before.signature, after.signature) && slices.Equal(before.body, after.body) &&
					equivalentContext(before.context, after.context):
					same++
					continue
				default:
					want.kind = "changed"
				}
				expected[nativeOccurrence{id, n + 1}] = want
			}
		}
	}
	return expected, residuals, same
}

func unresolvedOrdinal(group []nativeNode) bool {
	if len(group) < 2 {
		return false
	}
	last := -1
	seenRepeats := map[[2]int]bool{}
	for _, node := range group {
		if !node.exact || node.start < last {
			return true
		}
		last = node.end
		if node.implicit {
			lines := [2]int{node.line, node.endLine}
			if seenRepeats[lines] {
				return true
			}
			seenRepeats[lines] = true
		}
	}
	return false
}

func boolCount(b bool) int {
	if b {
		return 1
	}
	return 0
}

func at(group []nativeNode, n int) *nativeNode {
	if n < len(group) {
		return &group[n]
	}
	return nil
}

var nativeDigest = regexp.MustCompile(`^v1:sha256:[a-f0-9]{64}$`)

func matchesNative(got *lang.Symbol, want *nativeNode, id nativeName) bool {
	if want == nil || got == nil {
		return want == nil && got == nil
	}
	if got.Kind != id.kind || got.Name != id.name || got.Package != id.owner || got.Key != id.owner+"."+id.name {
		return false
	}
	if want.context != nil && !nativeDigest.MatchString(got.ContextFingerprint) {
		return false
	}
	if want.implicit {
		return got.Node == nil && got.FingerprintWithheld == "implicit-repeat" &&
			got.Line == want.line && got.EndLine == want.endLine
	}
	return got.Node != nil && want.start == got.Node.StartByte && want.end == got.Node.EndByte
}

func grade(rev revision, left, right lang.Result, doc view.DeltaDoc) reading {
	old, oldErr := parseNative(rev.Before)
	next, nextErr := parseNative(rev.After)
	partial := left.Incomplete || left.Skipped != "" || right.Incomplete || right.Skipped != ""
	out := reading{Commit: rev.Commit, Path: rev.Path, Partial: partial,
		NativeBefore: old.count, NativeAfter: next.count, InvalidNativeChange: (oldErr != nil || nextErr != nil) && !partial}
	want := map[nativeOccurrence]nativeChange{}
	suppressed := map[residualClass]sideCounts{}
	if partial {
		suppressed[residualClass{"symbol", "partial-input"}] = sideCounts{len(left.Symbols), len(right.Symbols)}
	} else if oldErr == nil && nextErr == nil {
		want, suppressed, out.TokensEqual = expectedNative(old, next)
		out.PopulationMismatch = old.count != len(left.Symbols) || next.count != len(right.Symbols)
	}
	for key, value := range map[string]sideCounts{
		"reference":  {len(left.References), len(right.References)},
		"unresolved": {len(left.Unresolved), len(right.Unresolved)},
		"fact":       {len(left.Facts), len(right.Facts)},
	} {
		suppressed[residualClass{key, "outside-exact-scope"}] = value
	}
	observed := map[residualClass]sideCounts{}
	for _, residual := range doc.Residuals {
		key := residualClass{residual.Record, residual.Reason}
		if _, duplicate := observed[key]; duplicate || residual.Before < 0 || residual.After < 0 {
			out.ResidualMismatch = true
		}
		observed[key] = sideCounts{residual.Before, residual.After}
		if residual.Record == "symbol" {
			out.ResidualBefore += residual.Before
			out.ResidualAfter += residual.After
		}
	}
	maps.DeleteFunc(suppressed, func(_ residualClass, counts sideCounts) bool { return counts == (sideCounts{}) })
	out.ResidualMismatch = out.ResidualMismatch || doc.Partial != partial || !maps.Equal(observed, suppressed)
	seen := map[nativeOccurrence]bool{}
	for _, got := range doc.Entries {
		id := nativeOccurrence{nativeName{got.Identity.Kind, got.Identity.Name, got.Identity.Owner}, got.Identity.Occurrence}
		native, ok := want[id]
		if !ok || seen[id] || got.Identity.Dialect != "go" || native.kind != got.Kind ||
			!matchesNative(got.Before, native.before, id.nativeName) || !matchesNative(got.After, native.after, id.nativeName) {
			out.InvalidEntries++
			continue
		}
		seen[id] = true
		switch got.Kind {
		case "added":
			out.Added++
		case "removed":
			out.Removed++
		case "changed":
			out.Changed++
		}
	}
	out.MissingEntries = len(want) - len(seen)
	if !partial && !out.InvalidNativeChange {
		out.PopulationMismatch = out.PopulationMismatch ||
			old.count != out.Removed+out.Changed+out.TokensEqual+out.ResidualBefore ||
			next.count != out.Added+out.Changed+out.TokensEqual+out.ResidualAfter
	}
	return out
}

func readRevision(ctx context.Context, reader *lang.Reader, rev revision) (reading, error) {
	before, after := rev.Before, rev.After
	read := func(src []byte) (lang.Result, error) {
		if len(src) == 0 {
			return lang.Result{}, nil
		}
		return reader.Extract(ctx, lang.File{Path: rev.Path, Src: src})
	}
	left, err := read(before)
	if err != nil {
		return reading{}, err
	}
	right, err := read(after)
	if err != nil {
		return reading{}, err
	}
	if before == nil {
		before = []byte{}
	}
	if after == nil {
		after = []byte{}
	}
	doc := view.Delta(rev.Path, left, right, view.Sources{Before: before, After: after})
	return grade(rev, left, right, doc), nil
}

func run(in io.Reader, out io.Writer) error {
	reader, err := lang.New()
	if err != nil {
		return err
	}
	defer reader.Close()
	decoder, encoder := json.NewDecoder(in), json.NewEncoder(out)
	failed := 0
	for {
		var rev revision
		if err := decoder.Decode(&rev); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return err
		}
		r, err := readRevision(context.Background(), reader, rev)
		if err != nil {
			return err
		}
		if err := encoder.Encode(r); err != nil {
			return err
		}
		if r.InvalidEntries != 0 || r.MissingEntries != 0 || r.ResidualMismatch ||
			r.PopulationMismatch || r.InvalidNativeChange {
			failed++
		}
	}
	if failed != 0 {
		return fmt.Errorf("native node comparison failed for %d file revisions", failed)
	}
	return nil
}

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
