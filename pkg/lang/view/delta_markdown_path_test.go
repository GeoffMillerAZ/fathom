package view_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func TestMarkdownDeltaRepeatedHeadingUsesParentPath(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	before := []byte("# A\n## Repeat\nold\n")
	after := []byte("# A\n## Repeat\nold\n# B\n## Repeat\nnew\n")
	read := func(src []byte) lang.Result {
		t.Helper()
		result, err := reader.Extract(t.Context(), lang.File{Path: "sample.md", Src: src})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	doc := view.Delta("sample.md", read(before), read(after), view.Sources{Before: before, After: after})
	var repeatEntry *view.DeltaDocEntry
	for i := range doc.Entries {
		if doc.Entries[i].Identity.Name == "Repeat" {
			repeatEntry = &doc.Entries[i]
		}
	}
	if repeatEntry == nil || repeatEntry.Kind != "added" {
		t.Fatalf("repeated heading should add only its new parent path, got %+v", doc)
	}
	var wire struct {
		Identity struct {
			Name        string   `json:"name"`
			HeadingPath []string `json:"heading_path"`
		} `json:"identity"`
	}
	encoded, err := json.Marshal(repeatEntry)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, &wire); err != nil {
		t.Fatal(err)
	}
	if wire.Identity.Name != "Repeat" || len(wire.Identity.HeadingPath) != 2 || wire.Identity.HeadingPath[0] != "B" || wire.Identity.HeadingPath[1] != "Repeat" {
		t.Fatalf("path identity = %s", encoded)
	}
	for _, residual := range doc.Residuals {
		if residual.Reason == "unknown-occurrence" {
			t.Fatalf("path-unique repeats must not remain unknown-occurrence: %+v", doc.Residuals)
		}
	}
}

