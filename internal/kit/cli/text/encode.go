// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package text renders terminal tables and fields and writes JSON and NDJSON
// using only the standard library. Use Detect with the output stream to select
// terminal width and color, or pass zero Options for plain, full-width output.
package text

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// WriteJSON writes a value for a program. What a terminal would obey or turn around is escaped, so that
// text from somewhere else is safe on a screen too. A program reads the same value.
func WriteJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(quiet{w})
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func WriteLines[T any](w io.Writer, items []T) error {
	enc := json.NewEncoder(quiet{w})
	enc.SetEscapeHTML(false)
	for _, item := range items {
		if err := enc.Encode(item); err != nil {
			return err
		}
	}
	return nil
}

// quiet escapes what is allowed in JSON but moves the cursor or the direction of a line: the controls from
// U+007F to U+009F and the marks of direction. An encoder hands over whole values, so no character is cut.
type quiet struct{ w io.Writer }

func (q quiet) Write(b []byte) (int, error) {
	loud := func(r rune) bool {
		return r >= 0x7f && r <= 0x9f || r == 0x61c || r == 0x200e || r == 0x200f || r >= 0x202a && r <= 0x202e || r >= 0x2066 && r <= 0x2069
	}
	if !bytes.ContainsFunc(b, loud) {
		return q.w.Write(b)
	}
	var out bytes.Buffer
	for _, r := range string(b) {
		if loud(r) {
			fmt.Fprintf(&out, `\u%04x`, r)
		} else {
			out.WriteRune(r)
		}
	}
	if _, err := q.w.Write(out.Bytes()); err != nil {
		return 0, err
	}
	return len(b), nil
}
