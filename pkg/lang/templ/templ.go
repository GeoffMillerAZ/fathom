package templ

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"html"
	"strconv"
	"strings"

	templparser "github.com/a-h/templ/parser/v2"

	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

func init() { view.RegisterTemplReader(reader{}) }

type reader struct{}

// ReadTempl lists the elements, style and script templates and css components
// of src. A file that the parser rejects is an error.
func (reader) ReadTempl(src []byte) (tags []view.TemplTag, err error) {
	defer func() {
		if recover() != nil {
			tags, err = nil, errors.New("templ: the parser failed")
		}
	}()
	file, err := templparser.ParseString(string(src))
	if err != nil {
		return nil, errors.New("templ: the parser rejects the file")
	}
	w := walker{src: src}
	for _, node := range file.Nodes {
		switch n := node.(type) {
		case *templparser.HTMLTemplate:
			w.nodes(n.Children)
		case *templparser.CSSTemplate:
			w.css(n)
		case *templparser.ScriptTemplate:
			body := []byte(n.Value)
			w.tags = append(w.tags, view.TemplTag{Tag: "script", Line: line(n.Range), Body: body, BodyLine: w.lineOf(n.Range, body)})
		}
	}
	return w.tags, nil
}

type walker struct {
	src  []byte
	tags []view.TemplTag
}

func line(r templparser.Range) int { return int(r.From.Line) + 1 }

// lineOf is the line that body starts on, at or after the start of r.
func (w *walker) lineOf(r templparser.Range, body []byte) int {
	from := min(int(r.From.Index), len(w.src))
	at := bytes.Index(w.src[from:], body)
	if at < 0 {
		return line(r)
	}
	return 1 + bytes.Count(w.src[:from+at], []byte{'\n'})
}

func (w *walker) nodes(nodes []templparser.Node) {
	for _, node := range nodes {
		switch n := node.(type) {
		case *templparser.Element:
			w.tags = append(w.tags, view.TemplTag{Tag: strings.ToLower(n.Name), Line: line(n.Range), Attrs: attributes(n.Attributes)})
		case *templparser.RawElement:
			body := []byte(n.Contents)
			w.tags = append(w.tags, view.TemplTag{Tag: strings.ToLower(n.Name), Line: line(n.Range), Attrs: attributes(n.Attributes),
				Body: body, BodyLine: w.lineOf(n.Range, body)})
		case *templparser.ScriptElement:
			w.script(n)
		case *templparser.CallTemplateExpression:
			w.raw(n.Expression, n.Range)
		case *templparser.TemplElementExpression:
			w.raw(n.Expression, n.Range)
		}
		if parent, ok := node.(templparser.CompositeNode); ok {
			w.nodes(parent.ChildNodes())
		}
	}
}

// raw marks templ.Raw, which writes markup that the file does not spell.
func (w *walker) raw(e templparser.Expression, r templparser.Range) {
	if strings.HasPrefix(e.Value, "templ.Raw(") {
		w.tags = append(w.tags, view.TemplTag{Line: line(r), Attrs: unnamed()})
	}
}

func (w *walker) script(n *templparser.ScriptElement) {
	tag := view.TemplTag{Tag: "script", Line: line(n.Range), Attrs: attributes(n.Attributes), BodyLine: line(n.Range)}
	for _, part := range n.Contents {
		switch {
		case part.Value != nil:
			if tag.Body == nil {
				tag.BodyLine = w.lineOf(n.Range, []byte(*part.Value))
			}
			tag.Body = append(tag.Body, *part.Value...)
		case part.GoCode != nil:
			tag.Body = append(tag.Body, view.BuiltName...)
		}
	}
	w.tags = append(w.tags, tag)
}

// css reads a css component as a style rule. Its class name is generated, so
// the rule has none. It may still define and use custom properties, and a
// property value that is an expression is a built style.
func (w *walker) css(n *templparser.CSSTemplate) {
	body := "a{\n"
	var attrs []view.TemplAttr
	for _, property := range n.Properties {
		switch p := property.(type) {
		case *templparser.ConstantCSSProperty:
			body += p.Name + ":" + p.Value + ";\n"
		case *templparser.ExpressionCSSProperty:
			// The expression may spell any var(), so it is not read as known.
			attrs = []view.TemplAttr{{Name: "style", Value: view.BuiltName}}
		}
	}
	w.tags = append(w.tags, view.TemplTag{Tag: "style", Line: line(n.Range), Attrs: attrs, Body: []byte(body + "}"), BodyLine: line(n.Range)})
}

// unnamed is what may be a class or a style.
func unnamed() []view.TemplAttr {
	return []view.TemplAttr{{Name: "class", Value: view.BuiltName}, {Name: "style", Value: view.BuiltName}}
}

func attributes(list []templparser.Attribute) []view.TemplAttr {
	var out []view.TemplAttr
	add := func(name, value string) { out = append(out, view.TemplAttr{Name: strings.ToLower(name), Value: value}) }
	named := func(key templparser.AttributeKey, value string) {
		if k, ok := key.(templparser.ConstantAttributeKey); ok {
			add(k.Name, value)
		} else {
			out = append(out, unnamed()...)
		}
	}
	for _, attribute := range list {
		switch a := attribute.(type) {
		case *templparser.ConstantAttribute:
			named(a.Key, html.UnescapeString(a.Value))
		case *templparser.BoolConstantAttribute:
			named(a.Key, "")
		case *templparser.BoolExpressionAttribute:
			named(a.Key, "")
		case *templparser.ExpressionAttribute:
			value := view.BuiltName
			if k, ok := a.Key.(templparser.ConstantAttributeKey); ok {
				switch strings.ToLower(k.Name) {
				case "class":
					value = classList(a.Expression.Value)
				case "style":
					if text, ok := literal(a.Expression.Value); ok {
						value = text
					}
				}
			}
			named(a.Key, value)
		case *templparser.ConditionalAttribute:
			out = append(out, attributes(a.Then)...)
			out = append(out, attributes(a.Else)...)
		case *templparser.SpreadAttributes:
			out = append(out, unnamed()...)
		}
	}
	return out
}

// classList is the classes that a class expression spells, with BuiltName for
// each value that is neither a string literal nor templ.KV of one.
func classList(expression string) string {
	parsed, err := parser.ParseExpr("[]any{" + strings.TrimRight(strings.TrimSpace(expression), ",") + "}")
	list, ok := parsed.(*ast.CompositeLit)
	if err != nil || !ok {
		return view.BuiltName
	}
	var words []string
	for _, value := range list.Elts {
		if call, ok := value.(*ast.CallExpr); ok && len(call.Args) == 2 {
			if f, ok := call.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "KV" {
				if pkg, ok := f.X.(*ast.Ident); ok && pkg.Name == "templ" {
					value = call.Args[0]
				}
			}
		}
		word := view.BuiltName
		if lit, ok := value.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			if text, err := strconv.Unquote(lit.Value); err == nil {
				word = text
			}
		}
		words = append(words, word)
	}
	return strings.Join(words, " ")
}

// literal is the value of an expression that is one string literal.
func literal(expression string) (string, bool) {
	text, err := strconv.Unquote(strings.TrimSpace(expression))
	return text, err == nil
}
