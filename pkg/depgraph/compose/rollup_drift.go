package compose

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

// Reasons of an imported name the package does not declare and of an unused
// entry, and the causes that leave a package with no unused list.
const (
	rollupDeclaredAtRoot = "declared-at-root"
	rollupUnknownAlias   = "unknown-alias"
	rollupRootUnread     = "root-manifest-unread"

	rollupReasonScript = "script"
	rollupReasonTypes  = "types-package"
	rollupReasonPeer   = "peer"
	rollupReasonConfig = "config-file-unread"
	rollupReasonNone   = "none-found"
	rollupReasonUnread = "input-unread"
	rollupReasonPeerOf = "peer-of"
	rollupPeersUnread  = "peers-unread"

	rollupComputedImport  = "computed-import"
	rollupParseError      = "parse-error"
	rollupReadLimit       = "read-limit"
	rollupUnreadFile      = "unread-file"
	rollupUnreadLoader    = "unread-loader"
	rollupUnreadLanguage  = "unread-language"
	rollupFileLimit       = "file-limit"
	rollupSkippedSource   = "skipped-source"
	rollupUnreadManifest  = "unreadable-manifest"
	rollupDependencyTypes = "@types/"
)

// RollupImport is one name a package's files import and its manifest does not
// declare, at its first place in path and line order.
type RollupImport struct {
	Name   string `json:"name"`
	File   string `json:"file"`
	Line   int    `json:"line"`
	Reason string `json:"reason,omitempty"`
	// PeerOf lists the declared packages that ask for an undeclared name.
	PeerOf []string `json:"peer_of,omitempty"`
	// TypeOnly says every import of the name is one of types. It is left out
	// where that was not shown.
	TypeOnly bool `json:"type_only,omitempty"`
}

// RollupUnused is a declared dependency no file imports. It is a candidate:
// Reasons says what may still use it, or none-found. It says input-unread when
// nothing was found and Unread lists what could not be searched.
type RollupUnused struct {
	Name    string   `json:"name"`
	Reasons []string `json:"reasons"`
	Unread  []string `json:"unread,omitempty"`
	// PeerOf lists the declared packages that ask for the name, for peer-of.
	PeerOf []string `json:"peer_of,omitempty"`
}

// RollupDrift compares the names a package's files import with its manifest.
// Unplaced holds names that are not declared here and cannot be called
// undeclared. Unread says which files were not read: then Undeclared may be
// short and Unused is null, not empty.
type RollupDrift struct {
	Undeclared []RollupImport `json:"undeclared"`
	Unplaced   []RollupImport `json:"unplaced"`
	Unused     []RollupUnused `json:"unused"`
	Unread     []RollupCause  `json:"unread"`
}

// rollupNodeBuiltins are the Node built-in names that need no prefix, sorted.
var rollupNodeBuiltins = strings.Fields(`
assert async_hooks buffer child_process cluster console constants crypto dgram
diagnostics_channel dns domain events fs http http2 https inspector module net
os path perf_hooks process punycode querystring readline repl stream
string_decoder sys timers tls trace_events tty url util v8 vm wasi
worker_threads zlib
`)

var (
	rollupSourceExts = []string{".cjs", ".cts", ".js", ".jsx", ".mjs", ".mts", ".ts", ".tsx"}
	// Languages that import packages and have no dependency reader.
	rollupOtherExts = []string{".astro", ".mdx", ".svelte", ".vue"}
	// A literal operand on a line the reader reports without its spelling.
	rollupOperand = regexp.MustCompile("(?:\\b(?:from|import)|\\b(?:require|import|resolve)\\s*\\()\\s*[\"'`]([^\"'`$\n]*)[\"'`]")
	rollupNPMName = regexp.MustCompile(`^(?:@[A-Za-z0-9~-][A-Za-z0-9._~-]*/)?[A-Za-z0-9_~-][A-Za-z0-9._~-]*$`)
)

