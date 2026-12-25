package view

import (
	"bytes"
	"maps"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	cssFamily = "css-var"
	// cssCandidateLimit bounds the candidate definitions of one use.
	cssCandidateLimit = 8
	// reasonNoDefinition is the reason of a name that nothing defines.
	reasonNoDefinition = "property-not-defined"
)

func cssSheet(name string) bool { return strings.EqualFold(path.Ext(name), ".css") }

func cssScript(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
		return true
	}
	return false
}

// cssUnreadSource reports a file that can define names and is not scanned.
func cssUnreadSource(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".scss", ".less", ".sass", ".pcss", ".postcss", ".sss", ".styl", ".vue", ".svelte", ".astro",
		".jsx", ".tsx", ".mdx", ".xhtml", ".php", ".erb", ".ejs", ".njk", ".hbs", ".handlebars", ".mustache",
		".liquid", ".twig", ".jinja", ".jinja2", ".j2", ".pug", ".haml", ".cshtml", ".razor":
		return true
	}
	return false
}

// cssMarkup reports a file that defines names only when it holds a style or a
// script, so its bytes decide.
func cssMarkup(name string) bool { return strings.EqualFold(path.Ext(name), ".svg") }

// cssStyled reports markup with a style element, a script or a style attribute
// that spells a custom property.
func cssStyled(src []byte) bool {
	return slices.ContainsFunc(readMarkup(src), func(e markupElement) bool {
		style, _ := e.attr("style")
		return e.Tag == "style" || strings.HasSuffix(e.Tag, ":style") || runsScript(e) || strings.Contains(style, "--")
	})
}

type cssUse struct {
	path, name string
	line       int
	fallback   bool
}

type cssTree struct {
	byPath map[string][]FileResult
	uses   []cssUse
	// defs holds the files that define each name.
	defs map[string]map[string]bool
	// loads holds the sheets of the tree that a page or sheet loads.
	loads map[string][]string
	// gaps holds why a definition may exist that was not seen.
	gaps map[string]bool
}

// cssGaps are the reasons of cssTree.gaps, the first one found wins.
var cssGaps = []string{"unreadable", "unread-style-source", "computed-property", "template-action", "escaped-name", "outside-sheet"}

// cssVarLinks links each var(--x) of the CSS files, style elements and style
// attributes to the files that define --x. A definition in the same file or in
// a loaded sheet is linked, any other is a candidate. A name that nothing
// defines is missing only when no definition can have gone unseen.
func cssVarLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	t := cssTree{byPath: byPath, defs: map[string]map[string]bool{}, loads: map[string][]string{}, gaps: map[string]bool{}}
	for _, file := range files {
		scanned := cssSheet(file.Path) || cssScript(file.Path) || htmlPage(file.Path) || cssMarkup(file.Path) || templateSource(file)
		switch {
		case file.Err == "vcs-metadata" || file.Err == lang.SkipFolder:
		case file.Err != "" || (scanned && file.Src == nil):
			t.gaps["unreadable"] = true
			// The html family already states an unread page.
			if cssSheet(file.Path) {
				out = append(out, Link{Family: cssFamily, Edge: "uses", From: LinkEnd{Path: file.Path},
					Strategy: "custom-property", Status: "unknown", Reason: "unreadable"})
			}
		case cssUnreadSource(file.Path) || (cssMarkup(file.Path) && cssStyled(file.Src)):
			t.gaps["unread-style-source"] = true
		case cssSheet(file.Path):
			t.sheet(file.Path, file.Src, 1)
		case cssScript(file.Path):
			t.script(file.Path, file.Src)
		case templateSource(file):
			if elements, ok := serverMarkup(file); ok {
				t.elements(file.Path, elements)
			} else {
				t.gaps["unread-style-source"] = true
			}
		case htmlPage(file.Path):
			t.page(file.Path, file.Src)
		}
	}
	loaded := map[string]map[string]bool{}
	for _, use := range t.uses {
		if loaded[use.path] == nil {
			loaded[use.path] = t.loaded(use.path)
		}
		out = t.join(use, loaded[use.path], out)
	}
	return out
}

