package deps

import (
	"bytes"
	"path"
	"slices"
	"strings"
)

// loadFreeFormat is a file format whose definition gives no way to load another
// file. A match with a leading dot is an extension. Any other match is a whole
// file name.
type loadFreeFormat struct {
	match, reason, definition string
}

// loadFreeFormats is closed. A format joins it only when its definition has no
// construct that names another file to read. Markdown, JSON and YAML have
// tools and schemas that do, so they stay out.
var loadFreeFormats = []loadFreeFormat{
	{".csv", "comma-separated records of text fields", "https://www.rfc-editor.org/rfc/rfc4180"},
	{".jsonl", "one JSON value per line, with no reference between lines or files", "https://jsonlines.org/"},
	{".ndjson", "one JSON value per line, with no reference between lines or files", "https://jsonlines.org/"},
	{".txt", "plain text has no markup or directives", "https://www.rfc-editor.org/rfc/rfc2046#section-4.1.3"},
	{"go.sum", "module checksum lines", "https://go.dev/ref/mod#go-sum-files"},
	{"go.work.sum", "module checksum lines", "https://go.dev/ref/mod#workspaces"},
}

var pipLoadOptions = []string{"-r", "-c", "-e", "--requirement", "--constraint", "--editable"}

// formatWithoutLoads reports whether the file has a format in the table and
// shows no sign that a tool reads it as something that loads files.
func formatWithoutLoads(file string, src []byte) bool {
	base := path.Base(file)
	ext := path.Ext(base)
	if !slices.ContainsFunc(loadFreeFormats, func(f loadFreeFormat) bool { return f.match == base || f.match == ext }) {
		return false
	}
	if ext != ".txt" {
		return true
	}
	// CMake and pip give these names a language that loads files.
	lower := strings.ToLower(file)
	name := path.Base(lower)
	if name == "cmakelists.txt" || strings.Contains(name, "requirements") || strings.Contains(name, "constraints") ||
		slices.Contains(strings.Split(path.Dir(lower), "/"), "requirements") {
		return false
	}
	// A NUL byte means UTF-16 or binary, where the line scan below sees nothing.
	if bytes.IndexByte(src, 0) >= 0 {
		return false
	}
	text := strings.TrimPrefix(string(src), "\ufeff")
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		line = strings.TrimSpace(line)
		if slices.ContainsFunc(pipLoadOptions, func(option string) bool { return strings.HasPrefix(line, option) }) {
			return false
		}
	}
	return true
}