// rollupSpecName is the package a specifier names, or "" for a relative, "#",
// protocol or Node built-in specifier. An invalid package name is an alias.
func rollupSpecName(spec string) string {
	spec, _, _ = strings.Cut(spec, "?")
	if spec == "" || spec == "." || spec == ".." || strings.Contains(spec, ":") ||
		strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") || strings.HasPrefix(spec, "/") || strings.HasPrefix(spec, "#") {
		return ""
	}
	parts := strings.Split(spec, "/")
	if strings.HasPrefix(spec, "@") && len(parts) > 1 {
		return parts[0] + "/" + parts[1]
	}
	if _, ok := slices.BinarySearch(rollupNodeBuiltins, parts[0]); ok {
		return ""
	}
	return parts[0]
}

func rollupTypesName(name string) string {
	return rollupDependencyTypes + strings.Replace(strings.TrimPrefix(name, "@"), "/", "__", 1)
}

func rollupDeclares(p rollupPackageJSON) map[string]bool {
	out := map[string]bool{}
	for _, set := range []map[string]json.RawMessage{p.Dependencies, p.DevDependencies, p.PeerDependencies, p.OptionalDependencies} {
		for name := range set {
			out[name] = true
		}
	}
	return out
}

// asked maps each name to the declared packages of p and root that ask for it
// as a peer. A member answers with its manifest, any other package with the
// lockfile. held is false when one of them could not be answered.
func (t rollupDriftTree) asked(p, root rollupPackageJSON) (out map[string][]string, held bool) {
	declared := rollupDeclares(p)
	maps.Copy(declared, rollupDeclares(root))
	out, held = map[string][]string{}, t.peers != nil
	for _, name := range slices.Sorted(maps.Keys(declared)) {
		peers, ok := t.peers[name]
		if real := rollupAliasOf(name, p, root); !ok && real != "" {
			peers, ok = t.peers[real]
		}
		if dir, member := t.names[name]; member {
			var q rollupPackageJSON
			q, ok = t.manifest(dir)
			peers = slices.Collect(maps.Keys(q.PeerDependencies))
		}
		if t.peers == nil {
			continue
		}
		held = held && ok
		for _, peer := range peers {
			if peer != name {
				out[peer] = append(out[peer], name)
			}
		}
	}
	return out, held
}

// locked says the lockfile holds a package of this name.
func (t rollupDriftTree) locked(name string) bool {
	_, ok := t.peers[name]
	return ok
}

// rollupAliasOf is the package an "npm:" version of name installs, or "".
func rollupAliasOf(name string, manifests ...rollupPackageJSON) string {
	for _, p := range manifests {
		for _, set := range []map[string]json.RawMessage{p.Dependencies, p.DevDependencies, p.PeerDependencies, p.OptionalDependencies} {
			var version string
			if json.Unmarshal(set[name], &version) != nil {
				continue
			}
			if spec, ok := strings.CutPrefix(version, "npm:"); ok {
				at := strings.LastIndex(spec, "@")
				if at <= 0 {
					return spec
				}
				return spec[:at]
			}
		}
	}
	return ""
}

