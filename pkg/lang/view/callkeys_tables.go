package view

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
)

// The bounds of a caller's table file.
const (
	MaxCallTableBytes = 64 << 10
	maxCallTableRows  = 256
	maxCallKeyArg     = 16
)

// CallTables is a caller's call table, checked whole.
type CallTables struct {
	rows   []callRow
	digest string
}

var (
	callRowID     = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	callerFamily  = regexp.MustCompile(`^x\.[a-z0-9_.-]{1,62}$`)
	dottedModule  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(\.[A-Za-z_][A-Za-z0-9_]*)*$`)
	slashedModule = regexp.MustCompile(`^[A-Za-z0-9_@][A-Za-z0-9_.@:/-]{0,199}$`)
	callRowFields = []string{"id", "family", "dialect", "module", "member", "form", "key_arg", "key_name", "key_form"}
)

// ParseCallTables reads a table file: a strict JSON array of rows in the shape of the built-in
// tables, for the dialects go, python and script. Any fault refuses the whole file. An error names
// the row, counted from 0, and the rule, never the row's text. Provisional.
func ParseCallTables(data []byte) (CallTables, error) {
	if len(data) > MaxCallTableBytes {
		return CallTables{}, fmt.Errorf("call table is over %d bytes", MaxCallTableBytes)
	}
	var raw []json.RawMessage
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&raw); err != nil {
		return CallTables{}, errors.New("call table is not a JSON array")
	}
	if _, err := decoder.Token(); err != io.EOF {
		return CallTables{}, errors.New("call table has data after the array")
	}
	if len(raw) == 0 || len(raw) > maxCallTableRows {
		return CallTables{}, fmt.Errorf("call table needs 1 to %d rows", maxCallTableRows)
	}
	out := CallTables{digest: fmt.Sprintf("sha256:%x", sha256.Sum256(data))}
	ids, forms := map[string]bool{}, map[string]string{}
	for i, one := range raw {
		row, rule := parseCallRow(one)
		switch {
		case rule != "":
		case ids[row.ID]:
			rule = "the id repeats an earlier row"
		case forms[row.Family] != "" && forms[row.Family] != row.KeyForm:
			rule = "the key_form differs from an earlier row of the family"
		}
		if rule != "" {
			return CallTables{}, fmt.Errorf("call table row %d: %s", i, rule)
		}
		ids[row.ID], forms[row.Family] = true, row.KeyForm
		out.rows = append(out.rows, row)
	}
	return out, nil
}

// parseCallRow gives one checked row, or the rule it breaks.
func parseCallRow(data []byte) (row callRow, rule string) {
	// encoding/json matches field names without case and keeps the last of two, so the names are
	// checked first.
	decoder := json.NewDecoder(bytes.NewReader(data))
	if open, err := decoder.Token(); err != nil || open != json.Delim('{') {
		return row, "not an object"
	}
	seen := map[string]bool{}
	for decoder.More() {
		token, err := decoder.Token()
		name, _ := token.(string)
		var value json.RawMessage
		if err != nil || decoder.Decode(&value) != nil {
			return row, "not an object"
		}
		switch {
		case !slices.Contains(callRowFields, name):
			return row, "unknown field"
		case seen[name]:
			return row, "duplicate field"
		case string(value) == "null":
			return row, "null field"
		}
		seen[name] = true
	}
	if err := json.Unmarshal(data, &row); err != nil {
		return row, "a field has the wrong type"
	}
	row.caller = true
	switch {
	case !callRowID.MatchString(row.ID):
		return row, "the id must be 1 to 64 letters, digits, dots, dashes or underscores"
	case !callerFamily.MatchString(row.Family):
		return row, "the family must start with x."
	case row.Dialect != "go" && row.Dialect != "python" && row.Dialect != "script":
		return row, "unknown dialect"
	case row.Form != "key" && row.Form != "whole":
		return row, "unknown form"
	case !variableName.MatchString(row.Member):
		return row, "the member must be one name"
	case row.Dialect == "python" && !dottedModule.MatchString(row.Module),
		row.Dialect != "python" && !slashedModule.MatchString(row.Module):
		return row, "the module is not a module name of the dialect"
	case row.Form == "whole" && (seen["key_arg"] || seen["key_name"]):
		return row, "a whole row takes no key argument"
	case row.Form == "key" && !seen["key_arg"]:
		return row, "a key row needs key_arg"
	case row.KeyArg < 0 || row.KeyArg > maxCallKeyArg:
		return row, "key_arg is out of range"
	case seen["key_name"] && (row.Dialect != "python" || !variableName.MatchString(row.KeyName)):
		return row, "key_name is one name, for python only"
	case row.KeyForm != keyIdentifier && row.KeyForm != keyDotted && row.KeyForm != keyPath:
		return row, "key_form must be identifier, dotted or path"
	}
	if row.Dialect == "script" {
		row.Module = scriptModule(row.Module)
	}
	return row, ""
}

// ReadCallKeysWithTables reads the call sites of a caller's table in a bounded tree. Its results
// are not measured: no oracle graded the caller's callees. Provisional.
func ReadCallKeysWithTables(ctx context.Context, fsys fs.FS, tables CallTables, opts TreeOptions) (CallKeyResult, error) {
	if len(tables.rows) == 0 {
		return CallKeyResult{}, errors.New("no call table was parsed")
	}
	out := readCallRows(ctx, fsys, "caller", tables.rows, opts)
	measured := false
	out.Measured, out.TableDigest = &measured, tables.digest
	return out, nil
}

// calleeSet names the callees one dialect of a caller's table looks for.
type calleeSet struct {
	// modules holds each module and each dotted prefix of it. members holds module.member.
	modules, members map[string]bool
}

// callerCallees is nil for a built-in table that its own adapter reads: env and routes.
func callerCallees(rows []callRow, dialect string) *calleeSet {
	if len(rows) == 0 || !rows[0].caller && rows[0].Family != cryptoFamily {
		return nil
	}
	out := &calleeSet{modules: map[string]bool{}, members: map[string]bool{}}
	for _, row := range rows {
		if row.Dialect != dialect {
			continue
		}
		out.members[row.Module+"."+row.Member] = true
		out.modules[row.Module] = true
		for at := range len(row.Module) {
			if dialect == "python" && row.Module[at] == '.' {
				out.modules[row.Module[:at]] = true
			}
		}
	}
	return out
}