func (t *cssTree) join(use cssUse, loaded map[string]bool, out []Link) []Link {
	link := Link{Family: cssFamily, Edge: "uses", From: LinkEnd{Path: use.path}, Strategy: "custom-property", Line: use.line}
	unknown := func(reason string) []Link {
		l := link
		l.From.Key, l.Status, l.Reason = use.name, "unknown", reason
		return append(out, l)
	}
	switch {
	case strings.Contains(use.name, `\`):
		return unknown("escaped-name")
	case use.name == "":
		return unknown("computed-name")
	}
	defs := slices.Sorted(maps.Keys(t.defs[use.name]))
	others := 0
	for _, def := range defs {
		if !loaded[def] {
			others++
		}
	}
	for _, def := range defs {
		l := link
		l.To, l.Status = &LinkEnd{Path: def, Key: use.name}, "linked"
		if !loaded[def] {
			if others > cssCandidateLimit {
				continue
			}
			l.Status = "candidate"
		}
		out = append(out, l)
	}
	switch {
	case others > cssCandidateLimit:
		return unknown("too-many-definitions")
	case len(defs) > 0:
		return out
	case use.fallback:
		return unknown("fallback")
	}
	for _, reason := range cssGaps {
		if t.gaps[reason] {
			return unknown(reason)
		}
	}
	link.From.Key, link.Status, link.Reason = use.name, "missing", reasonNoDefinition
	link.Target = &LinkEnd{Path: use.path, Key: use.name}
	return append(out, link)
}

// loaded is name and every sheet it loads, directly or through another.
func (t *cssTree) loaded(name string) map[string]bool {
	seen := map[string]bool{name: true}
	for queue := []string{name}; len(queue) > 0; queue = queue[1:] {
		for _, next := range t.loads[queue[0]] {
			if !seen[next] {
				seen[next] = true
				queue = append(queue, next)
			}
		}
	}
	return seen
}

// load records that from loads the stylesheet written as href. A target that
// is not a sheet of the tree is outside it: a URL, a package or a build output.
func (t *cssTree) load(from, href string) {
	if i := strings.IndexAny(href, "?#"); i >= 0 {
		href = href[:i]
	}
	decoded, err := url.PathUnescape(strings.Trim(href, htmlSpace))
	if err == nil && decoded != "" && unreadValue(decoded) == "" && !urlScheme.MatchString(decoded) &&
		decoded[0] != '/' && decoded[0] != '\\' && !escapesTree(path.Dir(from), decoded) {
		target := path.Join(path.Dir(from), decoded)
		if cssSheet(target) && len(t.byPath[target]) > 0 {
			t.loads[from] = append(t.loads[from], target)
			return
		}
	}
	t.gaps["outside-sheet"] = true
}

func (t *cssTree) page(name string, src []byte) { t.elements(name, readMarkup(src)) }

func (t *cssTree) elements(name string, elements []markupElement) {
	based := slices.ContainsFunc(elements, func(e markupElement) bool {
		_, ok := e.attr("href")
		return ok && e.Tag == "base"
	})
	for _, e := range elements {
		switch e.Tag {
		case "style":
			// An action in a style element may define or use any name.
			if bytes.Contains(e.Body, []byte(BuiltName)) {
				t.gaps["template-action"] = true
			}
			t.sheet(name, e.Body, e.BodyLine)
		case "script":
			t.script(name, e.Body)
		case "link":
			rel, _ := e.attr("rel")
			href, ok := e.attr("href")
			if !ok || !slices.Contains(htmlList(strings.ToLower(rel)), "stylesheet") {
				break
			}
			if based {
				t.gaps["outside-sheet"] = true
				break
			}
			t.load(name, href)
		}
		for _, a := range e.Attrs {
			switch {
			case a.Name == "style":
				found := len(t.uses)
				t.sheet(name, []byte(a.Value), e.Line)
				if strings.Contains(a.Value, BuiltName) {
					t.gaps["computed-property"] = true
					if !slices.ContainsFunc(t.uses[found:], func(u cssUse) bool { return u.name == "" }) {
						t.uses = append(t.uses, cssUse{path: name, line: e.Line})
					}
				}
				// An attribute has one line, that of its tag.
				for i := len(t.uses) - 1; i >= 0 && t.uses[i].path == name && t.uses[i].line > e.Line; i-- {
					t.uses[i].line = e.Line
				}
			case strings.HasPrefix(a.Name, "on"):
				t.script(name, []byte(a.Value))
			}
		}
	}
}

func (t *cssTree) define(file, name string) {
	if strings.Contains(name, `\`) {
		t.gaps["escaped-name"] = true
		return
	}
	if t.defs[name] == nil {
		t.defs[name] = map[string]bool{}
	}
	t.defs[name][file] = true
}

func cssNameByte(c byte) bool {
	return c == '-' || c == '_' || c >= 0x80 || (c >= '0' && c <= '9') || (c|0x20 >= 'a' && c|0x20 <= 'z')
}

// cssName is the end of the name that starts at i, escapes included.
func cssName(src []byte, i int) int {
	for i < len(src) {
		switch {
		case src[i] == '\\' && i+1 < len(src):
			i += 2
		case cssNameByte(src[i]):
			i++
		default:
			return i
		}
	}
	return i
}

// cssBlank is the end of the space and comments that start at i.
func cssBlank(src []byte, i int) int {
	for i < len(src) {
		switch {
		case strings.IndexByte(htmlSpace, src[i]) >= 0:
			i++
		case bytes.HasPrefix(src[i:], []byte("/*")):
			end := bytes.Index(src[i+2:], []byte("*/"))
			if end < 0 {
				return len(src)
			}
			i += end + 4
		default:
			return i
		}
	}
	return i
}

// quoted is the end of the string that opens at i. A line end closes it too.
func quoted(src []byte, i int) int {
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case src[i]:
			return j + 1
		case '\n':
			return j
		}
	}
	return len(src)
}

// sheet reads the definitions, uses and imports of CSS text that starts on
// the given line of file.
func (t *cssTree) sheet(file string, src []byte, line int) {
	if slices.ContainsFunc(templateMarks, func(mark string) bool { return bytes.Contains(src, []byte(mark)) }) {
		t.gaps["template-action"] = true
	}
	// last is the byte before the next token, blanks and comments aside.
	last, counted := byte(';'), 0
	for i := cssBlank(src, 0); i < len(src); i = cssBlank(src, i) {
		c, end := src[i], i+1
		switch {
		case c == '"' || c == '\'':
			end = quoted(src, i)
		case c == '@':
			end = cssName(src, i+1)
			at := cssBlank(src, end)
			switch strings.ToLower(string(src[i+1 : end])) {
			case "property":
				if name := string(src[at:cssName(src, at)]); strings.HasPrefix(name, "--") {
					t.define(file, name)
					end = at + len(name)
				}
			case "import":
				var href string
				href, end = cssImport(src, at)
				t.load(file, href)
			}
		case cssNameByte(c) || c == '\\':
			end = cssName(src, i)
			word, next := string(src[i:end]), cssBlank(src, end)
			switch {
			case strings.HasPrefix(word, "--") && next < len(src) && src[next] == ':' && strings.IndexByte("{};", last) >= 0:
				t.define(file, word)
			case end < len(src) && src[end] == '(' && strings.EqualFold(word, "var"):
				at := cssBlank(src, end+1)
				stop := cssName(src, at)
				if name := string(src[at:stop]); strings.HasPrefix(name, "--") {
					after := cssBlank(src, stop)
					line += bytes.Count(src[counted:i], []byte{'\n'})
					counted = i
					use := cssUse{path: file, name: name, line: line, fallback: after < len(src) && src[after] == ','}
					if after < len(src) && src[after] != ',' && src[after] != ')' || name == "--" {
						use.name = ""
					}
					t.uses = append(t.uses, use)
					end = stop
				}
			case end < len(src) && src[end] == '(' && strings.EqualFold(word, "url"):
				// An unquoted URL may hold what looks like a comment.
				at := cssBlank(src, end+1)
				if at < len(src) && src[at] != '"' && src[at] != '\'' {
					if n := bytes.IndexByte(src[end:], ')'); n >= 0 {
						end += n
					}
				}
			}
		}
		last, i = src[end-1], end
	}
}

// cssImport reads the target of an @import written at i and where it ends.
func cssImport(src []byte, i int) (string, int) {
	if len(src)-i >= 4 && strings.EqualFold(string(src[i:i+4]), "url(") {
		i = cssBlank(src, i+4)
		if i < len(src) && src[i] != '"' && src[i] != '\'' {
			n := bytes.IndexByte(src[i:], ')')
			if n < 0 {
				return "", len(src)
			}
			return string(src[i : i+n]), i + n
		}
	}
	if i >= len(src) || (src[i] != '"' && src[i] != '\'') {
		return "", min(i+1, len(src))
	}
	end := quoted(src, i)
	return strings.Trim(string(src[i:end]), `"'`), end
}

// script reads the properties a script sets. A setProperty call with a
// literal name defines it. Any other one, cssText and a set style attribute
// may define any name.
func (t *cssTree) script(file string, src []byte) {
	// templates holds the open braces of each ${ } of a template literal.
	var templates []int
	last := byte(';')
	word := ""
	template := func(i int) int {
		for ; i < len(src); i++ {
			switch {
			case src[i] == '\\':
				i++
			case src[i] == '`':
				return i + 1
			case bytes.HasPrefix(src[i:], []byte("${")):
				templates = append(templates, 0)
				return i + 2
			}
		}
		return len(src)
	}
	for i := cssBlank(src, 0); i < len(src); i = cssBlank(src, i) {
		c, end := src[i], i+1
		switch {
		case bytes.HasPrefix(src[i:], []byte("//")):
			if n := bytes.IndexByte(src[i:], '\n'); n >= 0 {
				i += n
			} else {
				i = len(src)
			}
			continue
		case c == '"' || c == '\'':
			end = quoted(src, i)
		case c == '`':
			end = template(i + 1)
		case c == '/' && (strings.IndexByte("(,=:[!&|?{};+-*%<>~^", last) >= 0 || word == "return"):
			end = scriptRegexp(src, i)
		case c == '{' && len(templates) > 0:
			templates[len(templates)-1]++
		case c == '}' && len(templates) > 0:
			if n := len(templates) - 1; templates[n] > 0 {
				templates[n]--
			} else {
				templates = templates[:n]
				end = template(i + 1)
			}
		case cssNameByte(c) || c == '$':
			for end < len(src) && (cssNameByte(src[end]) && src[end] != '-' || src[end] == '$') {
				end++
			}
			switch string(src[i:end]) {
			case "cssText":
				t.gaps["computed-property"] = true
			case "setProperty":
				if name, ok := scriptArgument(src, end); ok && strings.HasPrefix(name, "--") && !strings.Contains(name, BuiltName) {
					t.define(file, name)
				} else {
					t.gaps["computed-property"] = true
				}
			case "setAttribute":
				if name, ok := scriptArgument(src, end); ok && strings.EqualFold(name, "style") {
					t.gaps["computed-property"] = true
				}
			}
		}
		word = ""
		if cssNameByte(c) {
			word = string(src[i:end])
		}
		last, i = src[end-1], end
	}
}

// scriptRegexp is the end of the regular expression that opens at i.
func scriptRegexp(src []byte, i int) int {
	class := false
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case '[':
			class = true
		case ']':
			class = false
		case '\n':
			return j
		case '/':
			if !class {
				return j + 1
			}
		}
	}
	return len(src)
}

// scriptArgument is the first argument of a call whose name ends at i, when it
// is one whole literal that spells its value.
func scriptArgument(src []byte, i int) (string, bool) {
	i = cssBlank(src, i)
	if i >= len(src) || src[i] != '(' {
		return "", false
	}
	i = cssBlank(src, i+1)
	if i >= len(src) || strings.IndexByte("\"'`", src[i]) < 0 {
		return "", false
	}
	n := bytes.IndexByte(src[i+1:], src[i])
	if n < 0 {
		return "", false
	}
	value := string(src[i+1 : i+1+n])
	after := cssBlank(src, i+n+2)
	if after >= len(src) || (src[after] != ',' && src[after] != ')') || strings.ContainsAny(value, "\\\n") || unreadValue(value) != "" {
		return "", false
	}
	return value, true
}