// rollupTypeUse says one use is shown to import types only: in a declaration
// file, a comment, a type statement or after typeof.
func rollupTypeUse(use rollupUse, src string) bool {
	if rollupDeclarationFile(use.file) {
		return true
	}
	lines := strings.Split(src, "\n")
	if use.line < 1 || use.line > len(lines) {
		return false
	}
	line, start := lines[use.line-1], 0
	for _, before := range lines[:use.line-1] {
		start += len(before) + 1
	}
	quoted := "[\"']" + regexp.QuoteMeta(use.spec) + "[\"']"
	mask := rollupMask(src)
	typeofs := regexp.MustCompile(`\btypeof\s+import\s*\(\s*`+quoted).FindAllStringIndex(line, -1)
	// Every place the line writes the specifier must be one of types.
	found := regexp.MustCompile(quoted).FindAllStringIndex(line, -1)
	if len(found) != 0 && !slices.ContainsFunc(found, func(at []int) bool {
		return mask[start+at[0]] != rollupInComment && !slices.ContainsFunc(typeofs, func(t []int) bool { return t[1] == at[1] })
	}) {
		return true
	}
	statement := regexp.MustCompile(`(?m)^[ \t]*(?:import|export)\s+type\b\s*(?:\{[^{}'"` + "`" + `;]*\}|\*(?:\s*as\s+[\w$]+)?|[\w$]+)\s*(?:from\s*|=\s*require\s*\(\s*)` + quoted)
	for _, at := range statement.FindAllStringIndex(src, -1) {
		first := 1 + strings.Count(src[:at[0]], "\n")
		if use.line >= first && use.line <= first+strings.Count(src[at[0]:at[1]], "\n") {
			return true
		}
	}
	return false
}

// Bytes rollupMask marks: the inside of a comment or of a string.
const (
	rollupInComment = 'c'
	rollupInString  = 's'
)

// rollupMask marks each byte of a script that lies in a comment or a string.
// Code, an opening quote and a template's ${} stay zero. A regular expression
// is skipped where the byte before it cannot end a value.
func rollupMask(src string) []byte {
	mask := make([]byte, len(src))
	var open []int // brace depth outside each template that is inside ${}
	depth, quote, last := 0, byte(0), byte(0)
	for i := 0; i < len(src); i++ {
		c := src[i]
		if quote != 0 {
			mask[i] = rollupInString
			switch {
			case c == '\\' && i+1 < len(src):
				i++
				mask[i] = rollupInString
			case c == quote || c == '\n' && quote != '`':
				quote, last = 0, c
			case quote == '`' && strings.HasPrefix(src[i:], "${"):
				open, depth, quote, last = append(open, depth), 0, 0, '{'
				i++
			}
			continue
		}
		end := 0
		if strings.HasPrefix(src[i:], "//") {
			if end = strings.IndexByte(src[i:], '\n'); end < 0 {
				end = len(src) - i
			}
		} else if strings.HasPrefix(src[i:], "/*") {
			if end = strings.Index(src[i+2:], "*/") + 4; end < 4 {
				end = len(src) - i
			}
		}
		if end != 0 {
			for ; end > 0; end, i = end-1, i+1 {
				mask[i] = rollupInComment
			}
			i--
			continue
		}
		switch {
		case c == '/' && (last == 0 || strings.IndexByte("(,=:[!&|?{};", last) >= 0):
			class := false
			for i++; i < len(src) && src[i] != '\n' && (class || src[i] != '/'); i++ {
				switch src[i] {
				case '\\':
					i++
				case '[':
					class = true
				case ']':
					class = false
				}
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case c == '{':
			depth++
		case c == '}' && depth == 0 && len(open) != 0:
			depth, open, quote = open[len(open)-1], open[:len(open)-1], '`'
		case c == '}':
			depth--
		}
		if c != ' ' && c != '\t' && c != '\r' && c != '\n' {
			last = c
		}
	}
	return mask
}

func rollupDeclarationFile(name string) bool {
	return strings.HasSuffix(name, ".d.ts") || strings.HasSuffix(name, ".d.mts") || strings.HasSuffix(name, ".d.cts")
}

// rollupUse is one written specifier. Local means the reader resolved it to a
// path in the tree. UseOnly marks a loader call the reader does not follow,
// such as import.meta.resolve: it uses a name and claims nothing else.
type rollupUse struct {
	file, spec string
	line       int
	local      bool
	useOnly    bool
}

type rollupDriftTree struct {
	inv     rollupInventory
	read    func(string) ([]byte, error)
	isDir   func(string) bool
	members map[string]string // member name by directory
	names   map[string]string // member directory by name
	// peers are the peer names each locked package asks for, nil when no
	// lockfile was read.
	peers map[string][]string
}

// owner is the nearest member directory at or above name, or "".
func (t rollupDriftTree) owner(name string) string {
	if slices.Contains(strings.Split(name, "/"), "node_modules") {
		return ""
	}
	for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
		if _, ok := t.members[dir]; ok {
			return dir
		}
	}
	return ""
}

