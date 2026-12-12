package extractor

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"os"
	"sort"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// LX-3c N3c-B2, the population in its count-only form: the files of the
// pools and the cases of the LX-3 frozen corpus that a tree-sitter entry
// point reads, deduplicated by entry point and bytes, each read as the tree
// ProbeParse gives for its dialect and path. The test counts the distinct
// trees and those with tsErrorCount > 0, per entry point. It reads no root
// error flag. The input is a stream of JSON lines (id, path, dialect,
// source) staged by the reading runner, so the test stays out of the
// ordinary suite. A line whose dialect is not on the tags engine is not a
// tree-sitter read and is counted apart.
func TestLX3cB2Population(t *testing.T) {
	input := os.Getenv("FATHOM_LX3C_B2_INPUT")
	if input == "" {
		t.Skip("set FATHOM_LX3C_B2_INPUT to the staged pools and LX-3 corpus stream")
	}
	file, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	tags := map[string]bool{}
	for _, d := range TagsDialects() {
		tags[d] = true
	}
	type treeKey struct {
		entry string
		sum   [sha256.Size]byte
	}
	type tally struct {
		Trees      int `json:"trees"`
		ErrorTrees int `json:"error_trees"`
	}
	seen := map[treeKey]bool{}
	parsers := map[string]*tsengine.Parser{}
	defer func() {
		for _, p := range parsers {
			p.Close()
		}
	}()
	perEntry := map[string]*tally{}
	var lines, notTags, duplicates int
	rows := bufio.NewScanner(file)
	rows.Buffer(make([]byte, 64<<10), 64<<20)
	for rows.Scan() {
		var in struct {
			ID      string `json:"id"`
			Path    string `json:"path"`
			Dialect string `json:"dialect"`
			Source  []byte `json:"source"`
		}
		if err := json.Unmarshal(rows.Bytes(), &in); err != nil {
			t.Fatal(err)
		}
		lines++
		if !tags[in.Dialect] {
			notTags++
			continue
		}
		target, err := ProbeTargetForSource(in.Dialect, in.Path, in.Source)
		if err != nil {
			t.Fatalf("%s: %v", in.ID, err)
		}
		k := treeKey{target.EntryPoint, sha256.Sum256(in.Source)}
		if seen[k] {
			duplicates++
			continue
		}
		seen[k] = true
		p := parsers[target.Blob+"\x00"+target.EntryPoint]
		if p == nil {
			if p, err = tsengine.NewParser(context.Background(), target.Blob, target.EntryPoint); err != nil {
				t.Fatalf("%s: %v", in.ID, err)
			}
			parsers[target.Blob+"\x00"+target.EntryPoint] = p
		}
		res, err := ProbeParse(p, target, in.Source)
		if err != nil {
			t.Fatalf("%s: ProbeParse: %v", in.ID, err)
		}
		n, err := tsErrorCount(p, res.Tree)
		res.Tree.Close()
		if err != nil {
			t.Fatalf("%s: tsErrorCount: %v", in.ID, err)
		}
		c := perEntry[target.EntryPoint]
		if c == nil {
			c = &tally{}
			perEntry[target.EntryPoint] = c
		}
		c.Trees++
		if n > 0 {
			c.ErrorTrees++
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	var total tally
	entries := make([]string, 0, len(perEntry))
	for e, c := range perEntry {
		entries = append(entries, e)
		total.Trees += c.Trees
		total.ErrorTrees += c.ErrorTrees
	}
	sort.Strings(entries)
	for _, e := range entries {
		t.Logf("%s: %d distinct trees, %d with tsErrorCount > 0", e, perEntry[e].Trees, perEntry[e].ErrorTrees)
	}
	t.Logf("lines %d, not a tags dialect %d, duplicate (entry point, bytes) %d", lines, notTags, duplicates)
	t.Logf("distinct trees %d, with tsErrorCount > 0: %d (minimum 5000)", total.Trees, total.ErrorTrees)
	if out := os.Getenv("FATHOM_LX3C_B2_OUT"); out != "" {
		b, err := json.MarshalIndent(map[string]any{
			"lines": lines, "not_tags": notTags, "duplicates": duplicates,
			"trees": total.Trees, "error_trees": total.ErrorTrees, "per_entry_point": perEntry,
		}, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if total.ErrorTrees < 5000 {
		t.Errorf("N3c-B2 minimum not reached: %d distinct trees with tsErrorCount > 0, minimum 5000", total.ErrorTrees)
	}
}
