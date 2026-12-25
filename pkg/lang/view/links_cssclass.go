package view

import (
	"bytes"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	cssClassFamily = "css-class"
	// reasonUtility is the reason of a class that a utility framework may make.
	reasonUtility = "utility-or-unknown"
)

// classBuilt is what is known of a class name built at run time.
type classBuilt struct{ prefix, suffix string }

type classAt struct{ path, name string }

type classTree struct {
	// css follows the loaded sheets and holds the gaps that hide a selector.
	css cssTree
	// uses and decls hold the first line of each class of a file.
	uses, decls map[classAt]int
	// computed holds the first line of a built name of each file.
	computed map[string]int
	built    []classBuilt
	tailwind bool
	// external reports a library that may set classes unseen.
	external bool
}

// cssClassLinks links each class that a file uses to the sheets that declare
// it, and states each selector that no file uses. A selector is unmatched only
// when no use can have gone unseen.
func cssClassLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	t := classTree{
		css:  cssTree{byPath: byPath, loads: map[string][]string{}, gaps: map[string]bool{}},
		uses: map[classAt]int{}, decls: map[classAt]int{}, computed: map[string]int{},
	}
	for _, file := range files {
		if strings.HasPrefix(path.Base(file.Path), "tailwind.config.") {
			t.tailwind = true
		}
		scanned := cssSheet(file.Path) || cssScript(file.Path) || htmlPage(file.Path) || cssMarkup(file.Path) || templateSource(file)
		switch {
		case file.Err == "vcs-metadata" || file.Err == lang.SkipFolder:
		case file.Err != "" || (scanned && file.Src == nil):
			t.css.gaps["unreadable"] = true
			if cssSheet(file.Path) {
				out = append(out, classLink("uses", file.Path, "", 0, "unknown", "unreadable"))
			}
		case cssUnreadSource(file.Path) ||
			(cssMarkup(file.Path) && (cssStyled(file.Src) || bytes.Contains(file.Src, []byte("class=")))):
			t.css.gaps["unread-style-source"] = true
		case cssSheet(file.Path):
			t.sheet(file.Path, file.Src, 1)
		case cssScript(file.Path):
			t.script(file.Path, file.Src, 1)
		case templateSource(file):
			if elements, ok := serverMarkup(file); ok {
				t.elements(file.Path, elements)
			} else {
				t.css.gaps["unread-style-source"] = true
			}
		case htmlPage(file.Path):
			t.page(file.Path, file.Src)
		}
	}
	return t.join(out)
}

func classLink(edge, file, name string, line int, status, reason string) Link {
	return Link{Family: cssClassFamily, Edge: edge, From: LinkEnd{Path: file, Key: name},
		Strategy: "class-name", Line: line, Status: status, Reason: reason}
}

func (t *classTree) join(out []Link) []Link {
	declared, used := map[string][]string{}, map[string]bool{}
	for d := range t.decls {
		declared[d.name] = append(declared[d.name], d.path)
	}
	gap := func(reasons ...string) string {
		for _, reason := range reasons {
			if t.css.gaps[reason] {
				return reason
			}
		}
		return ""
	}
	noSelector := gap("unreadable", "unread-style-source", "template-action", "outside-sheet")
	loaded := map[string]map[string]bool{}
	for use, line := range t.uses {
		used[use.name] = true
		if loaded[use.path] == nil {
			loaded[use.path] = t.css.loaded(use.path)
		}
		for _, sheet := range declared[use.name] {
			l := classLink("uses", use.path, use.name, line, "candidate", "")
			l.To = &LinkEnd{Path: sheet, Key: use.name}
			if loaded[use.path][sheet] {
				l.Status = "linked"
			}
			out = append(out, l)
		}
		if len(declared[use.name]) > 0 {
			continue
		}
		l := classLink("uses", use.path, use.name, line, "unmatched", "")
		switch {
		case noSelector != "":
			l.Status, l.Reason = "unknown", noSelector
		case t.tailwind:
			l.Status, l.Reason = "unknown", reasonUtility
		}
		out = append(out, l)
	}
	for file, line := range t.computed {
		out = append(out, classLink("uses", file, "", line, "unknown", "computed-name"))
	}
	noUse := gap("unreadable", "unread-style-source", "template-action")
	if noUse == "" && t.external {
		noUse = "external-script"
	}
	for _, d := range slices.Collect(maps.Keys(t.decls)) {
		if used[d.name] {
			continue
		}
		l := classLink("declares", d.path, d.name, t.decls[d], "unmatched", "")
		switch {
		case noUse != "":
			l.Status, l.Reason = "unknown", noUse
		case slices.ContainsFunc(t.built, func(b classBuilt) bool {
			return strings.HasPrefix(d.name, b.prefix) && strings.HasSuffix(d.name, b.suffix)
		}):
			l.Status, l.Reason = "unknown", "computed-name"
		}
		out = append(out, l)
	}
	return out
}

