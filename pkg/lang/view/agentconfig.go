package view

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	toml "github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// MaxMCPConfigBytes is the largest configuration file ReadMCPServers reads.
const MaxMCPConfigBytes = 1 << 20

// MCPFile is one configuration file that is in the tree. Servers is nil unless Status is "read",
// so a file that was not read never looks like a file with no server.
type MCPFile struct {
	Path    string      `json:"path"`
	Status  string      `json:"status"` // read or unknown
	Reason  string      `json:"reason,omitempty"`
	Servers []MCPServer `json:"servers,omitzero"`
}

// MCPServer is one server a file asks an agent to start or to reach. It carries names and classes,
// never an argument, a URL or a value.
type MCPServer struct {
	Name             string `json:"name,omitempty"`
	NameWithheld     bool   `json:"name_withheld,omitempty"`
	Line             int    `json:"line"`
	Transport        string `json:"transport"` // process, remote or unknown
	TransportUnknown string `json:"transport_unknown,omitempty"`
	// Start says what starts a process server.
	Start   *MCPStart  `json:"start,omitempty"`
	Env     []MCPEntry `json:"env,omitempty"`
	Headers []MCPEntry `json:"headers,omitempty"`
	// EnvUnknown says why Env and Headers may not be every entry.
	EnvUnknown string `json:"env_unknown,omitempty"`
}

// MCPStart is what starts a process server. Class is set for a package and a container. An exact
// class says one version or digest is written. It does not say that version is safe.
type MCPStart struct {
	Kind    string `json:"kind"` // package, container, file, program or unknown
	Runner  string `json:"runner,omitempty"`
	Class   string `json:"class,omitempty"` // exact, floating or unknown
	File    string `json:"file,omitempty"`  // present, missing or unknown
	Unknown string `json:"unknown_reason,omitempty"`
}

// MCPEntry is one environment or header entry.
type MCPEntry struct {
	Name         string `json:"name,omitempty"`
	NameWithheld bool   `json:"name_withheld,omitempty"`
	Form         string `json:"form"` // literal, reference or unknown
}

// mcpFiles are the files read, in path order.
var mcpFiles = []struct{ path, key string }{
	{".codex/config.toml", "mcp_servers"},
	{".cursor/mcp.json", "mcpServers"},
	{".mcp.json", "mcpServers"},
	{".vscode/mcp.json", "servers"},
}

// ReadMCPServers reads the agent configuration files at the root of fsys. A file that is not there
// has no row. It starts nothing and fetches nothing.
//
// Provisional: see the package comment.
func ReadMCPServers(fsys fs.FS) []MCPFile {
	out := []MCPFile{}
	for _, want := range mcpFiles {
		src, reason := readMCPFile(fsys, want.path)
		if reason == "absent" {
			continue
		}
		var entries map[string]mcpEntry
		if reason == "" {
			switch {
			case strings.HasSuffix(want.path, ".toml"):
				entries, reason = tomlServers(src, want.key)
			default:
				entries, reason = jsonServers(src, want.key, want.path == ".vscode/mcp.json")
			}
		}
		if reason != "" {
			out = append(out, MCPFile{Path: want.path, Status: "unknown", Reason: reason})
			continue
		}
		file := MCPFile{Path: want.path, Status: "read", Servers: []MCPServer{}}
		// Two withheld names on one line compare equal, so they keep the order of the written names.
		for _, name := range slices.Sorted(maps.Keys(entries)) {
			e := entries[name]
			server := readMCPServer(fsys, e, strings.HasSuffix(want.path, ".toml"))
			server.Line = e.line
			server.Name, server.NameWithheld = mcpName(name)
			file.Servers = append(file.Servers, server)
		}
		slices.SortStableFunc(file.Servers, func(a, b MCPServer) int {
			return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Name, b.Name))
		})
		out = append(out, file)
	}
	return out
}

func readMCPFile(fsys fs.FS, name string) ([]byte, string) {
	if linkedOutside(fsys, name) {
		return nil, "unreadable"
	}
	info, err := fs.Stat(fsys, name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, "absent"
	case err != nil:
		return nil, "unreadable"
	case !info.Mode().IsRegular():
		return nil, "not-a-regular-file"
	}
	f, err := fsys.Open(name)
	if err != nil {
		return nil, "unreadable"
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, MaxMCPConfigBytes+1))
	if err != nil {
		return nil, "unreadable"
	}
	if len(src) > MaxMCPConfigBytes {
		return nil, "too-large"
	}
	return withoutByteOrderMark(src), ""
}