// rollupDependencyDrift reads the script files of every member, at most
// maxFiles, and sets the Drift of each npm-package unit.
func rollupDependencyDrift(ctx context.Context, t rollupDriftTree, fsys fs.FS, reader *deps.Reader, maxFiles int, report *RollupReport) ([]deps.FileDeps, error) {
	for _, u := range report.Units {
		if u.Kind == rollupNPMPackage {
			t.members[u.Dir], t.names[u.Key] = u.Key, u.Dir
		}
	}
	if len(t.members) == 0 && !report.ScriptEdges {
		return nil, nil
	}
	uses, unread := map[string][]rollupUse{}, map[string][]RollupCause{}
	mark := func(dir, code, file string) {
		if c := (RollupCause{Code: code, Path: file}); !slices.Contains(unread[dir], c) {
			unread[dir] = append(unread[dir], c)
		}
	}
	var inputs, other []deps.Input
	for _, name := range t.inv.Files {
		dir := t.owner(name)
		switch ext := path.Ext(name); {
		case dir == "":
			if report.ScriptEdges && rollupScriptSource(name) {
				other = append(other, deps.Input{Path: name})
			}
		case slices.Contains(rollupOtherExts, ext):
			mark(dir, rollupUnreadLanguage, name)
		case !slices.Contains(rollupSourceExts, ext):
		case len(inputs) >= maxFiles:
			mark(dir, rollupFileLimit, name)
			report.Skipped = append(report.Skipped, RollupSkip{Path: name, Reason: rollupFileLimit})
		default:
			inputs = append(inputs, deps.Input{Path: name})
		}
	}
	// Preserve the drift budget. Unassigned scripts outside workspace
	// members come last, even if they sort before a member.
	for _, in := range other {
		if len(inputs) >= maxFiles {
			report.Skipped = append(report.Skipped, RollupSkip{Path: in.Path, Reason: rollupFileLimit})
		} else {
			inputs = append(inputs, in)
		}
	}
	for dir := range t.members {
		for _, s := range t.inv.Skipped {
			if slices.Contains(strings.Split(s.Path, "/"), "node_modules") {
				continue
			}
			within := s.Path == "." || s.Path == dir || rollupUnder(s.Path, dir) || s.Subtree && rollupUnder(dir, s.Path)
			source := slices.Contains(rollupSourceExts, path.Ext(s.Path)) || slices.Contains(rollupOtherExts, path.Ext(s.Path))
			if within && (s.Subtree || source || s.Reason == "symlink" && t.isDir(s.Path)) {
				mark(dir, rollupSkippedSource, s.Path)
			}
		}
	}
	var files []deps.FileDeps
	if len(inputs) != 0 {
		var err error
		files, err = reader.ReadFiles(ctx, fsys, inputs)
		if errors.Is(err, deps.ErrInput) || ctx.Err() != nil {
			return nil, errors.Join(errors.New("cannot read rollup imports"), err)
		}
		for _, f := range files {
			dir := t.owner(f.Path)
			if dir == "" {
				continue
			}
			var lines []string
			var starts []int
			var mask []byte
			operands := func(line int) [][]string {
				if lines == nil {
					src, _ := t.read(f.Path)
					lines = strings.Split(string(src), "\n")
					mask, starts = rollupMask(string(src)), make([]int, len(lines))
					for i := 1; i < len(lines); i++ {
						starts[i] = starts[i-1] + len(lines[i-1]) + 1
					}
				}
				if line < 1 || line > len(lines) {
					return nil
				}
				var out [][]string
				for _, m := range rollupOperand.FindAllStringSubmatchIndex(lines[line-1], -1) {
					if mask[starts[line-1]+m[0]] != rollupInString {
						out = append(out, []string{lines[line-1][m[0]:m[1]], lines[line-1][m[2]:m[3]]})
					}
				}
				return out
			}
			// add records a use. The reader writes "***" for a specifier with
			// a protocol or a query, so its spelling is read from the line.
			add := func(spec string, line int, local bool) {
				if spec != "***" {
					uses[dir] = append(uses[dir], rollupUse{file: f.Path, spec: spec, line: line, local: local})
					return
				}
				found := operands(line)
				if found == nil {
					mark(dir, rollupComputedImport, f.Path)
				}
				for _, m := range found {
					uses[dir] = append(uses[dir], rollupUse{file: f.Path, spec: m[1], line: line, local: local})
				}
			}
			for _, e := range f.Edges {
				if e.Kind == deps.KindImport && e.Resolution != deps.ResolvedRuntime {
					add(e.Raw, e.Line, e.Resolution == deps.ResolvedFile || e.Resolution == deps.ResolvedDirectory)
				}
			}
			for _, u := range f.Unknowns {
				switch {
				case u.Code == deps.UnknownParseError && u.From == f.Path && u.Raw == "":
					mark(dir, rollupParseError, f.Path)
				case u.Code == deps.UnknownReadLimit:
					mark(dir, rollupReadLimit, f.Path)
				case u.Code == deps.UnknownDynamicImport || u.Code == deps.UnknownComputedPath || u.Code == deps.UnknownUnboundedGlob:
					mark(dir, rollupComputedImport, f.Path)
				case u.Raw == "" && u.Line > 0 && slices.Contains(u.DecidableBy, deps.DecideObservation):
					// A shadowed, renamed or escaped loader.
					mark(dir, rollupUnreadLoader, f.Path)
				case u.Raw == "" && u.Line == 0 && len(f.Edges) == 0 && slices.Equal(u.DecidableBy, []deps.DecidableBy{deps.DecideObservation}):
					mark(dir, rollupUnreadFile, f.Path)
				case u.Raw == "" && u.Line > 0:
					for _, m := range operands(u.Line) {
						uses[dir] = append(uses[dir], rollupUse{file: f.Path, spec: m[1], line: u.Line, useOnly: true})
					}
				case u.Raw != "" && u.Line > 0:
					add(u.Raw, u.Line, false)
				}
			}
		}
	}
	for i, u := range report.Units {
		if u.Kind == rollupNPMPackage {
			report.Units[i].Drift = t.npmDependencyDrift(u.Dir, uses[u.Dir], unread[u.Dir])
		}
	}
	return files, nil
}

