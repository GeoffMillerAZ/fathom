// Package langrowtest is test support for the row exports (HLP-3, HLP-15). It rebuilds a nested document from
// JSON Lines rows and nothing else, and encodes a nested document the way fathom-lang prints it, so a test can
// compare the two byte for byte. It is not part of the library door and no product code imports it.
package langrowtest

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// DepsNested encodes the nested deps document the way fathom-lang deps prints it.
func DepsNested(version int, files []deps.FileDeps) ([]byte, error) {
	if files == nil {
		files = []deps.FileDeps{}
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	err := enc.Encode(struct {
		SchemaVersion int             `json:"schema_version"`
		Files         []deps.FileDeps `json:"files"`
	}{version, files})
	return b.Bytes(), err
}

// DepsFiles rebuilds the files of a nested deps document from its rows. Each row is decoded strictly into the
// struct it mirrors, so a key a row carries and the struct lacks is an error. It returns the schema_version of
// the header and the files. The readers return empty arrays, never null, so a file's edges and unknowns are
// rebuilt as empty arrays when no row follows its file row.
func DepsFiles(lines []string) (version int, files []deps.FileDeps, err error) {
	strict := func(line string, into any) error {
		dec := json.NewDecoder(bytes.NewReader([]byte(line)))
		dec.DisallowUnknownFields()
		return dec.Decode(into)
	}
	for n, line := range lines {
		var kind struct {
			Row string `json:"row"`
		}
		if err := json.Unmarshal([]byte(line), &kind); err != nil {
			return 0, nil, fmt.Errorf("line %d: %w", n+1, err)
		}
		switch kind.Row {
		case "header":
			var h struct {
				Row           string          `json:"row"`
				RowsVersion   int             `json:"rows_version"`
				SchemaVersion int             `json:"schema_version"`
				Schema        json.RawMessage `json:"schema"`
				Tier          json.RawMessage `json:"tier"`
			}
			if err := strict(line, &h); err != nil || n != 0 || h.RowsVersion != 2 || !validDepsIdentity(h.Schema, h.Tier) {
				return 0, nil, fmt.Errorf("line %d: bad header: %v", n+1, err)
			}
			version = h.SchemaVersion
		case "file":
			var f struct {
				Row string `json:"row"`
				deps.FileDeps
			}
			if err := strict(line, &f); err != nil {
				return 0, nil, fmt.Errorf("line %d: %w", n+1, err)
			}
			f.Edges, f.Unknowns = []deps.Edge{}, []deps.Unknown{}
			files = append(files, f.FileDeps)
		case "edge":
			var e struct {
				Row  string `json:"row"`
				Path string `json:"path"`
				I    int    `json:"i"`
				deps.Edge
			}
			if err := strict(line, &e); err != nil || len(files) == 0 {
				return 0, nil, fmt.Errorf("line %d: bad edge row: %v", n+1, err)
			}
			cur := &files[len(files)-1]
			if e.Path != cur.Path || e.I != len(cur.Edges) {
				return 0, nil, fmt.Errorf("line %d: edge row out of order", n+1)
			}
			cur.Edges = append(cur.Edges, e.Edge)
		case "unknown":
			var u struct {
				Row  string `json:"row"`
				Path string `json:"path"`
				I    int    `json:"i"`
				deps.Unknown
			}
			if err := strict(line, &u); err != nil || len(files) == 0 {
				return 0, nil, fmt.Errorf("line %d: bad unknown row: %v", n+1, err)
			}
			cur := &files[len(files)-1]
			if u.Path != cur.Path || u.I != len(cur.Unknowns) {
				return 0, nil, fmt.Errorf("line %d: unknown row out of order", n+1)
			}
			cur.Unknowns = append(cur.Unknowns, u.Unknown)
		case "skip":
			var skip struct {
				Row     string `json:"row"`
				Path    string `json:"path"`
				Reason  string `json:"reason"`
				Subtree bool   `json:"subtree,omitempty"`
			}
			if err := strict(line, &skip); err != nil || skip.Path == "" || skip.Reason == "" {
				return 0, nil, fmt.Errorf("line %d: bad skip row: %v", n+1, err)
			}
		default:
			return 0, nil, fmt.Errorf("line %d: unknown row kind %q", n+1, kind.Row)
		}
	}
	return version, files, nil
}

// DepsRebuild rebuilds the nested deps document, as DepsNested prints it, from rows alone.
func DepsRebuild(lines []string) ([]byte, error) {
	version, files, err := DepsFiles(lines)
	if err != nil {
		return nil, err
	}
	return DepsNested(version, files)
}

// Both identity fields are absent on legacy rows, or carry the declared pair.
func validDepsIdentity(schema, tier json.RawMessage) bool {
	return len(schema) == 0 && len(tier) == 0 || string(schema) == `"deps-rows"` && string(tier) == `"provisional"`
}