// linkedOutside says whether a link on the way to name leads out of fsys. An absolute target and a chain
// too long to follow count as out. A file system that cannot read links shows none.
func linkedOutside(fsys fs.FS, name string) bool {
	// done holds no link, so ".." from it is its parent.
	done, rest := ".", strings.Split(name, "/")
	for links := 0; len(rest) > 0; {
		part := rest[0]
		rest = rest[1:]
		if part == ".." {
			if done == "." {
				return true
			}
			done = path.Dir(done)
			continue
		}
		at := path.Join(done, part)
		info, err := fs.Lstat(fsys, at)
		if err != nil {
			return false
		}
		if info.Mode()&fs.ModeSymlink == 0 {
			done = at
			continue
		}
		target, err := fs.ReadLink(fsys, at)
		if links++; err != nil || links > 40 || filepath.IsAbs(target) {
			return true
		}
		rest = append(strings.Split(filepath.ToSlash(target), "/"), rest...)
	}
	return false
}

// mcpEntry is one server's written value and the line of its name.
type mcpEntry struct {
	line  int
	value any
}

func jsonServers(src []byte, key string, jsonc bool) (map[string]mcpEntry, string) {
	if jsonc {
		var ok bool
		if src, ok = plainJSON(src); !ok {
			return nil, "syntax-error"
		}
	}
	if !json.Valid(src) {
		return nil, "syntax-error"
	}
	dec := json.NewDecoder(bytes.NewReader(src))
	dec.UseNumber()
	lines := map[string]int{}
	duplicate := false
	// value reads one JSON value. depth and under say where it is, so the lines of the server
	// names are kept.
	var value func(depth int, under bool) any
	value = func(depth int, under bool) any {
		tok, _ := dec.Token()
		switch tok {
		case json.Delim('{'):
			m := map[string]any{}
			for dec.More() {
				k, _ := dec.Token()
				name, _ := k.(string)
				if _, seen := m[name]; seen {
					duplicate = true
				}
				if under && depth == 1 {
					lines[name] = 1 + bytes.Count(src[:dec.InputOffset()], []byte("\n"))
				}
				m[name] = value(depth+1, under || depth == 0 && name == key)
			}
			_, _ = dec.Token()
			return m
		case json.Delim('['):
			list := []any{}
			for dec.More() {
				list = append(list, value(depth+1, false))
			}
			_, _ = dec.Token()
			return list
		}
		return tok
	}
	root, ok := value(0, false).(map[string]any)
	switch {
	case duplicate:
		return nil, "duplicate-key"
	case !ok:
		return nil, "bad-shape"
	}
	return serverEntries(root, key, lines)
}

func serverEntries(root map[string]any, key string, lines map[string]int) (map[string]mcpEntry, string) {
	out := map[string]mcpEntry{}
	written, ok := root[key]
	if !ok {
		return out, ""
	}
	servers, ok := written.(map[string]any)
	if !ok {
		return nil, "bad-shape"
	}
	for name, v := range servers {
		out[name] = mcpEntry{line: max(lines[name], 1), value: v}
	}
	return out, ""
}

// plainJSON blanks comments and trailing commas, keeping every offset and newline. It reports
// false for a block comment that does not end.
func plainJSON(src []byte) ([]byte, bool) {
	out := slices.Clone(src)
	// comma is the offset of a comma with nothing but space and comments after it, last the
	// significant byte before the current one.
	comma, last := -1, byte(0)
	for i := 0; i < len(out); i++ {
		c := out[i]
		switch {
		case c == '/' && i+1 < len(out) && out[i+1] == '/':
			for ; i < len(out) && out[i] != '\n'; i++ {
				out[i] = ' '
			}
			continue
		case c == '/' && i+1 < len(out) && out[i+1] == '*':
			end := bytes.Index(out[i+2:], []byte("*/"))
			if end < 0 {
				return nil, false
			}
			for stop := i + end + 4; i < stop; i++ {
				if out[i] != '\n' {
					out[i] = ' '
				}
			}
			i--
			continue
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			continue
		case (c == '}' || c == ']') && comma >= 0:
			out[comma] = ' '
		}
		comma = -1
		if c == ',' && last != '{' && last != '[' && last != ',' {
			comma = i
		}
		last = c
		if c == '"' {
			for i++; i < len(out) && out[i] != '"'; i++ {
				if out[i] == '\\' {
					i++
				}
			}
		}
	}
	return out, true
}

func tomlServers(src []byte, key string) (map[string]mcpEntry, string) {
	root := map[string]any{}
	if err := toml.Unmarshal(src, &root); err != nil {
		return nil, "syntax-error"
	}
	// The decoder keeps no positions, so the first key that names each server gives its line.
	lines := map[string]int{}
	var p unstable.Parser
	p.Reset(src)
	var table []string
	note := func(path []string, at *unstable.Node) {
		if len(path) >= 2 && path[0] == key && lines[path[1]] == 0 {
			lines[path[1]] = p.Shape(at.Raw).Start.Line
		}
	}
	// walk notes the server names that a key and value write, through inline tables.
	var walk func(prefix []string, kv *unstable.Node)
	walk = func(prefix []string, kv *unstable.Node) {
		path := slices.Clone(prefix)
		for it := kv.Key(); it.Next(); {
			path = append(path, string(it.Node().Data))
			note(path, it.Node())
		}
		if v := kv.Value(); v.Kind == unstable.InlineTable {
			for it := v.Children(); it.Next(); {
				walk(path, it.Node())
			}
		}
	}
	for p.NextExpression() {
		switch e := p.Expression(); e.Kind {
		case unstable.Table, unstable.ArrayTable:
			table = nil
			for it := e.Key(); it.Next(); {
				table = append(table, string(it.Node().Data))
				note(table, it.Node())
			}
		case unstable.KeyValue:
			walk(table, e)
		}
	}
	if p.Error() != nil {
		return nil, "syntax-error"
	}
	return serverEntries(root, key, lines)
}