func first(seen map[classAt]int, file, name string, line int) {
	at := classAt{file, name}
	if old, ok := seen[at]; !ok || line < old {
		seen[at] = line
	}
}

func (t *classTree) build(file string, line int, b classBuilt) {
	t.built = append(t.built, b)
	if old, ok := t.computed[file]; !ok || line < old {
		t.computed[file] = line
	}
}

func (t *classTree) page(name string, src []byte) {
	if slices.ContainsFunc(templateMarks, func(mark string) bool { return bytes.Contains(src, []byte(mark)) }) {
		t.css.gaps["template-action"] = true
	}
	t.elements(name, readMarkup(src))
}

func (t *classTree) elements(name string, elements []markupElement) {
	based := slices.ContainsFunc(elements, func(e markupElement) bool {
		_, ok := e.attr("href")
		return ok && e.Tag == "base"
	})
	for _, e := range elements {
		switch e.Tag {
		case "style":
			// An action in a style element may declare or use any class.
			if bytes.Contains(e.Body, []byte(BuiltName)) {
				t.css.gaps["template-action"] = true
			}
			t.sheet(name, e.Body, e.BodyLine)
		case "script":
			if src, ok := e.attr("src"); ok {
				t.tailwind = t.tailwind || strings.Contains(src, "@tailwindcss") || strings.Contains(src, "cdn.tailwindcss.com")
				t.external = t.external || based || !t.inTree(name, src)
			}
			if runsScript(e) {
				t.script(name, e.Body, e.BodyLine)
			}
		case "link":
			rel, _ := e.attr("rel")
			href, ok := e.attr("href")
			switch {
			case !ok || !slices.Contains(htmlList(strings.ToLower(rel)), "stylesheet"):
			case based:
				t.css.gaps["outside-sheet"] = true
			default:
				t.css.load(name, href)
			}
		}
		for _, a := range e.Attrs {
			switch {
			case a.Name == "class" && unreadValue(a.Value) != "":
				t.build(name, e.Line, classBuilt{})
			case a.Name == "class":
				t.names(name, a.Value, e.Line)
			case a.Name == ":class" || a.Name == "x-bind:class" || a.Name == "ng-class":
				t.build(name, e.Line, classBuilt{})
			case strings.HasPrefix(a.Name, "on"):
				t.script(name, []byte(a.Value), e.Line)
			}
		}
	}
}

// inTree reports that a script src written in from names a file of the tree.
func (t *classTree) inTree(from, src string) bool {
	if i := strings.IndexAny(src, "?#"); i >= 0 {
		src = src[:i]
	}
	src = strings.Trim(src, htmlSpace)
	if src == "" || urlScheme.MatchString(src) || src[0] == '/' || escapesTree(path.Dir(from), src) {
		return false
	}
	return len(t.css.byPath[path.Join(path.Dir(from), src)]) > 0
}