// manifest parses the package.json of dir. ok is false when it exists and
// could not be read.
func (t rollupDriftTree) manifest(dir string) (rollupPackageJSON, bool) {
	var p rollupPackageJSON
	m, listed := t.inv.Manifests[path.Join(dir, rollupNPMManifest)]
	if !listed {
		return p, !slices.ContainsFunc(t.inv.Skipped, func(s RollupSkip) bool { return s.Path == path.Join(dir, rollupNPMManifest) })
	}
	return p, !m.Unread && json.Unmarshal(m.Src, &p) == nil
}

func (t rollupDriftTree) npmDependencyDrift(dir string, uses []rollupUse, unread []RollupCause) *RollupDrift {
	p, _ := t.manifest(dir)
	root, rootRead := t.manifest(".")
	own, atRoot := rollupDeclares(p), rollupDeclares(root)
	aliases := t.aliases(dir)
	slices.SortFunc(uses, func(a, b rollupUse) int {
		if n := strings.Compare(a.file, b.file); n != 0 {
			return n
		}
		return a.line - b.line
	})
	asked, peersHeld := t.asked(p, root)
	used, valueUse := map[string]bool{}, map[string]bool{}
	sources := map[string]string{}
	found := map[string]RollupImport{}
	nested := map[string]map[string]bool{}
	for _, use := range uses {
		name := rollupSpecName(use.spec)
		if name == "" {
			continue
		}
		types := rollupTypesName(name)
		used[name], used[types] = true, true
		// A package.json below the member also declares for its files.
		below := false
		for at := path.Dir(use.file); at != dir && at != "."; at = path.Dir(at) {
			if nested[at] == nil {
				q, ok := t.manifest(at)
				nested[at] = rollupDeclares(q)
				if !ok {
					unread = append(unread, RollupCause{Code: rollupUnreadManifest, Path: path.Join(at, rollupNPMManifest)})
				}
			}
			below = below || nested[at][name] || nested[at][types]
		}
		if below || own[name] || own[types] || name == p.Name {
			continue
		}
		if _, ok := sources[use.file]; !ok {
			src, _ := t.read(use.file)
			sources[use.file] = string(src)
		}
		valueUse[name] = valueUse[name] || use.useOnly || !rollupTypeUse(use, sources[use.file])
		if use.useOnly {
			continue
		}
		_, member := t.names[name]
		reason := ""
		switch {
		case !rollupNPMName.MatchString(name):
			reason = rollupUnknownAlias
		case atRoot[name] || atRoot[types]:
			reason = rollupDeclaredAtRoot
		case use.local && !member || aliases.match(t.inv.Files, use.spec, name) ||
			aliases.foreign && !member && !t.locked(name):
			reason = rollupUnknownAlias
		case !rootRead:
			reason = rollupRootUnread
		}
		if first, ok := found[name]; !ok {
			found[name] = RollupImport{Name: name, File: use.file, Line: use.line, Reason: reason}
		} else if reason == rollupUnknownAlias {
			first.Reason = reason
			found[name] = first
		}
	}
	d := &RollupDrift{Undeclared: []RollupImport{}, Unplaced: []RollupImport{}, Unread: []RollupCause{}}
	for name, imp := range found {
		imp.TypeOnly = !valueUse[name]
		undeclared := imp.Reason == ""
		if undeclared && asked[name] != nil {
			imp.Reason, imp.PeerOf = rollupReasonPeerOf, asked[name]
		}
		if !undeclared {
			imp.TypeOnly = false
		}
		if undeclared {
			d.Undeclared = append(d.Undeclared, imp)
		} else {
			d.Unplaced = append(d.Unplaced, imp)
		}
	}
	byName := func(a, b RollupImport) int { return strings.Compare(a.Name, b.Name) }
	slices.SortFunc(d.Undeclared, byName)
	slices.SortFunc(d.Unplaced, byName)
	if len(unread) != 0 {
		slices.SortFunc(unread, func(a, b RollupCause) int { return cmpJoin(a.Code, a.Path, b.Code, b.Path) })
		d.Unread = slices.Compact(unread)
		return d
	}
	d.Unused = t.unused(dir, p, root, used)
	for i, entry := range d.Unused {
		reasons := entry.Reasons
		peerOf := asked[entry.Name]
		if (peerOf != nil || !peersHeld) && slices.Equal(reasons, []string{rollupReasonNone}) {
			reasons = nil
		}
		if peerOf != nil {
			reasons = append(reasons, rollupReasonPeerOf)
		}
		if !peersHeld {
			reasons = append(reasons, rollupPeersUnread)
		}
		slices.Sort(reasons)
		d.Unused[i].Reasons, d.Unused[i].PeerOf = reasons, peerOf
	}
	return d
}