func readMCPServer(fsys fs.FS, e mcpEntry, codex bool) MCPServer {
	m, ok := e.value.(map[string]any)
	if !ok {
		return MCPServer{Transport: "unknown", TransportUnknown: "bad-shape"}
	}
	var s MCPServer
	s.Transport, s.TransportUnknown = mcpTransport(m)
	if s.Transport == "process" {
		start := mcpStart(fsys, m)
		s.Start = &start
	}
	bad := false
	table := func(key string, form func(any) string) []MCPEntry {
		v, ok := m[key]
		if !ok {
			return nil
		}
		t, ok := v.(map[string]any)
		bad = bad || !ok
		var out []MCPEntry
		for name, value := range t {
			entry := MCPEntry{Form: form(value)}
			entry.Name, entry.NameWithheld = mcpName(name)
			out = append(out, entry)
		}
		return out
	}
	reference := func(any) string { return "reference" }
	if codex {
		// Codex hands a written value on as it is.
		literal := func(any) string { return "literal" }
		s.Env = table("env", literal)
		s.Headers = append(table("http_headers", literal), table("env_http_headers", reference)...)
		if v, ok := m["env_vars"]; ok {
			list, ok := v.([]any)
			bad = bad || !ok
			for _, item := range list {
				name, ok := item.(string)
				if t, isTable := item.(map[string]any); isTable {
					name, ok = t["name"].(string)
				}
				if !ok {
					bad = true
					continue
				}
				entry := MCPEntry{Form: "reference"}
				entry.Name, entry.NameWithheld = mcpName(name)
				s.Env = append(s.Env, entry)
			}
		}
		if _, ok := m["bearer_token_env_var"]; ok {
			s.Headers = append(s.Headers, MCPEntry{Name: "Authorization", Form: "reference"})
		}
	} else {
		s.Env, s.Headers = table("env", writtenForm), table("headers", writtenForm)
	}
	for _, list := range [][]MCPEntry{s.Env, s.Headers} {
		slices.SortFunc(list, func(a, b MCPEntry) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Form, b.Form)) })
	}
	switch _, envFile := m["envFile"]; {
	case bad:
		s.EnvUnknown = "bad-shape"
	case envFile:
		s.EnvUnknown = "env-file"
	}
	return s
}

var mcpReference = regexp.MustCompile(`\$\{[^}]+\}`)

// writtenForm reads a JSON value. One that holds a ${...} reference is a reference, also when
// text or a default is written beside it.
func writtenForm(v any) string {
	switch v := v.(type) {
	case string:
		if mcpReference.MatchString(v) {
			return "reference"
		}
		return "literal"
	case map[string]any, []any:
		return "unknown"
	}
	return "literal"
}

func mcpTransport(m map[string]any) (string, string) {
	_, command := m["command"]
	_, url := m["url"]
	kind := ""
	if v, ok := m["type"]; ok {
		written, _ := v.(string)
		switch strings.ToLower(written) {
		case "stdio":
			kind = "process"
		case "http", "sse", "streamable-http", "streamable_http", "streamablehttp", "ws", "remote":
			kind = "remote"
		default:
			return "unknown", "unrecognized-type"
		}
	}
	switch {
	case command && url:
		return "unknown", "command-and-url"
	case !command && !url:
		return "unknown", "no-command-or-url"
	case command && kind == "remote", url && kind == "process":
		return "unknown", "type-disagrees"
	case command:
		return "process", ""
	}
	return "remote", ""
}

// secretShapes are the written forms of common credentials.
var secretShapes = regexp.MustCompile(`(?:gh[pousr]_|github_pat_|glpat-|xox[abprs]-|sk-|AKIA|ASIA|AIza|eyJ)[A-Za-z0-9_-]{12,}|://`)

var longRun = regexp.MustCompile(`[A-Za-z0-9+=]{24,}`)

// mcpName withholds a name that has the shape of a credential rather than of a name. A name that
// only says it holds one, as GITHUB_TOKEN does, is printed.
func mcpName(name string) (string, bool) {
	withheld := secretShapes.MatchString(name)
	for _, run := range longRun.FindAllString(name, -1) {
		withheld = withheld || strings.ContainsAny(run, "0123456789") &&
			run != strings.ToLower(run) && run != strings.ToUpper(run)
	}
	if withheld {
		return "", true
	}
	return name, false
}