// sheet reads the class selectors, @apply uses and imports of CSS text that
// starts on the given line of file.
func (t *classTree) sheet(file string, src []byte, line int) {
	if slices.ContainsFunc(templateMarks, func(mark string) bool { return bytes.Contains(src, []byte(mark)) }) {
		t.css.gaps["template-action"] = true
	}
	lineAt := func(i int) int { return line + bytes.Count(src[:i], []byte{'\n'}) }
	counted, at := 0, line
	for i := cssBlank(src, 0); i < len(src); i = cssBlank(src, i) {
		if c := src[i]; c == '{' || c == '}' || c == ';' {
			i++
			continue
		}
		at += bytes.Count(src[counted:i], []byte{'\n'})
		counted = i
		end := cssStatement(src, i)
		custom := bytes.HasPrefix(src[i:], []byte("--"))
		// A custom property may hold braces.
		for custom && end < len(src) && src[end] != ';' && src[end] != '}' {
			depth := 0
			for ; end < len(src); end++ {
				if src[end] == '{' {
					depth++
				} else if src[end] == '}' {
					if depth--; depth == 0 {
						end++
						break
					}
				}
			}
			end = cssStatement(src, end)
		}
		opens := end < len(src) && src[end] == '{'
		word := ""
		if src[i] == '@' {
			word = strings.ToLower(string(src[i+1 : cssName(src, i+1)]))
		}
		rest := min(i+1+len(word), end)
		switch {
		case custom:
		case word == "tailwind":
			t.tailwind = true
		case word == "import":
			href, _ := cssImport(src, cssBlank(src, rest))
			if href == "tailwindcss" || strings.HasPrefix(href, "tailwindcss/") {
				t.tailwind = true
			} else {
				t.css.load(file, href)
			}
		case word == "apply":
			for _, name := range strings.Fields(string(src[rest:end])) {
				if name != "!important" {
					first(t.uses, file, cssUnescape(name), lineAt(i))
				}
			}
		case opens && (word == "" || word == "scope" || word == "supports"):
			cssSelectors(src[i:end], func(name string, off int) {
				first(t.decls, file, name, at+bytes.Count(src[i:i+off], []byte{'\n'}))
			})
		}
		i = end
	}
}

// cssStatement is where the statement that starts at i ends: at its brace or
// semicolon, outside strings, comments and brackets.
func cssStatement(src []byte, i int) int {
	depth := 0
	for i < len(src) {
		switch c := src[i]; {
		case c == '"' || c == '\'':
			i = quoted(src, i)
			continue
		case c == '\\':
			i++
		case bytes.HasPrefix(src[i:], []byte("/*")):
			i = cssBlank(src, i)
			continue
		case c == '(' || c == '[':
			depth++
		case c == ')' || c == ']':
			depth--
		case depth <= 0 && (c == '{' || c == '}' || c == ';'):
			return i
		}
		i++
	}
	return len(src)
}

// cssSelectors calls found with each class of a selector list.
func cssSelectors(list []byte, found func(name string, off int)) {
	attribute := false
	for i := 0; i < len(list); i++ {
		switch c := list[i]; {
		case c == '"' || c == '\'':
			i = quoted(list, i) - 1
		case c == '\\':
			i++
		case bytes.HasPrefix(list[i:], []byte("/*")):
			i = cssBlank(list, i) - 1
		case c == '[':
			attribute = true
		case c == ']':
			attribute = false
		case c == '.' && !attribute && i+1 < len(list) && (list[i+1] < '0' || list[i+1] > '9'):
			if end := cssName(list, i+1); end > i+1 {
				found(cssUnescape(string(list[i+1:end])), i)
				i = end - 1
			}
		}
	}
}

// cssUnescape is the name that a CSS identifier spells.
func cssUnescape(name string) string {
	if !strings.Contains(name, `\`) {
		return name
	}
	var b strings.Builder
	for i := 0; i < len(name); i++ {
		if name[i] != '\\' || i+1 == len(name) {
			b.WriteByte(name[i])
			continue
		}
		i++
		end := i
		for end < len(name) && end < i+6 && strings.IndexByte("0123456789abcdefABCDEF", name[end]) >= 0 {
			end++
		}
		if end == i {
			b.WriteByte(name[i])
			continue
		}
		r, _ := strconv.ParseUint(name[i:end], 16, 32)
		b.WriteRune(min(rune(r), utf8.MaxRune))
		if end < len(name) && name[end] == ' ' {
			end++
		}
		i = end - 1
	}
	return b.String()
}