func (t rollupDriftTree) unused(dir string, p, root rollupPackageJSON, used map[string]bool) []RollupUnused {
	scripts := map[string]bool{}
	var texts []string
	configs := map[string]bool{} // words of unread configuration file names
	var unsearched []string      // inputs that could write a name and were not searched
	for _, at := range []string{dir, "."} {
		file := path.Join(at, rollupNPMManifest)
		var fields map[string]json.RawMessage
		var lines map[string]any
		if _, ok := t.manifest(at); !ok {
			unsearched = append(unsearched, file)
			continue
		}
		if json.Unmarshal(t.inv.Manifests[file].Src, &fields) != nil {
			continue // no manifest here
		}
		if fields["scripts"] != nil && json.Unmarshal(fields["scripts"], &lines) != nil {
			unsearched = append(unsearched, file)
		}
		for _, line := range lines {
			s, _ := line.(string)
			for _, word := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" \t\n;&|()<>\"'=,", r) }) {
				scripts[word] = true
			}
		}
		for key, value := range fields {
			switch key {
			case "name", "scripts", "workspaces", "dependencies", "devDependencies", "peerDependencies", "optionalDependencies":
			default:
				texts = append(texts, string(value))
			}
		}
	}
	searched := func(name string) bool {
		return (path.Dir(name) == "." || t.owner(name) == dir) && rollupConfigName(path.Base(name))
	}
	for _, s := range t.inv.Skipped {
		if searched(s.Path) {
			unsearched = append(unsearched, s.Path)
		}
	}
	for _, name := range t.inv.Files {
		base := path.Base(name)
		if !searched(name) {
			continue
		}
		stem, _, _ := strings.Cut(strings.TrimLeft(base, "."), ".")
		stem = strings.TrimSuffix(stem, "rc")
		if strings.HasPrefix(stem, "tsconfig") {
			stem = "typescript"
		}
		configs[stem] = true
		if src, err := t.read(name); err == nil {
			texts = append(texts, string(src))
		} else {
			unsearched = append(unsearched, name)
		}
	}
	names := map[string]bool{}
	for _, set := range []map[string]json.RawMessage{p.Dependencies, p.DevDependencies} {
		for name := range set {
			if !used[name] && name != p.Name {
				names[name] = true
			}
		}
	}
	slices.Sort(unsearched)
	unsearched = slices.Compact(unsearched)
	out := []RollupUnused{}
	for name := range names {
		var reasons []string
		word := regexp.MustCompile(`(?:^|[^A-Za-z0-9_~.@/-])` + regexp.QuoteMeta(name) + `(?:$|[^A-Za-z0-9_~.@-])`)
		if slices.ContainsFunc(texts, word.MatchString) ||
			slices.ContainsFunc(strings.FieldsFunc(name, func(r rune) bool { return strings.ContainsRune("@/-", r) }), func(w string) bool { return configs[w] }) {
			reasons = append(reasons, rollupReasonConfig)
		}
		if _, ok := p.PeerDependencies[name]; ok {
			reasons = append(reasons, rollupReasonPeer)
		}
		if scripts[name] {
			reasons = append(reasons, rollupReasonScript)
		}
		if strings.HasPrefix(name, rollupDependencyTypes) {
			reasons = append(reasons, rollupReasonTypes)
		}
		entry := RollupUnused{Name: name, Reasons: reasons}
		switch {
		case reasons != nil:
		case len(unsearched) != 0:
			entry.Reasons, entry.Unread = []string{rollupReasonUnread}, unsearched
		default:
			entry.Reasons = []string{rollupReasonNone}
		}
		out = append(out, entry)
	}
	slices.SortFunc(out, func(a, b RollupUnused) int { return strings.Compare(a.Name, b.Name) })
	return out
}

