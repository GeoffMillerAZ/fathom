package extractor

import (
	"bytes"
	"encoding/json"
	"path"
	"path/filepath"
	"sort"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// JSONExtractor implements Extractor for JSON files (.json).
// It uses encoding/json for a real parse and emits one KindJSONKey node per
// TOP-LEVEL key when the root is a JSON object.
//
// Design decisions:
//   - Only top-level keys are emitted; nested keys are intentionally skipped so
//     large files (e.g. package-lock.json) stay cheap to process.
//   - A root that is not a JSON object (array, scalar, null) has no nodes and
//     reads as incomplete. An empty object is complete.
//   - On invalid JSON the extractor returns nil, nil (best-effort).
//   - tsconfig*.json, jsconfig*.json and devcontainer.json are read with
//     comments and trailing commas.
//   - Line is the line of the key and EndLine the last line of its value. A
//     repeated key has the line of its first copy and no EndLine.
//   - Tier is TierVerified because the parse is real (not pattern-matched).
//   - Output is sorted by Name for determinism.
type JSONExtractor struct{}

// NewJSONExtractor returns a new JSONExtractor.
func NewJSONExtractor() *JSONExtractor { return &JSONExtractor{} }

// Extract parses JSON source bytes and returns one SymbolNode per top-level
// object key. Non-object roots and invalid JSON yield nil, nil.
func (j *JSONExtractor) Extract(service, relPath string, src []byte) ([]core.SymbolNode, error) {
	nodes, _, err := j.ExtractReport(service, relPath, src)
	return nodes, err
}

// ExtractReport is Extract and, when the file could not be decoded, the reason
// (ReportingExtractor).
func (j *JSONExtractor) ExtractReport(service, relPath string, src []byte) ([]core.SymbolNode, string, error) {
	pkg := pkgFromPath(relPath)

	if jsonTooDeep(src) {
		return nil, errTooDeep("json decode"), nil
	}
	src = JSONSource(relPath, src)
	var root map[string]json.RawMessage
	if err := json.Unmarshal(src, &root); err != nil || root == nil {
		// Not a JSON object (array/scalar/null/invalid): no nodes, no error.
		return nil, jsonReason(src, err), nil
	}

	if len(root) == 0 {
		return nil, "", nil
	}

	// Collect keys in sorted order for determinism.
	keys := make([]string, 0, len(root))
	for k := range root {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	ranges, err := jsonKeyRanges(src)
	if err != nil {
		return nil, incompleteReason("json decode", err), nil
	}

	nodes := make([]core.SymbolNode, 0, len(keys))
	for _, k := range keys {
		nodes = append(nodes, core.SymbolNode{
			Service:  service,
			Package:  pkg,
			Name:     k,
			Kind:     core.KindJSONKey,
			FilePath: relPath,
			Line:     ranges[k].line,
			EndLine:  ranges[k].end,
			Tier:     core.TierVerified,
		})
	}

	return nodes, "", nil
}

// JSONSource is src as the file's name says to read it: the three names that
// hold JSON with comments have their comments and trailing commas blanked. An
// unfinished block comment leaves src as it is, so the file reads as broken.
func JSONSource(relPath string, src []byte) []byte {
	base := path.Base(filepath.ToSlash(relPath))
	for _, pattern := range []string{"tsconfig*.json", "jsconfig*.json", "devcontainer.json"} {
		if ok, _ := path.Match(pattern, base); ok {
			if out, open := scanJSONC(src); open < 0 {
				return out
			}
		}
	}
	return src
}

// keyRange is the first and last line of one top-level key; end is 0 when the
// key is repeated.
type keyRange struct{ line, end int }

// jsonKeyRanges returns the lines of every top-level key of src, which the
// caller has decoded as an object.
func jsonKeyRanges(src []byte) (map[string]keyRange, error) {
	li := newLineIndex(src)
	dec := json.NewDecoder(bytes.NewReader(src))
	if _, err := dec.Token(); err != nil { // the opening brace
		return nil, err
	}
	ranges := map[string]keyRange{}
	for dec.More() {
		start := tokenStart(src, int(dec.InputOffset()))
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, _ := t.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, err
		}
		if first, repeated := ranges[key]; repeated {
			ranges[key] = keyRange{line: first.line}
			continue
		}
		ranges[key] = keyRange{li.line(start), li.line(int(dec.InputOffset()) - 1)}
	}
	return ranges, nil
}

// jsonReason is the reason for a file with no root object. An empty file has
// none. err is nil only for a valid document.
func jsonReason(src []byte, err error) string {
	if len(bytes.TrimSpace(src)) == 0 {
		return ""
	}
	if json.Valid(src) {
		return "json decode: the root is not an object"
	}
	return incompleteReason("json decode", err)
}
