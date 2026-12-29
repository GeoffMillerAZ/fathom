// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package piece is how a page asks for what another address of the app answers, without the page around it. It
// is the request that a reader would make, with one more header, so it has the same rights, filters and limits.
package piece

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// Header has the name of the place that asks.
const Header = "Ak-Piece"

// Card is the header with which a page asks what a link leads to, in a few words. It has the part of the address
// behind the "#", with that sign. The answer has the header too.
const Card = "Ak-Card"

var name = regexp.MustCompile(`^[a-z][a-z0-9-]{0,39}$`)

// Named reports whether a place can have this name.
func Named(s string) bool { return name.MatchString(s) }

// Of is the name of the place that asks, or "" when somebody opens the page itself. Every ID in a piece
// begins with it, because one page can show the same list twice.
func Of(r *http.Request) string {
	if s := r.Header.Get(Header); Named(s) {
		return s
	}
	return ""
}

// Page is a header with the address of the page around a piece.
const Page = "Ak-Piece-Page"

// On is where the piece stands, so that somebody who leaves it for a page of its own can come back. It is "" when
// nobody said so.
func On(r *http.Request) string {
	place := Of(r)
	if place == "" {
		return ""
	}
	at := r.Header.Get(Page)
	if from, err := url.Parse(r.Referer()); at == "" && err == nil && from.Host == r.Host { // the script of the page asks again
		at = from.RequestURI()
	}
	if at = Local(at); at == "" {
		return ""
	}
	return at + "#" + place
}

// Local is an address of this site as it is, and "" for every other one.
func Local(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || !strings.HasPrefix(address, "/") || strings.HasPrefix(address, "//") || strings.Contains(address, `\`) ||
		strings.ContainsFunc(address, unicode.IsControl) || len(address) > 2000 {
		return ""
	}
	return address
}

// ID puts the name of the place, if there is one, before an ID.
func ID(place, id string) string {
	if place == "" {
		return id
	}
	return place + "-" + id
}
