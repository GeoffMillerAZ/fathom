package cuelang

import (
	"path"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/cue/ast"
	"cuelang.org/go/cue/cuecontext"
	"cuelang.org/go/cue/parser"

	"github.com/geoffmilleraz/fathom/internal/langlink"
)

// Embeds is cueEmbeds for the family registry.
func Embeds(name string, src []byte) ([]langlink.Embed, string) { return cueEmbeds(name, src) }

// cueEmbeds lists the @embed attributes of one CUE file, when @extern(embed) is
// written before its package clause. Without it cue reads none of them.
func cueEmbeds(name string, src []byte) (out []langlink.Embed, reason string) {
	const unreadable = "unreadable"
	defer func() {
		if recover() != nil {
			out, reason = nil, unreadable
		}
	}()
	f, refused, err := parseCUE(name, src, parser.ParseComments)
	if refused != "" || err != nil || f == nil {
		return nil, unreadable
	}
	if !externEmbed(f) {
		return nil, ""
	}
	ctx := cuecontext.New()
	ast.Walk(f, func(node ast.Node) bool {
		if a, ok := node.(*ast.Attribute); ok {
			if key, body := a.Split(); key == "embed" && body != "" {
				e := embedArgs(ctx, a.Text)
				e.Line = a.Pos().Line()
				out = append(out, e)
			}
		}
		return true
	}, nil)
	return out, ""
}

// externEmbed reports whether f opts in to embedding before its package clause.
func externEmbed(f *ast.File) bool {
	opted := false
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.Package:
			return opted
		case *ast.Attribute:
			key, body := d.Split()
			opted = opted || key == "extern" && strings.Trim(body, `" `) == "embed"
		}
	}
	return false
}

// embedArgs reads the arguments of one attribute with cue's own splitting. A
// form cue rejects or silently ignores is Unread.
func embedArgs(ctx *cue.Context, text string) langlink.Embed {
	unread := langlink.Embed{Unread: true}
	attr := ctx.CompileString("x: _ " + text).LookupPath(cue.ParsePath("x")).Attribute("embed")
	if attr.Err() != nil {
		return unread
	}
	var e langlink.Embed
	var seen []string
	typ := ""
	for i := range attr.NumArgs() {
		key, value := attr.Arg(i)
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key == "" && value == "" {
			continue
		}
		if slices.Contains(seen, key) {
			return unread
		}
		seen = append(seen, key)
		switch {
		case key == "file":
			e.File = value
		case key == "glob":
			e.Glob = value
		case key == "type":
			typ = value
		case key == "allowEmptyGlob" && value == "":
			e.AllowEmpty = true
		default:
			return unread
		}
	}
	// A glob that leaves the extension open needs a type.
	ext := path.Ext(path.Base(e.Glob))
	if (e.File == "") == (e.Glob == "") || e.AllowEmpty && e.Glob == "" ||
		e.Glob != "" && typ == "" && (ext == "" || strings.ContainsAny(ext, `*?[\`)) {
		return unread
	}
	return e
}
