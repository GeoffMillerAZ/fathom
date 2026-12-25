package deps

import (
	"bytes"
	"context"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// A page imports what it loads. Neither dialect is measured, so no init sets
// an admission.

var urlScheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*:`)

type pageSite struct {
	raw  string
	line int
}

type pageBody struct {
	src    []byte
	line   int
	module bool
}

type page struct {
	sites   []pageSite
	scripts []pageBody
	// based says a base element moves every relative address of the page.
	based, mapped bool
}

func readPageDependencies(ctx context.Context, repo repositoryFS, src []byte, resolver Resolver, out *result) {
	p := page{}
	if out.Dialect == "css" {
		p.css(src, 1, out)
	} else {
		p.html(src, out)
	}
	for _, s := range p.sites {
		if ctx.Err() != nil {
			return
		}
		if resolver != nil {
			out.resolveExtension(ctx, resolver, ResolveRequest{Repo: repo, From: out.Path, Raw: s.raw, Kind: KindImport, Line: s.line})
			continue
		}
		target, code := p.resolve(repo, out.Path, s.raw)
		if code != "" {
			out.addUnknown(Unknown{Code: code, Raw: s.raw, Line: s.line, DecidableBy: []DecidableBy{DecideToolchain}})
			continue
		}
		out.addEdge(Edge{Kind: KindImport, Raw: s.raw, To: target, Resolution: ResolvedFile, Line: s.line, Provenance: ProvenanceBuiltin})
	}
	for _, s := range p.scripts {
		if ctx.Err() != nil {
			return
		}
		p.script(ctx, repo, s, resolver, out)
	}
	templateActions(src, out)
}

// templateActions marks each line of a page or a sheet that holds a template
// action. An action can write a load, or decide one, wherever it stands: in
// markup, a style, a script or an attribute.
func templateActions(src []byte, out *result) {
	named := map[int]bool{}
	for _, u := range out.Unknowns {
		if u.Code == UnknownUnsupportedConstruct {
			named[u.Line] = true
		}
	}
	for i, l := range bytes.Split(src, []byte("\n")) {
		if bytes.Contains(l, []byte("{{")) && !named[i+1] {
			out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Line: i + 1, DecidableBy: []DecidableBy{DecideToolchain}})
		}
	}
}

// screen says why a written address is not a path relative to the page.
func (p *page) screen(raw string) UnknownCode {
	switch {
	case strings.Contains(raw, "{{"):
		return UnknownUnsupportedConstruct
	case strings.HasPrefix(raw, "//"):
		return UnknownExternalUnpinned
	case urlScheme.MatchString(raw):
		return UnknownExternalUnpinned
	case strings.HasPrefix(raw, "/"):
		return UnknownUnresolvedAlias
	case p.based:
		return UnknownUnsupportedConstruct
	}
	return ""
}

// resolve reads a src, href or @import address. A bare name there is a path
// beside the file, not a package.
func (p *page) resolve(repo repositoryFS, from, raw string) (string, UnknownCode) {
	if code := p.screen(raw); code != "" {
		return "", code
	}
	written := raw
	if i := strings.IndexAny(written, "?#"); i >= 0 {
		written = written[:i]
	}
	name, err := url.PathUnescape(written)
	if err != nil || name == "" || strings.HasSuffix(name, "/") || strings.Contains(name, `\`) {
		return "", UnknownUnsupportedConstruct
	}
	target := path.Join(path.Dir(from), name)
	switch {
	case target == ".." || strings.HasPrefix(target, "../"):
		return "", UnknownOutsideTree
	case !fs.ValidPath(target) || !repo.godot.file(repo, target):
		return "", UnknownMissingConfig
	}
	return target, ""
}

// script reads one inline script with the JavaScript reader, as a file beside
// the page. A classic script resolves its import() against a base the page does
// not fix, so each one is unknown.
func (p *page) script(ctx context.Context, repo repositoryFS, s pageBody, resolver Resolver, out *result) {
	got := newResult(out.Path+".js", "javascript")
	got.into, got.base = out, s.line
	readTSJSScreened(ctx, repo, s.src, resolver, func(raw string) UnknownCode {
		if !s.module {
			return UnknownDynamicImport
		}
		// A built-in module name is not a remote address.
		if code := p.screen(raw); code != "" && !strings.HasPrefix(raw, "node:") {
			return code
		}
		if p.mapped && raw != "." && raw != ".." && !strings.HasPrefix(raw, "./") && !strings.HasPrefix(raw, "../") {
			return UnknownUnresolvedAlias
		}
		return ""
	}, &got)
	out.SuppliedResolver = out.SuppliedResolver || got.SuppliedResolver
}

func (p *page) html(src []byte, out *result) {
	gap := func(line int) {
		out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Line: line, DecidableBy: []DecidableBy{DecideToolchain}})
	}
	z := html.NewTokenizer(bytes.NewReader(src))
	line := 1
	var body *pageBody
	style := false
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			// The source is already in memory and bounded, so this is its end.
			return
		}
		raw := slices.Clone(z.Raw())
		start := line
		line += bytes.Count(raw, []byte("\n"))
		switch kind {
		case html.TextToken:
			switch {
			case body != nil:
				body.src, body.line = raw, start
				p.scripts = append(p.scripts, *body)
			case style:
				p.css(raw, start, out)
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			t := z.Token()
			attr := func(key string) (string, bool) {
				for _, a := range t.Attr {
					if a.Namespace == "" && a.Key == key {
						return strings.Trim(a.Val, " \t\r\n\f"), true
					}
				}
				return "", false
			}
			body, style = nil, t.Data == "style"
			switch t.Data {
			case "noscript":
				// Its content is markup to a browser that runs no script.
				z.NextIsNotRawText()
			case "base":
				if _, ok := attr("href"); ok {
					p.based = true
					gap(start)
				}
			case "link":
				rel, _ := attr("rel")
				loads := slices.ContainsFunc(strings.Fields(strings.ToLower(rel)), func(v string) bool {
					return v == "stylesheet" || v == "modulepreload"
				})
				if href, ok := attr("href"); ok && loads {
					p.sites = append(p.sites, pageSite{href, start})
				}
			case "script":
				typ, _ := attr("type")
				typ = strings.ToLower(typ)
				if typ == "importmap" {
					p.mapped = true
					gap(start)
				}
				if at, ok := attr("src"); ok {
					p.sites = append(p.sites, pageSite{at, start})
					continue
				}
				switch typ {
				case "module":
					body = &pageBody{module: true}
				case "", "text/javascript", "application/javascript":
					body = &pageBody{}
				}
			}
		default:
			body, style = nil, false
		}
	}
}

// css collects the @import addresses of a sheet. Comments and other strings
// hold no import. A url() of a font or an image is not read, so a sheet that
// has one is not complete.
func (p *page) css(src []byte, line int, out *result) {
	i, asset := 0, false
	at := func(n int) int { return line + bytes.Count(src[:n], []byte("\n")) }
	has := func(word string) bool {
		return len(src)-i >= len(word) && strings.EqualFold(string(src[i:i+len(word)]), word)
	}
	// comment and blank move past what separates two tokens.
	comment := func() bool {
		if !has("/*") {
			return false
		}
		if end := bytes.Index(src[i+2:], []byte("*/")); end >= 0 {
			i += end + 4
		} else {
			i = len(src)
		}
		return true
	}
	blank := func() {
		for i < len(src) {
			if strings.IndexByte(" \t\r\n\f", src[i]) >= 0 {
				i++
			} else if !comment() {
				return
			}
		}
	}
	quoted := func() (string, bool) {
		quote := src[i]
		from := i + 1
		for i = from; i < len(src) && src[i] != '\n'; i++ {
			switch src[i] {
			case '\\':
				i++
			case quote:
				i++
				return string(src[from : i-1]), true
			}
		}
		return "", false
	}
	isQuote := func() bool { return i < len(src) && (src[i] == '"' || src[i] == '\'') }
	// address reads "x" or url(x) after @import.
	address := func() (string, bool) {
		if isQuote() {
			return quoted()
		}
		if !has("url(") {
			return "", false
		}
		i += 4
		blank()
		if isQuote() {
			s, ok := quoted()
			blank()
			if !ok || !has(")") {
				return "", false
			}
			i++
			return s, true
		}
		end := bytes.IndexByte(src[i:], ')')
		if end < 0 {
			return "", false
		}
		s := strings.TrimSpace(string(src[i : i+end]))
		i += end + 1
		return s, true
	}
	for i < len(src) {
		switch {
		case comment():
		case isQuote():
			quoted()
		case src[i] == '\\':
			i += 2
		case has("@import"):
			start := i
			i += len("@import")
			blank()
			if s, ok := address(); ok {
				p.sites = append(p.sites, pageSite{s, at(start)})
			} else {
				out.addUnknown(Unknown{Code: UnknownParseError, Line: at(start), DecidableBy: []DecidableBy{DecideToolchain}})
			}
		case has("url("):
			if !asset {
				asset = true
				out.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Line: at(i), DecidableBy: []DecidableBy{DecideToolchain}})
			}
			i += 4
			blank()
			// An unquoted address may hold what looks like a comment.
			if !isQuote() {
				if end := bytes.IndexByte(src[i:], ')'); end >= 0 {
					i += end + 1
				}
			}
		default:
			i++
		}
	}
}
