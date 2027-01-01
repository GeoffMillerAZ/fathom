package deps

import (
	"bytes"
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// LockSourceInTree is a Cargo entry with no source: a workspace member or a path dependency.
const LockSourceInTree = "in-tree"

// CargoMark is a mark with three values, yes, no and unknown. Reason is set when the value is unknown.
type CargoMark struct {
	Value  string `json:"value"`
	Reason string `json:"reason,omitempty"`
}

// CargoLockfile is the reading of one Cargo.lock. Entries is nil when Refused is set. Reading says whether the listing
// has been measured against cargo metadata.
type CargoLockfile struct {
	Format          string           `json:"format"`
	Reading         string           `json:"reading"`
	LockfileVersion int              `json:"lockfile_version,omitempty"`
	Refused         string           `json:"refused,omitempty"`
	Entries         []CargoLockEntry `json:"entries,omitempty"`
	// LicenceUnknown says why no entry has a licence: Cargo does not write one in Cargo.lock.
	LicenceUnknown string `json:"licence_unknown"`
}

// CargoLockEntry is one [[package]] or [[patch.unused]] table. StartByte, EndByte (exclusive) and Line locate it, from
// its header to its last value.
type CargoLockEntry struct {
	Name           string    `json:"name,omitempty"`
	NameUnknown    string    `json:"name_unknown,omitempty"`
	Version        string    `json:"version,omitempty"`
	VersionUnknown string    `json:"version_unknown,omitempty"`
	StartByte      int       `json:"start_byte"`
	EndByte        int       `json:"end_byte"`
	Line           int       `json:"line"`
	Source         string    `json:"source,omitempty"`
	SourceUnknown  string    `json:"source_unknown,omitempty"`
	Checksum       bool      `json:"checksum"`
	Dev            CargoMark `json:"dev"`
	Build          CargoMark `json:"build"`
	Optional       CargoMark `json:"optional"`
	UnusedPatch    bool      `json:"unused_patch"`
}

// cargoReading is measured because the listing equals cargo metadata on the graded workspaces (reading lp2-56b). One
// disagreement there makes it unmeasured again.
const cargoReading = "measured"

// Cargo accepts an underscore or XID_Start followed by XID_Continue or hyphens.
// Keep the spelling written in the lock, even when another name normalizes to it.
func cargoCrateName(name string) bool {
	for i, r := range name {
		if !cargoNameRune(r, i == 0) {
			return false
		}
	}
	return name != ""
}

func cargoNameRune(r rune, first bool) bool {
	if r < utf8.RuneSelf {
		return r == '_' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' ||
			!first && (r == '-' || '0' <= r && r <= '9')
	}
	// Unicode 17 DerivedCoreProperties.txt. Go supplies the ID categories.
	// The XID sets exclude characters whose compatibility decomposition
	// cannot occur in that position. TestCargoUnicodeClasses checks every rune.
	switch {
	case r == 0x037A, r == 0x309B, r == 0x309C, 0xFC5E <= r && r <= 0xFC63,
		r == 0xFDFA, r == 0xFDFB, 0xFE70 <= r && r <= 0xFE7E && r%2 == 0:
		return false
	case r == 0x0E33, r == 0x0EB3, r == 0xFF9E, r == 0xFF9F:
		return !first
	}
	if unicode.In(r, unicode.Pattern_Syntax, unicode.Pattern_White_Space) {
		return false
	}
	return unicode.IsLetter(r) || unicode.In(r, unicode.Nl, unicode.Other_ID_Start) ||
		!first && unicode.In(r, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc, unicode.Other_ID_Continue)
}

// ReadCargoLockfile lists every package and unused patch of a Cargo.lock of version 3 or 4, sorted by name, version
// and position. It runs no resolver and returns no URL and no checksum.
func ReadCargoLockfile(src []byte) CargoLockfile {
	out := CargoLockfile{Format: "cargo", Reading: cargoReading, LicenceUnknown: "not-in-lockfile"}
	out.LockfileVersion, out.Entries, out.Refused = readCargoLock(src, nil)
	return out
}

// readCargoLock also fills texts, when it is not nil, with the compared text of each entry by its start byte.
func readCargoLock(src []byte, texts map[int]lockText) (version int, entries []CargoLockEntry, refused string) {
	if len(src) > MaxLockfileBytes {
		return 0, nil, LockTooLarge
	}
	// The full decode rejects what the positional parser lets through, such as a repeated key.
	var doc map[string]any
	if !utf8.Valid(src) || toml.Unmarshal(src, &doc) != nil {
		return 0, nil, LockSyntaxError
	}
	v, _ := doc["version"].(int64)
	if v != 3 && v != 4 {
		return int(v), nil, LockUnsupportedVersion
	}
	listed, _ := doc["package"].([]any)
	patch, _ := doc["patch"].(map[string]any)
	unused, _ := patch["unused"].([]any)
	if _, ok := doc["package"]; !ok {
		return int(v), nil, LockNoPackages
	}

	type table struct {
		start           int
		entry, isUnused bool
		fields          map[string]string
	}
	var tables []table
	var p unstable.Parser
	p.Reset(src)
	for p.NextExpression() {
		e := p.Expression()
		var key []string
		first := -1
		for it := e.Key(); it.Next(); {
			if first < 0 {
				first = int(it.Node().Raw.Offset)
			}
			key = append(key, string(it.Node().Data))
		}
		switch e.Kind {
		case unstable.Table, unstable.ArrayTable:
			name := strings.Join(key, "\x00")
			isUnused := name == "patch\x00unused"
			tables = append(tables, table{
				start: bytes.LastIndexByte(src[:first], '\n') + 1, isUnused: isUnused,
				entry:  e.Kind == unstable.ArrayTable && (isUnused || name == "package"),
				fields: map[string]string{},
			})
		case unstable.KeyValue:
			if value := e.Value(); len(tables) > 0 && len(key) == 1 && value.Kind == unstable.String {
				tables[len(tables)-1].fields[key[0]] = string(value.Data)
			}
		}
	}
	if p.Error() != nil {
		return int(v), nil, LockSyntaxError
	}
	line, at := 1, 0
	for i, t := range tables {
		if !t.entry {
			continue
		}
		end := len(src)
		if i+1 < len(tables) {
			end = tables[i+1].start
		}
		start := t.start + bytes.IndexByte(src[t.start:], '[')
		line += bytes.Count(src[at:start], []byte("\n"))
		at = start
		e := cargoEntry(t.fields)
		e.StartByte, e.EndByte, e.Line, e.UnusedPatch = start, cargoTrimEnd(src, start, end), line, t.isUnused
		entries = append(entries, e)
		if texts != nil {
			texts[start] = lockText{t.fields["source"], t.fields["checksum"]}
		}
	}
	// An array written inline has no table of its own, and listing the rest would hide it.
	if len(entries) != len(listed)+len(unused) {
		return int(v), nil, LockBadEntry
	}
	slices.SortFunc(entries, func(a, b CargoLockEntry) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version), cmp.Compare(a.StartByte, b.StartByte))
	})
	return int(v), entries, ""
}

