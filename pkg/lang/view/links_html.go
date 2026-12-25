package view

import (
	"bytes"
	"cmp"
	"net/url"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

const (
	htmlFamily    = "html"
	htmlAssetEdge = "asset"
)

// htmlSpace is what HTML splits a list of ids on.
const htmlSpace = " \t\n\f\r"

func htmlPage(name string) bool {
	ext := strings.ToLower(path.Ext(name))
	return ext == ".html" || ext == ".htm"
}

// htmlPageLinks links the id references and local URLs of each HTML page. An
// id is looked up in its own page. A page that was not read is one unknown
// asset link, because it may name any file.
func htmlPageLinks(files []FileResult, byPath map[string][]FileResult, out []Link) []Link {
	var dirs map[string]bool
	for _, file := range files {
		if !htmlPage(file.Path) {
			continue
		}
		if dirs == nil {
			dirs = map[string]bool{".": true}
			for name := range byPath {
				for dir := path.Dir(name); !dirs[dir]; dir = path.Dir(dir) {
					dirs[dir] = true
				}
			}
		}
		if file.Err != "" || file.Result.Incomplete || file.Result.Skipped == lang.SkipBinary || file.Src == nil {
			out = append(out, Link{Family: htmlFamily, Edge: htmlAssetEdge, From: LinkEnd{Path: file.Path},
				Strategy: "repo-path", Status: "unknown", Reason: "unreadable"})
			continue
		}
		p := htmlReader{path: file.Path, byPath: byPath, dirs: dirs, ids: map[string]bool{},
			out: out}
		if slices.ContainsFunc(templateMarks, func(mark string) bool { return bytes.Contains(file.Src, []byte(mark)) }) {
			p.unsure = "template-action"
		}
		p.read(readMarkup(file.Src))
		out = p.out
	}
	return out
}

type htmlReader struct {
	path      string
	byPath    map[string][]FileResult
	dirs, ids map[string]bool
	// unsure is why an id may exist that the page does not spell, else empty.
	unsure          string
	scripted, based bool
	out             []Link
}

func (p *htmlReader) read(elements []markupElement) {
	// References may point forward, so the ids come first.
	for _, e := range elements {
		if e.InTemplate {
			continue
		}
		p.scripted = p.scripted || runsScript(e)
		if _, ok := e.attr("href"); ok && e.Tag == "base" {
			p.based = true
		}
		id, _ := e.attr("id")
		switch {
		case id == "":
		case unreadValue(id) != "":
			p.unsure = cmp.Or(p.unsure, unreadValue(id))
		case !p.ids[id]:
			p.ids[id] = true
		default:
			l := p.link("duplicate-id", "same-page", e)
			l.From.Key = id
			if p.unsure != "" {
				l.Reason = p.unsure
			} else {
				l.Status, l.To = "linked", &LinkEnd{Path: p.path, Key: id}
			}
			p.out = append(p.out, l)
		}
	}
	for _, e := range elements {
		for _, a := range e.Attrs {
			switch a.Name {
			case "for":
				switch e.Tag {
				case "label":
					p.idRefs("labels", e, a.Value, a.Value)
				case "output":
					p.idRefs("labels", e, a.Value, htmlList(a.Value)...)
				}
			case "aria-labelledby":
				p.idRefs("labels", e, a.Value, htmlList(a.Value)...)
			case "aria-describedby":
				p.idRefs("describes", e, a.Value, htmlList(a.Value)...)
			case "aria-controls":
				p.idRefs("controls", e, a.Value, htmlList(a.Value)...)
			case "href", "xlink:href", "src":
				if e.Tag != "base" {
					p.url(e, a.Name != "src", a.Value)
				}
			}
		}
	}
}

func htmlList(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool { return strings.ContainsRune(htmlSpace, r) })
}

// runsScript reports a script element of a script type, an event handler or a
// javascript: URL.
func runsScript(e markupElement) bool {
	if e.Tag == "script" {
		kind, _ := e.attr("type")
		kind = strings.ToLower(strings.TrimSpace(kind))
		if kind == "" || kind == "module" || strings.Contains(kind, "javascript") || strings.Contains(kind, "ecmascript") {
			return true
		}
	}
	return slices.ContainsFunc(e.Attrs, func(a markupAttr) bool {
		return strings.HasPrefix(a.Name, "on") ||
			strings.HasPrefix(strings.ToLower(strings.TrimSpace(a.Value)), "javascript:")
	})
}

