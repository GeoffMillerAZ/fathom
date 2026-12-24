package deps

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// MaxLockfileBytes is the largest npm lockfile ReadLockfile reads.
const MaxLockfileBytes = 16 << 20

// Reasons ReadLockfile refuses a whole file. A refused file has no entries.
const (
	LockTooLarge           = "too-large"
	LockSyntaxError        = "syntax-error"
	LockVersion1           = "version-1"
	LockUnsupportedVersion = "unsupported-version"
	LockNoPackages         = "no-packages"
	LockDuplicateKey       = "duplicate-key"
	LockBadEntry           = "bad-entry"
)

// Classes of an entry's source. No URL is ever returned.
const (
	LockSourceRegistry = "registry"
	LockSourceGit      = "git"
	LockSourceArchive  = "archive"
	LockSourceLocal    = "local"
)

// Lockfile is the reading of one package-lock.json or npm-shrinkwrap.json. Entries is nil when Refused is set.
type Lockfile struct {
	LockfileVersion int         `json:"lockfile_version,omitempty"`
	Refused         string      `json:"refused,omitempty"`
	Entries         []LockEntry `json:"entries,omitempty"`
}

// LockEntry is one member of the file's packages object. Path is the install path, and the root project's is empty.
// Name is the package's own name. InstallName is set when the folder under node_modules has another name.
// StartByte, EndByte (exclusive) and Line locate the entry's object. A link takes its name, version and marks from
// its target, as npm does.
type LockEntry struct {
	Path           string `json:"path"`
	Name           string `json:"name,omitempty"`
	NameUnknown    string `json:"name_unknown,omitempty"`
	InstallName    string `json:"install_name,omitempty"`
	Version        string `json:"version,omitempty"`
	VersionUnknown string `json:"version_unknown,omitempty"`
	StartByte      int    `json:"start_byte"`
	EndByte        int    `json:"end_byte"`
	Line           int    `json:"line"`
	Dev            bool   `json:"dev"`
	Optional       bool   `json:"optional"`
	Peer           bool   `json:"peer"`
	DevOptional    bool   `json:"dev_optional"`
	Link           bool   `json:"link"`
	Bundled        bool   `json:"bundled"`
	Integrity      bool   `json:"integrity"`
	Source         string `json:"source,omitempty"`
	SourceUnknown  string `json:"source_unknown,omitempty"`
	// Licence is the canonical SPDX expression npm wrote on the entry, set only when LicenceState is listed. No other
	// written text is returned.
	Licence        string `json:"licence,omitempty"`
	LicenceState   string `json:"licence_state"`
	LicenceUnknown string `json:"licence_unknown,omitempty"`
}

var lockName = regexp.MustCompile(`^(@[A-Za-z0-9~_.-]+/)?[A-Za-z0-9~_-][A-Za-z0-9._~-]*$`)

type lockMember struct {
	key        string
	raw        json.RawMessage
	start, end int
}

type lockFields struct {
	name, version, resolved, integrity string
	entry                              LockEntry
}

// ReadLockfile lists every entry of an npm lockfile of version 2 or 3, sorted by install path. It runs no resolver,
// and it does not read the legacy dependencies object of version 2.
func ReadLockfile(src []byte) Lockfile {
	out, _ := readLockfile(src)
	return out
}

// lockText is what two files are compared by and no reading returns.
type lockText struct{ resolved, integrity string }

// readLockfile is ReadLockfile with the compared text of each entry by install path.
func readLockfile(src []byte) (Lockfile, map[string]lockText) {
	if len(src) > MaxLockfileBytes {
		return Lockfile{Refused: LockTooLarge}, nil
	}
	if !utf8.Valid(src) || !json.Valid(src) {
		return Lockfile{Refused: LockSyntaxError}, nil
	}
	top, refused := lockMembers(src, 0)
	if refused != "" {
		return Lockfile{Refused: refused}, nil
	}
	var out Lockfile
	var packages *lockMember
	for i, m := range top {
		switch m.key {
		case "lockfileVersion":
			if json.Unmarshal(m.raw, &out.LockfileVersion) != nil {
				return Lockfile{Refused: LockUnsupportedVersion}, nil
			}
		case "packages":
			packages = &top[i]
		}
	}
	switch {
	case out.LockfileVersion == 0 || out.LockfileVersion == 1:
		// npm reads a file with no version as version 1.
		out.Refused = LockVersion1
	case out.LockfileVersion != 2 && out.LockfileVersion != 3:
		out.Refused = LockUnsupportedVersion
	case packages == nil:
		out.Refused = LockNoPackages
	}
	if out.Refused != "" {
		return out, nil
	}
	members, refused := lockMembers(packages.raw, packages.start)
	if refused != "" {
		out.Refused = refused
		return out, nil
	}
	read := map[string]*lockFields{}
	texts := map[string]lockText{}
	line, at := 1, 0
	for _, m := range members {
		line += bytes.Count(src[at:m.start], []byte("\n"))
		at = m.start
		f, ok := lockEntry(m)
		if !ok {
			out.Refused = LockBadEntry
			return out, nil
		}
		f.entry.Line = line
		read[m.key] = f
		texts[m.key] = lockText{f.resolved, f.integrity}
	}
	for _, f := range read {
		out.Entries = append(out.Entries, lockFinish(f, read))
	}
	slices.SortFunc(out.Entries, func(a, b LockEntry) int { return strings.Compare(a.Path, b.Path) })
	return out, texts
}