// cargoTrimEnd drops the blank and comment lines between a table and the next header.
func cargoTrimEnd(src []byte, start, end int) int {
	for {
		body := bytes.TrimRight(src[start:end], " \t\r\n")
		nl := bytes.LastIndexByte(body, '\n')
		if nl < 0 || !bytes.HasPrefix(bytes.TrimLeft(body[nl+1:], " \t"), []byte("#")) {
			return start + len(body)
		}
		end = start + nl
	}
}

func cargoEntry(f map[string]string) CargoLockEntry {
	absent := CargoMark{Value: "unknown", Reason: "not-in-lockfile"}
	e := CargoLockEntry{Checksum: f["checksum"] != "", Dev: absent, Build: absent, Optional: absent}
	switch name := f["name"]; {
	case name == "":
		e.NameUnknown = "not-written"
	case !cargoCrateName(name):
		e.NameUnknown = "not-a-package-name"
	default:
		e.Name = name
	}
	switch version := f["version"]; {
	case version == "":
		e.VersionUnknown = "not-written"
	case !tsjsExactVersion.MatchString(version):
		e.VersionUnknown = "not-a-version"
	default:
		e.Version = version
	}
	source, written := f["source"]
	scheme, rest, _ := strings.Cut(source, "+")
	_, commit, _ := strings.Cut(rest, "#")
	switch {
	case !written:
		e.Source = LockSourceInTree
	case (scheme == "registry" || scheme == "sparse") && rest != "":
		e.Source = LockSourceRegistry
	case scheme == "git" && commit != "":
		e.Source = LockSourceGit
	default:
		e.SourceUnknown = "unrecognized"
	}
	return e
}
