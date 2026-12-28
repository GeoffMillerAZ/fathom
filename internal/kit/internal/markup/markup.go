// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package markup writes HTML in which every value is escaped unless it is marked
// as safe, so forgetting to escape is not possible by omission.
package markup

import (
	"fmt"
	"html"
	"net/url"
	"reflect"
	"regexp"
	"strings"
)

// Raw is markup that is already safe.
type Raw string

// Page collects markup.
type Page struct{ strings.Builder }

// F writes a formatted piece. Only Raw, numbers and booleans go in as they are. Everything
// else is text and is escaped, whatever its type is.
func (p *Page) F(format string, args ...any) {
	for i, a := range args {
		switch v := a.(type) {
		case Raw:
			args[i] = string(v)
		case fmt.Stringer:
			args[i] = html.EscapeString(v.String())
		default:
			if kind := reflect.ValueOf(a).Kind(); kind < reflect.Bool || kind > reflect.Float64 {
				args[i] = html.EscapeString(fmt.Sprint(a))
			}
		}
	}
	fmt.Fprintf(p, format, args...)
}

// Escape escapes text for an element or a quoted attribute.
func Escape(s string) string { return html.EscapeString(s) }

var unit = regexp.MustCompile(`(\d) (ns|µs|ms|s|min|h|d|[kKMGT]i?B|B)\b`)

// Units keeps a number and its unit on one line, for a heading that a narrow page breaks.
func Units(s string) string { return unit.ReplaceAllString(s, "$1\u00a0$2") }

// literal is text that stands in the source. A constant becomes one by itself and a string does not, so
// words that somebody typed cannot go into a page by way of When. They do not compile there.
type literal string

// When returns markup that stands in the source if ok, and nothing otherwise.
func When(ok bool, s literal) Raw {
	if ok {
		return Raw(s)
	}
	return ""
}

// If returns markup that somebody made if ok, and nothing otherwise.
func If(ok bool, s Raw) Raw {
	if ok {
		return s
	}
	return ""
}

// Words returns text if ok, escaped, and nothing otherwise.
func Words(ok bool, s string) Raw { return If(ok, Raw(Escape(s))) }

// Made writes a piece of markup as Page.F does.
func Made(format string, args ...any) Raw {
	var p Page
	p.F(format, args...)
	return Raw(p.String())
}

// Href allows relative, http, https and mailto links from data.
func Href(s string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || s == "" || strings.HasPrefix(s, "//") || strings.ContainsAny(s, "\\\n\r\t") {
		return "", false
	}
	switch strings.ToLower(u.Scheme) {
	case "", "http", "https", "mailto":
		return u.String(), true
	}
	return "", false
}

// Below is Href for a page of an app that lives below base, such as "/ledger". An
// address that starts with a slash is one of the app's own, so it is put below base.
func Below(base, s string) (string, bool) {
	href, ok := Href(s)
	if ok && strings.HasPrefix(href, "/") {
		href = base + href
	}
	return href, ok
}

// Plural picks a word for a count.
func Plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// Count writes a whole number with thousands separators.
func Count(n int) string {
	s := fmt.Sprint(n)
	first := 0
	if n < 0 {
		first = 1
	}
	for i := len(s) - 3; i > first; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