func (p *htmlReader) link(edge, strategy string, e markupElement) Link {
	return Link{Family: htmlFamily, Edge: edge, From: LinkEnd{Path: p.path}, Strategy: strategy, Line: e.Line, Status: "unknown"}
}

// templateMarks open the actions of Go, Jinja, Liquid and ERB templates.
var templateMarks = []string{"{{", "{%", "<%"}

// unreadValue is why an attribute value does not spell its names, else empty.
func unreadValue(value string) string {
	switch {
	case slices.ContainsFunc(templateMarks, func(mark string) bool { return strings.Contains(value, mark) }):
		return "template-action"
	case strings.Contains(value, "${"):
		return "built-at-run-time"
	}
	return ""
}

// idRefs links the ids that the attribute value names. A value with a
// template action or a run-time part is one unknown, because its names are not
// known.
func (p *htmlReader) idRefs(edge string, e markupElement, value string, ids ...string) {
	unread := unreadValue(value)
	if unread != "" {
		ids = []string{value}
	}
	for _, id := range ids {
		if id == "" {
			continue
		}
		l := p.link(edge, "same-page", e)
		switch {
		case e.InTemplate:
			l.Reason = "inside-template"
		case unread != "":
			l.Reason = unread
		case edge == "anchor" && p.based:
			l.Reason = "base-element"
		case p.ids[id]:
			l.Status, l.To = "linked", &LinkEnd{Path: p.path, Key: id}
		case p.unsure != "":
			l.Reason = p.unsure
		case p.scripted:
			l.Reason = "script-may-add-id"
		default:
			l.Status, l.Reason, l.Target = "missing", reasonNoAnchor, &LinkEnd{Path: p.path, Key: id}
		}
		p.out = append(p.out, l)
	}
}

// url reads an href or src: a fragment of this page, or a local file.
func (p *htmlReader) url(e markupElement, href bool, value string) {
	value = strings.Trim(strings.NewReplacer("\t", "", "\n", "", "\r", "").Replace(value), htmlSpace)
	if value == "" || urlScheme.MatchString(value) || strings.HasPrefix(value, "//") {
		return
	}
	if fragment, ok := strings.CutPrefix(value, "#"); ok {
		if !href || fragment == "" || strings.EqualFold(fragment, "top") || strings.HasPrefix(fragment, ":~:") {
			return
		}
		// A browser tries the fragment as written, then decoded.
		if decoded, err := url.PathUnescape(fragment); err == nil && !p.ids[fragment] {
			fragment = decoded
		}
		p.idRefs("anchor", e, value, fragment)
		return
	}
	l := p.link(htmlAssetEdge, "repo-path", e)
	written := value
	if i := strings.IndexAny(written, "?#"); i >= 0 {
		written = written[:i]
	}
	switch {
	case e.InTemplate:
		l.Reason = "inside-template"
	case unreadValue(value) != "":
		l.Reason = unreadValue(value)
	case p.based:
		l.Reason = "base-element"
	case written == "":
		return
	case written[0] == '/' || written[0] == '\\':
		l.Reason = "root-relative"
	default:
		decoded, err := url.PathUnescape(written)
		if err != nil {
			l.Reason = "bad-escape"
			break
		}
		dir := path.Dir(p.path)
		if escapesTree(dir, decoded) {
			l.Reason = "outside-tree"
			break
		}
		target := path.Join(dir, decoded)
		if p.dirs[target] && len(p.byPath[target]) == 0 {
			l.Reason = "directory-target"
			break
		}
		l.To, l.Reason = markdownLinkEnd(p.byPath, p.dirs, target, strings.HasSuffix(decoded, "/"))
		if l.To != nil {
			l.Status = "linked"
		}
		l.missingIfAbsent(p.byPath, target)
	}
	p.out = append(p.out, l)
}