// lockMembers returns the members of the object raw with their value ranges, offset by base. raw is valid JSON.
// A repeated key is refused, because a reader that keeps one of the two would list less than the file says.
func lockMembers(raw []byte, base int) ([]lockMember, string) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, LockBadEntry
	}
	var out []lockMember
	seen := map[string]bool{}
	for d.More() {
		t, err := d.Token()
		key, ok := t.(string)
		m := lockMember{key: key}
		if err != nil || !ok || d.Decode(&m.raw) != nil {
			return nil, LockSyntaxError
		}
		if seen[key] {
			return nil, LockDuplicateKey
		}
		seen[key] = true
		m.end = base + int(d.InputOffset())
		m.start = m.end - len(m.raw)
		out = append(out, m)
	}
	return out, ""
}

func lockEntry(m lockMember) (*lockFields, bool) {
	var fields map[string]any
	if strings.ContainsFunc(m.key, unicode.IsControl) || json.Unmarshal(m.raw, &fields) != nil || fields == nil {
		return nil, false
	}
	text := func(key string) string { s, _ := fields[key].(string); return s }
	mark := func(key string) bool { return fields[key] == true }
	licence, state := view.ReadNPMLicence(fields)
	return &lockFields{
		name: text("name"), version: text("version"), resolved: text("resolved"), integrity: text("integrity"),
		entry: LockEntry{
			Path: m.key, StartByte: m.start, EndByte: m.end,
			Dev: mark("dev"), Optional: mark("optional"), Peer: mark("peer"), DevOptional: mark("devOptional"),
			Link: mark("link"), Bundled: mark("inBundle"), Integrity: text("integrity") != "",
			Licence: licence, LicenceState: state,
		},
	}, true
}

// lockFolder is the package name the install path spells: what follows the last node_modules, or the last
// directory with its scope.
func lockFolder(key string) (name string, installed bool) {
	if i := strings.LastIndex("/"+key, "/node_modules/"); i >= 0 {
		return key[i+len("node_modules/"):], true
	}
	if key == "" {
		return "", false
	}
	name = path.Base(key)
	if scope := path.Base(path.Dir(key)); strings.HasPrefix(scope, "@") {
		name = scope + "/" + name
	}
	return name, false
}

func lockFinish(f *lockFields, read map[string]*lockFields) LockEntry {
	e := f.entry
	folder, installed := lockFolder(e.Path)
	name, version := f.name, f.version
	if e.Link {
		e.Source = LockSourceLocal
		target, ok := read[f.resolved]
		if !ok || target.entry.Link {
			e.NameUnknown, e.VersionUnknown = "link-target-not-listed", "link-target-not-listed"
			e.Licence, e.LicenceState, e.LicenceUnknown = "", view.LicenceUnknown, "link-target-not-listed"
			if installed && lockName.MatchString(folder) {
				e.InstallName = folder
			}
			return e
		}
		name, version = target.name, target.version
		if name == "" {
			name, _ = lockFolder(f.resolved)
		}
		t := target.entry
		e.Licence, e.LicenceState = t.Licence, t.LicenceState
		e.Dev, e.Optional, e.Peer, e.DevOptional = t.Dev, t.Optional, t.Peer, t.DevOptional
	} else {
		e.Source, e.SourceUnknown = lockSource(f.resolved, installed)
	}
	if name == "" {
		name = folder
	}
	switch {
	case name == "":
		e.NameUnknown = "not-written"
	case !lockName.MatchString(name):
		e.NameUnknown = "not-a-package-name"
	default:
		e.Name = name
	}
	if installed && folder != name && lockName.MatchString(folder) {
		e.InstallName = folder
	}
	switch {
	case version == "":
		e.VersionUnknown = "not-written"
	case !tsjsExactVersion.MatchString(version):
		e.VersionUnknown = "not-a-version"
	default:
		e.Version = version
	}
	return e
}

// lockSource classes a resolved value by its scheme and shape. A registry tarball has /-/ before its file name.
func lockSource(resolved string, installed bool) (class, unknown string) {
	scheme, rest, hasScheme := strings.Cut(resolved, ":")
	switch {
	case resolved == "" && !installed:
		// A directory outside node_modules is part of the project.
		return LockSourceLocal, ""
	case resolved == "":
		return "", "not-written"
	case !hasScheme || scheme == "file":
		return LockSourceLocal, ""
	case strings.HasPrefix(scheme, "git") || scheme == "ssh" || scheme == "bitbucket":
		return LockSourceGit, ""
	case (scheme == "https" || scheme == "http") && strings.HasPrefix(rest, "//"):
		if strings.Contains(rest, "/-/") && strings.HasSuffix(rest, ".tgz") {
			return LockSourceRegistry, ""
		}
		return LockSourceArchive, ""
	}
	return "", "unrecognized"
}