func rollupConfigName(base string) bool {
	if strings.HasPrefix(base, ".") {
		stem, _, _ := strings.Cut(base[1:], ".")
		return strings.HasSuffix(stem, "rc")
	}
	return strings.Contains(base, ".config.") || rollupTSConfig(base)
}

func rollupTSConfig(base string) bool {
	return (strings.HasPrefix(base, "tsconfig") || strings.HasPrefix(base, "jsconfig")) && strings.HasSuffix(base, ".json")
}

// rollupAliases are the paths keys and baseUrl directories that may apply to a
// member. unknown means a config could not be read, so any name may be one.
// foreign means a config extends another package's, so a name that no
// installed or member package has may be one.
type rollupAliases struct {
	keys, bases []string
	unknown     bool
	foreign     bool
}

func (a rollupAliases) match(files []string, spec, name string) bool {
	if a.unknown {
		return true
	}
	for _, key := range a.keys {
		prefix, suffix, wild := strings.Cut(key, "*")
		if wild && len(spec) >= len(prefix)+len(suffix) && strings.HasPrefix(spec, prefix) && strings.HasSuffix(spec, suffix) || !wild && spec == key {
			return true
		}
	}
	for _, base := range a.bases {
		for _, sep := range []string{".", "/"} {
			want := path.Join(base, name) + sep
			if i, _ := slices.BinarySearch(files, want); i < len(files) && strings.HasPrefix(files[i], want) {
				return true
			}
		}
	}
	return false
}