func TestMarkdownDeltaPathRules(t *testing.T) {
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) lang.Result {
		t.Helper()
		result, err := reader.Extract(t.Context(), lang.File{Path: "sample.md", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	checkResidual := func(t *testing.T, doc view.DeltaDoc, reason string, before, after int) {
		t.Helper()
		for _, residual := range doc.Residuals {
			if residual.Record == "symbol" && residual.Reason == reason && residual.Before == before && residual.After == after {
				return
			}
		}
		t.Fatalf("missing %s residual %d/%d: %+v", reason, before, after, doc.Residuals)
	}
	t.Run("same path duplicate remains unknown occurrence", func(t *testing.T) {
		src := "# A\n## Repeat\nfirst\n## Repeat\nsecond\n# B\n## Repeat\nthird\n"
		doc := view.Delta("sample.md", read(src), read(src), view.Sources{Before: []byte(src), After: []byte(src)})
		checkResidual(t, doc, "unknown-occurrence", 2, 2)
	})
	t.Run("level skip builds direct parent path", func(t *testing.T) {
		before := "# A\n### Repeat\nold\n# B\n### Repeat\nold\n"
		after := "# A\n### Repeat\nold\n# B\n### Repeat\nnew\n"
		doc := view.Delta("sample.md", read(before), read(after), view.Sources{Before: []byte(before), After: []byte(after)})
		found := false
		for _, entry := range doc.Entries {
			if entry.Identity.Name == "Repeat" && entry.Kind == "changed" {
				var parts []string
				encoded, err := json.Marshal(entry.Identity.HeadingPath)
				if err != nil || json.Unmarshal(encoded, &parts) != nil {
					t.Fatalf("decode path %s: %v", encoded, err)
				}
				found = len(parts) == 2 && parts[0] == "B" && parts[1] == "Repeat"
			}
		}
		if !found {
			t.Fatalf("level skip path missing: %+v", doc)
		}
	})
	t.Run("equal written heading pairs through a relevelled ancestor", func(t *testing.T) {
		before := "# A\n## Repeat\nold\n# B\n## Repeat\nold\n"
		after := "## A\n## Repeat\nnew\n# B\n## Repeat\nold\n"
		doc := view.Delta("sample.md", read(before), read(after), view.Sources{Before: []byte(before), After: []byte(after)})
		for _, residual := range doc.Residuals {
			if residual.Reason == "unknown-identity" {
				t.Fatalf("same written ancestor should pair: %+v", doc)
			}
		}
		if len(doc.Entries) == 0 {
			t.Fatalf("changed child should be reported: %+v", doc)
		}
	})
	t.Run("relevelled ancestor with rewritten closing hashes fails M8", func(t *testing.T) {
		before := "# A\n## Repeat\nold\n# B\n## Repeat\nother\n"
		after := "## A ###\n### Repeat\nnew\n# B\n## Repeat\nother\n"
		doc := view.Delta("sample.md", read(before), read(after), view.Sources{Before: []byte(before), After: []byte(after)})
		checkResidual(t, doc, "unknown-identity", 2, 2)
	})
	t.Run("ancestor edit moves path identity without claiming leaf text changed", func(t *testing.T) {
		before := "# Old parent\n## Repeat\nleaf\n## Sibling\nstable\n# Other\n## Repeat\nother\n"
		after := "# New parent\n## Repeat\nleaf\n## Sibling\nstable\n# Other\n## Repeat\nother\n"
		doc := view.Delta("sample.md", read(before), read(after), view.Sources{Before: []byte(before), After: []byte(after)})
		var repeatKinds []string
		for _, entry := range doc.Entries {
			if entry.Identity.Name == "Repeat" {
				repeatKinds = append(repeatKinds, entry.Kind)
			}
			if entry.Identity.Name == "Sibling" {
				t.Fatalf("unique name sibling should keep its flat identity: %+v", doc)
			}
		}
		if len(repeatKinds) != 2 || repeatKinds[0] != "added" || repeatKinds[1] != "removed" {
			t.Fatalf("ancestor move outcomes = %v, doc %+v", repeatKinds, doc)
		}
	})
	t.Run("userinfo difference in ancestor is unknown identity", func(t *testing.T) {
		before := "# https://alice@example.test/A\n## Repeat\nleaf\n# Other\n## Repeat\nother\n"
		after := "# https://bob@example.test/A\n## Repeat\nleaf\n# Other\n## Repeat\nother\n"
		doc := view.Delta("sample.md", read(before), read(after), view.Sources{Before: []byte(before), After: []byte(after)})
		checkResidual(t, doc, "unknown-identity", 2, 2)
	})
	t.Run("ancestor with withheld exactness fails pair", func(t *testing.T) {
		before := read("# A\n## Repeat\nleaf\n# B\n## Repeat\nother\n")
		after := read("# A\n## Repeat\nleaf\n# B\n## Repeat\nchanged\n")
		for i := range before.Symbols {
			if before.Symbols[i].Name == "A" {
				before.Symbols[i].SignatureFingerprint = ""
			}
		}
		oldSrc, newSrc := []byte("# A\n## Repeat\nleaf\n# B\n## Repeat\nother\n"), []byte("# A\n## Repeat\nleaf\n# B\n## Repeat\nchanged\n")
		doc := view.Delta("sample.md", before, after, view.Sources{Before: oldSrc, After: newSrc})
		checkResidual(t, doc, "unknown-identity", 1, 1)
	})
	t.Run("path member without exact fingerprints is no-fingerprint", func(t *testing.T) {
		beforeSource := "# A\n## Repeat\nleaf\n# B\n## Repeat\nother\n"
		afterSource := "# A\n## Repeat\nleaf\n# B\n## Repeat\nother\n"
		before, after := read(beforeSource), read(afterSource)
		for i := range after.Symbols {
			if after.Symbols[i].Name == "Repeat" && after.Symbols[i].Line == 2 {
				after.Symbols[i].BodyFingerprint = ""
			}
		}
		doc := view.Delta("sample.md", before, after, view.Sources{Before: []byte(beforeSource), After: []byte(afterSource)})
		checkResidual(t, doc, "no-fingerprint", 1, 1)
	})
	t.Run("top-level repeated path beside nested repeat", func(t *testing.T) {
		before := "# Repeat\nroot\n# A\n## Repeat\nchild\n"
		after := "# Repeat\nroot\n# A\n## Repeat\nchanged\n"
		doc := view.Delta("sample.md", read(before), read(after), view.Sources{Before: []byte(before), After: []byte(after)})
		found := false
		for _, entry := range doc.Entries {
			if entry.Identity.Name == "Repeat" && entry.Kind == "changed" {
				found = true
			}
		}
		if !found {
			t.Fatalf("top-level and nested paths collapsed: %+v", doc)
		}
	})
	t.Run("same ancestor name at separate depths remains distinct", func(t *testing.T) {
		before := "# Parent\n## A\n### Repeat\nfirst\n# Parent\n## B\n### Repeat\nsecond\n"
		after := "# Parent\n## A\n### Repeat\nfirst\n# Parent\n## B\n### Repeat\nchanged\n"
		doc := view.Delta("sample.md", read(before), read(after), view.Sources{Before: []byte(before), After: []byte(after)})
		found := false
		for _, entry := range doc.Entries {
			if entry.Identity.Name != "Repeat" {
				continue
			}
			var path []string
			encoded, err := json.Marshal(entry.Identity.HeadingPath)
			if err != nil || json.Unmarshal(encoded, &path) != nil {
				t.Fatalf("decode path %s: %v", encoded, err)
			}
			found = entry.Kind == "changed" && len(path) == 3 && path[0] == "Parent" && path[1] == "B" && path[2] == "Repeat"
		}
		if !found {
			t.Fatalf("same ancestor name at separate depths collapsed: %+v", doc)
		}
	})
	t.Run("dropped internal heading makes path tier unknown identity", func(t *testing.T) {
		// Tiling sees a heading dropped between two sections. A dropped first
		// heading leaves a valid preamble, which tiling cannot tell apart (P1).
		src := "# A\n## Repeat\nold\n# B\n## Repeat\nnew\n"
		result := read(src)
		for i := range result.Symbols {
			if result.Symbols[i].Name == "B" {
				result.Symbols = append(result.Symbols[:i], result.Symbols[i+1:]...)
				break
			}
		}
		doc := view.Delta("sample.md", result, read(src), view.Sources{Before: []byte(src), After: []byte(src)})
		checkResidual(t, doc, "unknown-identity", 2, 2)
	})
	t.Run("markdown kind boundary is not emitted", func(t *testing.T) {
		before, after := read("# Repeat\nold\n# Other\ntext\n"), read("# Other\ntext\n")
		before.Symbols[0].Kind = "OtherDocChunk"
		doc := view.Delta("sample.md", before, after, view.Sources{Before: []byte("# Repeat\nold\n# Other\ntext\n"), After: []byte("# Other\ntext\n")})
		for _, residual := range doc.Residuals {
			if residual.Reason == "kind-changed" {
				t.Fatalf("Markdown emitted kind-changed: %+v", doc)
			}
		}
	})
}

func TestHeadingPathEncodingIsInjectiveAndJSONArray(t *testing.T) {
	var a, b view.HeadingPath
	if err := json.Unmarshal([]byte(`["a","bc"]`), &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`["ab","c"]`), &b); err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("length-prefixed paths must be injective")
	}
	encoded, err := json.Marshal(a)
	if err != nil || string(encoded) != `["a","bc"]` {
		t.Fatalf("encoded %s, %v", encoded, err)
	}
	var roundTrip view.HeadingPath
	if err := json.Unmarshal(encoded, &roundTrip); err != nil || roundTrip != a {
		t.Fatalf("round trip %q != %q: %v", roundTrip, a, err)
	}
}

