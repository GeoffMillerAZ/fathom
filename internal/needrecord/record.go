// Package needrecord defines the strict vendor evidence shared by the standalone
// command and the offline needs reader.
package needrecord

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"unicode/utf8"
)

const (
	Version         = 1
	MaxBytes        = 8 << 20
	Required        = "package-record-required"
	Inapplicable    = "package-record-inapplicable"
	Unreadable      = "package-record-unreadable"
	Symlink         = "package-record-symlink"
	NotRegular      = "package-record-not-regular"
	OpenUnsupported = "package-record-open-unsupported"
	TooBig          = "package-record-size-limit"
	Malformed       = "package-record-malformed"
	Schema          = "package-record-schema"
	Environment     = "package-record-environment"
	Provider        = "package-record-provider"
	BindingInput    = "package-record-binding-input"
	BindingLimit    = "package-record-binding-limit"
	Stale           = "package-record-stale"
	Outside         = "package-record-row-outside"
	MissingDir      = "package-record-row-missing-directory"
	Disagreement    = "package-record-tree-disagreement"
	Entry           = "package-record-entry-unlisted"
	Linkname        = "package-record-linkname-unlisted"
)

type Record struct {
	SchemaVersion    int               `json:"schema_version"`
	ProviderModule   string            `json:"provider_module"`
	ToolchainVersion string            `json:"toolchain_version"`
	GoEnv            map[string]string `json:"go_env"`
	VendorMode       string            `json:"vendor_mode"`
	RootDigests      map[string]string `json:"root_digests"`
	Modules          []byte            `json:"modules_txt"`
}

type Proof struct {
	SHA256        string `json:"sha256"`
	SchemaVersion int    `json:"schema_version"`
}

type Error struct{ Code, Detail string }

func (e *Error) Error() string       { return e.Detail }
func Fail(code, detail string) error { return &Error{Code: code, Detail: detail} }
func Code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return BindingInput
}

func Hash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func sumOK(s string) bool {
	if len(s) != 64 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// uniqueObject checks object boundaries and duplicate keys before typed decode.
func uniqueObject(d *json.Decoder) error {
	token, err := d.Token()
	if err != nil {
		return err
	}
	delim, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if delim == '{' {
			k, err := d.Token()
			if err != nil {
				return err
			}
			name, ok := k.(string)
			if !ok || seen[name] {
				return errors.New("duplicate or invalid record field")
			}
			seen[name] = true
		}
		if err := uniqueObject(d); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}

func Decode(data []byte) (Record, error) {
	var r Record
	if len(data) > MaxBytes {
		return r, Fail(TooBig, "the record exceeds 8 MiB")
	}
	if !utf8.Valid(data) {
		return r, Fail(Malformed, "the record is not UTF-8")
	}
	check := json.NewDecoder(bytes.NewReader(data))
	if err := uniqueObject(check); err != nil {
		return r, Fail(Malformed, err.Error())
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	// A legacy record omits both fields. If present, each must match
	// its schema constant, including when the JSON value is null.
	wire := struct {
		*Record
		Schema json.RawMessage `json:"schema"`
		Tier   json.RawMessage `json:"tier"`
	}{Record: &r}
	if err := d.Decode(&wire); err != nil {
		return r, Fail(Malformed, err.Error())
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return r, Fail(Malformed, "trailing record data")
	}
	matches := func(raw json.RawMessage, want string) bool {
		var got string
		return raw == nil || (json.Unmarshal(raw, &got) == nil && got == want)
	}
	if r.SchemaVersion != Version || !matches(wire.Schema, "package-record") || !matches(wire.Tier, "provisional") {
		return r, Fail(Schema, "unsupported package record schema")
	}
	if !importPath(r.ProviderModule) || r.Modules == nil {
		return r, Fail(Malformed, "the record is missing a provider module or strict list")
	}
	if len(r.RootDigests) != 1 || !sumOK(r.RootDigests["consumer"]) {
		return r, Fail(Malformed, "the record lacks a valid consumer root digest")
	}
	if r.VendorMode != "strict" || !validEnv(r.GoEnv, r.ToolchainVersion) {
		return r, Fail(Environment, "invalid strict vendor environment")
	}
	return r, nil
}

type Row struct {
	Dir  string
	Line int
}

func importPath(s string) bool {
	return fs.ValidPath(s) && s != "." && !strings.ContainsAny(s, "\\\t \r\n:\x00")
}

// Rows follows header ownership and source row order. Replacement-only footers
// supply no package rows. Version selection belongs to the producer.
func Rows(text []byte, module string) ([]Row, error) {
	var rows []Row
	seen := map[string]bool{}
	owner := ""
	for i, line := range strings.Split(string(text), "\n") {
		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "# "):
			fields := strings.Fields(strings.SplitN(line[2:], " => ", 2)[0])
			if len(fields) == 0 || len(fields) > 2 || !importPath(fields[0]) {
				return nil, Fail(Malformed, fmt.Sprintf("invalid module header at line %d", i+1))
			}
			owner = fields[0]
		case strings.HasPrefix(line, "## "):
			if owner == "" {
				return nil, Fail(Malformed, "annotation before a module header")
			}
		default:
			if owner == "" {
				return nil, Fail(Malformed, "package before a module header")
			}
			if !importPath(line) {
				if owner == module {
					return nil, Fail(Outside, "an invalid provider row cannot be confined")
				}
				return nil, Fail(Malformed, "invalid package row")
			}
			suffix := strings.TrimPrefix(line, module+"/")
			if owner == module {
				if line == module {
					suffix = "."
				} else if suffix == line {
					return nil, Fail(Outside, "provider package outside its module")
				}
				if seen[suffix] {
					return nil, Fail(Malformed, "duplicate provider package")
				}
				seen[suffix] = true
				rows = append(rows, Row{Dir: suffix, Line: i + 1})
			}
		}
	}
	return rows, nil
}