var (
	rollupJSONComment = regexp.MustCompile(`("(?:\\.|[^"\\])*")|//[^\n]*|/\*[\s\S]*?\*/`)
	rollupJSONComma   = regexp.MustCompile(`("(?:\\.|[^"\\])*")|,(\s*[}\]])`)
)

// aliases reads every tsconfig and jsconfig under dir or above it, and what
// they extend by a relative path or a member name. A config of another
// package is not read, and marks the aliases foreign.
func (t rollupDriftTree) aliases(dir string) rollupAliases {
	var out rollupAliases
	var queue []string
	for _, name := range t.inv.Files {
		at := path.Dir(name)
		if rollupTSConfig(path.Base(name)) && (t.owner(name) == dir || at == "." || at == dir || rollupUnder(dir, at)) {
			queue = append(queue, name)
		}
	}
	seen := map[string]bool{}
	for len(queue) != 0 {
		file := queue[0]
		queue = queue[1:]
		if seen[file] {
			continue
		}
		seen[file] = true
		src, err := t.read(file)
		var config struct {
			Extends         any `json:"extends"`
			CompilerOptions struct {
				BaseURL string                     `json:"baseUrl"`
				Paths   map[string]json.RawMessage `json:"paths"`
			} `json:"compilerOptions"`
		}
		src = rollupJSONComma.ReplaceAll(rollupJSONComment.ReplaceAll(src, []byte("$1")), []byte("$1$2"))
		if err != nil || json.Unmarshal(src, &config) != nil {
			out.unknown = true
			continue
		}
		for key := range config.CompilerOptions.Paths {
			out.keys = append(out.keys, key)
		}
		if base := config.CompilerOptions.BaseURL; base != "" {
			out.bases = append(out.bases, path.Join(path.Dir(file), base))
		}
		parents, _ := config.Extends.([]any)
		if one, ok := config.Extends.(string); ok {
			parents = []any{one}
		}
		for _, parent := range parents {
			spec, _ := parent.(string)
			target := ""
			if strings.HasPrefix(spec, ".") {
				target = path.Join(path.Dir(file), spec)
			} else if name := rollupSpecName(spec); t.names[name] != "" {
				target = path.Join(t.names[name], strings.TrimPrefix(spec, name))
				if target == t.names[name] {
					target = path.Join(target, "tsconfig.json")
				}
			} else {
				out.foreign = true
				continue
			}
			if _, ok := slices.BinarySearch(t.inv.Files, target); !ok {
				target += ".json"
			}
			if _, ok := slices.BinarySearch(t.inv.Files, target); !ok {
				out.unknown = true
				continue
			}
			queue = append(queue, target)
		}
	}
	return out
}