// markdownPathCase reads both sides through the door and returns the delta with
// each entry's wire heading path.
func markdownPathCase(t *testing.T, before, after string) (view.DeltaDoc, []markdownWireEntry) {
	t.Helper()
	reader, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	read := func(src string) lang.Result {
		t.Helper()
		result, err := reader.Extract(t.Context(), lang.File{Path: "sample.md", Src: []byte(src)})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	doc := view.Delta("sample.md", read(before), read(after), view.Sources{Before: []byte(before), After: []byte(after)})
	encoded, err := json.Marshal(doc.Entries)
	if err != nil {
		t.Fatal(err)
	}
	var wire []markdownWireEntry
	if err := json.Unmarshal(encoded, &wire); err != nil {
		t.Fatal(err)
	}
	return doc, wire
}

type markdownWireEntry struct {
	Kind     string `json:"kind"`
	Identity struct {
		Name        string   `json:"name"`
		HeadingPath []string `json:"heading_path"`
	} `json:"identity"`
}

func (e markdownWireEntry) String() string {
	return e.Kind + " " + strings.Join(e.Identity.HeadingPath, " > ")
}

func markdownSymbolResiduals(doc view.DeltaDoc) map[string][2]int {
	out := map[string][2]int{}
	for _, residual := range doc.Residuals {
		if residual.Record == "symbol" {
			out[residual.Reason] = [2]int{residual.Before, residual.After}
		}
	}
	return out
}

func TestMarkdownDeltaPathAcceptsPreambleBeforeFirstHeading(t *testing.T) {
	sections := "# A\n## Repeat\n%s\n# B\n## Repeat\nsame\n"
	for name, preamble := range map[string]string{
		"prose preamble": "An introduction before any heading.\n\n",
		"front matter":   "---\ntitle: Notes\n---\n",
	} {
		t.Run(name, func(t *testing.T) {
			before := preamble + strings.Replace(sections, "%s", "old", 1)
			after := preamble + strings.Replace(sections, "%s", "new", 1)
			doc, entries := markdownPathCase(t, before, after)
			if got := fmt.Sprint(entries); got != "[changed A > Repeat]" {
				t.Fatalf("entries = %s, doc %+v", got, doc)
			}
			residuals := markdownSymbolResiduals(doc)
			if _, ok := residuals["unknown-identity"]; ok {
				t.Fatalf("a preamble must leave the path tier usable: %+v", doc.Residuals)
			}
			if _, ok := residuals["unknown-occurrence"]; ok {
				t.Fatalf("path-unique repeats stayed unknown: %+v", doc.Residuals)
			}
		})
	}
}

func TestMarkdownDeltaPathKeysAreTheReportedNames(t *testing.T) {
	for _, tc := range []struct {
		name, kept, other string
	}{
		{"ssh git account", "ssh://git@example.test/r", "ssh://example.test/r"},
		{"oci digest image", "docker://alpine@sha256:0123abcd", "docker://sha256:0123abcd"},
	} {
		t.Run(tc.name+" in one document is two paths", func(t *testing.T) {
			src := "# " + tc.kept + "\n## Notes\nx\n# " + tc.other + "\n## Notes\ny\n"
			changed := "# " + tc.kept + "\n## Notes\nx\n# " + tc.other + "\n## Notes\ny2\n"
			doc, entries := markdownPathCase(t, src, changed)
			if got, want := fmt.Sprint(entries), "[changed "+tc.other+" > Notes]"; got != want {
				t.Fatalf("entries = %s, want %s, doc %+v", got, want, doc)
			}
			if residuals := markdownSymbolResiduals(doc); len(residuals) != 0 {
				t.Fatalf("distinct reported names collided: %+v", doc.Residuals)
			}
		})
		t.Run(tc.name+" across sides is a move", func(t *testing.T) {
			before := "# " + tc.kept + "\n## Notes\nx\n# Other\n## Notes\ny\n"
			after := "# " + tc.other + "\n## Notes\nx\n# Other\n## Notes\ny\n"
			doc, entries := markdownPathCase(t, before, after)
			var paths []string
			for _, entry := range entries {
				if entry.Identity.Name == "Notes" {
					paths = append(paths, entry.String())
				}
			}
			want := []string{"added " + tc.other + " > Notes", "removed " + tc.kept + " > Notes"}
			slices.Sort(paths)
			if !slices.Equal(paths, want) {
				t.Fatalf("Notes entries = %q, want %q, doc %+v", paths, want, doc)
			}
			if _, ok := markdownSymbolResiduals(doc)["unknown-identity"]; ok {
				t.Fatalf("distinct reported ancestors read as one path: %+v", doc.Residuals)
			}
		})
	}
	t.Run("preserved spelling is reported verbatim", func(t *testing.T) {
		before := "# ssh://git@example.test/r\n## Notes\nx\n# Other\n## Notes\ny\n"
		after := "# ssh://git@example.test/r\n## Notes\nx2\n# Other\n## Notes\ny\n"
		doc, entries := markdownPathCase(t, before, after)
		if got := fmt.Sprint(entries); got != "[changed ssh://git@example.test/r > Notes]" {
			t.Fatalf("entries = %s, doc %+v", got, doc)
		}
	})
	t.Run("reader-redacted credential stays out of the path", func(t *testing.T) {
		before := "# https://alice:s3cret@example.test/A\n## Notes\nx\n# Other\n## Notes\ny\n"
		after := "# https://alice:s3cret@example.test/A\n## Notes\nx2\n# Other\n## Notes\ny\n"
		doc, entries := markdownPathCase(t, before, after)
		if got := fmt.Sprint(entries); got != "[changed https://example.test/A > Notes]" {
			t.Fatalf("entries = %s, doc %+v", got, doc)
		}
		encoded, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), "s3cret") || strings.Contains(string(encoded), "alice") {
			t.Fatalf("credential reached the delta document: %s", encoded)
		}
	})
	t.Run("reader-redacted credential change is unknown identity", func(t *testing.T) {
		before := "# https://alice:one@example.test/A\n## Notes\nx\n# Other\n## Notes\ny\n"
		after := "# https://alice:two@example.test/A\n## Notes\nx\n# Other\n## Notes\ny\n"
		doc, entries := markdownPathCase(t, before, after)
		if len(entries) != 0 {
			t.Fatalf("a hidden credential change stated an entry: %v", entries)
		}
		// The ancestor's own name-tier pair and the Notes pair under it.
		if got := markdownSymbolResiduals(doc)["unknown-identity"]; got != [2]int{2, 2} {
			t.Fatalf("unknown-identity = %v, doc %+v", got, doc.Residuals)
		}
	})
}
