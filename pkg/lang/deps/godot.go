package deps

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

const (
	maxGodotEntries = 200_000
	maxGodotImport  = 64 << 10
	godotProject    = "project.godot"
)

// godotTree caches, for one read, the directory listings and the uid claims of
// each project.
type godotTree struct {
	dirs     map[string]map[string]fs.FileMode
	projects map[string]godotUIDs
}

// godotUIDs maps a uid to the one tree file that claims it, or to "" when
// several do. A non-empty gap says why the claims are not all known.
type godotUIDs struct {
	paths map[string]string
	gap   UnknownCode
}

func init() { admissions["godot"] = measured } // lp2-60c-godot-scenes.md

func readGodotScene(ctx context.Context, repo repositoryFS, src []byte, resolver Resolver, out *result) {
	if ext := path.Ext(out.Path); ext == ".scn" || ext == ".res" {
		out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, DecidableBy: []DecidableBy{DecideToolchain}})
		return
	}
	entries, failed := parseGodotText(src)
	if failed >= 0 {
		out.addUnknown(Unknown{Code: UnknownParseError, Line: failed, DecidableBy: []DecidableBy{DecideToolchain}})
	}
	project, found := "", false
	for dir := path.Dir(out.Path); ; dir = path.Dir(dir) {
		if repo.godot.file(repo, path.Join(dir, godotProject)) {
			project, found = dir, true
		}
		if found || dir == "." {
			break
		}
	}
	for _, e := range entries {
		if ctx.Err() != nil {
			return
		}
		if e.computed {
			out.addUnknown(Unknown{Code: UnknownDynamicImport, Line: e.line, DecidableBy: []DecidableBy{DecideObservation, DecideDeclaration}})
			continue
		}
		written, _, _ := strings.Cut(e.path, "::")
		rel, isRes := strings.CutPrefix(written, "res://")
		if resolver != nil {
			out.resolveExtension(ctx, resolver, ResolveRequest{Repo: repo, From: out.Path, Raw: rel, Kind: KindImport, Line: e.line})
			continue
		}
		unknown := func(code UnknownCode, by DecidableBy) {
			out.addUnknown(Unknown{Code: code, Raw: rel, Line: e.line, DecidableBy: []DecidableBy{by}})
		}
		switch {
		case written == "":
			unknown(UnknownUnresolvedAlias, DecideToolchain)
			continue
		case !found:
			unknown(UnknownMissingConfig, DecideConfigFile)
			continue
		}
		var inside string
		switch {
		case isRes:
			inside = path.Clean(rel)
		case !strings.Contains(written, "://") && !path.IsAbs(written):
			// Godot reads a bare path from the folder of the file.
			dir := strings.TrimPrefix(strings.TrimPrefix(path.Dir(out.Path), project), "/")
			if project == "." {
				dir = path.Dir(out.Path)
			}
			inside = path.Join(dir, written)
		}
		if !fs.ValidPath(inside) || inside == "." {
			unknown(UnknownUnsupportedConstruct, DecideToolchain)
			continue
		}
		target := path.Join(project, inside)
		if e.uid != "" {
			uids := repo.godot.uids(ctx, repo, project)
			if uids.gap != "" {
				unknown(uids.gap, DecideObservation)
				continue
			}
			// Godot loads the path its uid cache holds, not the written one.
			if claimed, ok := uids.paths[e.uid]; ok && claimed != target {
				unknown(UnknownUnresolvedAlias, DecideToolchain)
				continue
			}
		}
		if !repo.godot.file(repo, target) {
			unknown(UnknownMissingConfig, DecideToolchain)
			continue
		}
		out.addEdge(Edge{Kind: KindImport, Raw: rel, To: target, Resolution: ResolvedFile, Line: e.line, Provenance: ProvenanceBuiltin})
	}
}

// file reports whether name is a regular file spelled exactly so. A stat alone
// would accept another case on a case-insensitive disk.
func (t *godotTree) file(repo repositoryFS, name string) bool {
	if !validTreePath(name) {
		return false
	}
	parts := strings.Split(name, "/")
	dir := "."
	for i, part := range parts {
		mode, ok := t.list(repo, dir)[part]
		if !ok || (i < len(parts)-1) != mode.IsDir() || !mode.IsDir() && !mode.IsRegular() {
			return false
		}
		dir = path.Join(dir, part)
	}
	return true
}

func (t *godotTree) list(repo repositoryFS, dir string) map[string]fs.FileMode {
	if names, ok := t.dirs[dir]; ok {
		return names
	}
	names := map[string]fs.FileMode{}
	entries, err := fs.ReadDir(repo.view, dir)
	if err == nil {
		for _, e := range entries {
			names[e.Name()] = e.Type()
		}
	}
	if t.dirs == nil {
		t.dirs = map[string]map[string]fs.FileMode{}
	}
	t.dirs[dir] = names
	return names
}

// uids reads every uid claim of a project: uid files, scene and resource
// headers, and import files. Nested projects and dot folders are not part of it.
func (t *godotTree) uids(ctx context.Context, repo repositoryFS, project string) godotUIDs {
	if u, ok := t.projects[project]; ok {
		return u
	}
	u := godotUIDs{paths: map[string]string{}}
	seen := 0
	err := fs.WalkDir(repo.view, project, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if seen++; seen > maxGodotEntries {
			u.gap = UnknownReadLimit
			return fs.SkipAll
		}
		if d.IsDir() {
			if name != project && (strings.HasPrefix(d.Name(), ".") || t.file(repo, path.Join(name, godotProject))) {
				return fs.SkipDir
			}
			return nil
		}
		ext := path.Ext(name)
		if !d.Type().IsRegular() || ext != ".uid" && ext != ".import" && ext != ".tscn" && ext != ".tres" {
			return nil
		}
		f, err := repo.view.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		head, err := io.ReadAll(io.LimitReader(f, maxGodotImport))
		if err != nil {
			return err
		}
		uid, owner := "", name
		switch ext {
		case ".uid":
			uid, owner = strings.TrimSpace(string(head)), strings.TrimSuffix(name, ext)
		case ".import":
			owner = strings.TrimSuffix(name, ext)
			for line := range bytes.Lines(head) {
				if v, ok := bytes.CutPrefix(line, []byte("uid=")); ok {
					uid = strings.Trim(string(bytes.TrimSpace(v)), `"`)
					break
				}
			}
		default:
			line, _, _ := bytes.Cut(head, []byte("\n"))
			if attrs, ok := godotHeader(string(line), "gd_scene"); ok {
				uid = attrs["uid"]
			} else if attrs, ok := godotHeader(string(line), "gd_resource"); ok {
				uid = attrs["uid"]
			}
		}
		if strings.HasPrefix(uid, "uid://") {
			if old, ok := u.paths[uid]; ok && old != owner {
				owner = ""
			}
			u.paths[uid] = owner
		}
		return nil
	})
	if err != nil {
		u.gap = UnknownMissingConfig
	}
	if ctx.Err() == nil {
		if t.projects == nil {
			t.projects = map[string]godotUIDs{}
		}
		t.projects[project] = u
	}
	return u
}

type godotEntry struct {
	line      int
	path, uid string
	// computed is a load call of an embedded script whose path is not written.
	computed bool
}

// parseGodotText returns the ext_resource lines of a text scene or resource. A
// line inside a string value is not one. The second result is -1, or the line
// where parsing failed (0 when no line is to blame).
func parseGodotText(src []byte) ([]godotEntry, int) {
	var entries []godotEntry
	failed, inString, started := -1, false, false
	text := strings.TrimPrefix(string(src), "\ufeff")
	number := 0
	// script holds the source of an embedded GDScript while its string is open.
	var script strings.Builder
	embedded, scripted, first := false, false, 0
	for line := range strings.Lines(text) {
		number++
		line = strings.TrimRight(line, "\r\n")
		if !inString {
			trimmed := strings.TrimSpace(line)
			if !started && trimmed != "" && trimmed[0] != ';' {
				started = true
				if !strings.HasPrefix(trimmed, "[gd_scene") && !strings.HasPrefix(trimmed, "[gd_resource") {
					return nil, 0
				}
			}
			if rest, ok := strings.CutPrefix(trimmed, "[ext_resource"); ok && (rest == "" || rest[0] == ' ') {
				if attrs, ok := godotHeader(trimmed, "ext_resource"); ok {
					entries = append(entries, godotEntry{line: number, path: attrs["path"], uid: attrs["uid"]})
				} else if failed < 0 {
					failed = number
				}
				continue
			}
		}
		if !inString {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "[") {
				attrs, ok := godotHeader(trimmed, "sub_resource")
				embedded = ok && attrs["type"] == "GDScript"
			} else if embedded && strings.HasPrefix(trimmed, "script/source") {
				scripted, first = true, number
				script.Reset()
			}
		} else if scripted {
			script.WriteByte('\n')
		}
	scan:
		for i := 0; i < len(line); i++ {
			switch c := line[i]; {
			case inString && c == '\\':
				i++
				if scripted && i < len(line) {
					script.WriteByte(godotUnescape(line[i]))
				}
			case c == '"':
				inString = !inString
				if scripted && !inString {
					entries = append(entries, godotScriptLoads(script.String(), first)...)
					scripted = false
				}
			case !inString && c == ';':
				break scan
			case inString && scripted:
				script.WriteByte(c)
			}
		}
	}
	if failed < 0 && (inString || !started) {
		failed = 0
	}
	return entries, failed
}

func godotUnescape(c byte) byte {
	switch c {
	case 'n':
		return '\n'
	case 't':
		return '\t'
	}
	return c
}

// godotScriptLoads lists what an embedded script names in preload, load, ResourceLoader.load and extends. first is
// the file line of the script's first line. Comments and other strings name nothing.
func godotScriptLoads(src string, first int) []godotEntry {
	var out []godotEntry
	line := first
	// quoted returns the string literal at i and the position after it.
	quoted := func(i int) (string, int, bool) {
		if i >= len(src) || src[i] != '"' && src[i] != '\'' {
			return "", i, false
		}
		quote := src[i : i+1]
		if strings.HasPrefix(src[i:], strings.Repeat(quote, 3)) {
			quote = strings.Repeat(quote, 3)
		}
		for j := i + len(quote); j < len(src); j++ {
			if src[j] == '\\' {
				j++
			} else if strings.HasPrefix(src[j:], quote) {
				return src[i+len(quote) : j], j + len(quote), true
			}
		}
		return "", len(src), false
	}
	space := func(i int) int {
		for i < len(src) && strings.IndexByte(" \t\r\n\\", src[i]) >= 0 {
			i++
		}
		return i
	}
	word := func(c byte) bool {
		return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
	}
	add := func(written string, at int) {
		e := godotEntry{line: at, path: written}
		if strings.HasPrefix(written, "uid://") {
			e.path, e.uid = "", written
		}
		out = append(out, e)
	}
	previous, receiver := "", ""
	for i := 0; i < len(src); {
		switch c := src[i]; {
		case c == '#':
			for i < len(src) && src[i] != '\n' {
				i++
			}
		case c == '"' || c == '\'':
			_, end, _ := quoted(i)
			line += strings.Count(src[i:end], "\n")
			i, previous = end, ""
		case word(c):
			start := i
			for i < len(src) && word(src[i]) {
				i++
			}
			name, at := src[start:i], space(i)
			switch {
			case name == "extends":
				if written, _, ok := quoted(at); ok {
					add(written, line)
				}
			case (name == "preload" || name == "load") && at < len(src) && src[at] == '(' && receiver != "func" &&
				(receiver != "." || previous == "ResourceLoader"):
				written, end, ok := quoted(space(at + 1))
				if end = space(end); ok && end < len(src) && (src[end] == ')' || src[end] == ',') {
					add(written, line)
				} else {
					out = append(out, godotEntry{line: line, computed: true})
				}
			}
			if name == "func" {
				receiver = "func"
				continue
			}
			previous, receiver = name, ""
		case c == '.':
			receiver = "."
			i++
		default:
			if c == '\n' {
				line++
			} else if c != ' ' && c != '\t' {
				previous, receiver = "", ""
			}
			i++
		}
	}
	return out
}

// godotHeader reads the key=value attributes of a one-line [tag ...] header.
// Values are quoted strings or bare tokens, in any order.
func godotHeader(line, tag string) (map[string]string, bool) {
	rest, ok := strings.CutPrefix(line, "["+tag)
	if !ok {
		return nil, false
	}
	attrs := map[string]string{}
	for {
		rest = strings.TrimLeft(rest, " \t")
		if tail, ok := strings.CutPrefix(rest, "]"); ok {
			return attrs, strings.TrimSpace(tail) == ""
		}
		key, value, ok := strings.Cut(rest, "=")
		if !ok || key == "" || strings.ContainsAny(key, " \t]\"") {
			return nil, false
		}
		value = strings.TrimLeft(value, " \t")
		if !strings.HasPrefix(value, `"`) {
			end := strings.IndexAny(value, " \t]")
			if end <= 0 {
				return nil, false
			}
			attrs[key], rest = value[:end], value[end:]
			continue
		}
		end := 1
		for end < len(value) && value[end] != '"' {
			if value[end] == '\\' {
				end++
			}
			end++
		}
		if end >= len(value) {
			return nil, false
		}
		unquoted, err := strconv.Unquote(value[:end+1])
		if err != nil {
			return nil, false
		}
		attrs[key], rest = unquoted, value[end+1:]
	}
}
