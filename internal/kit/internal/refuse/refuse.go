// Copied from app-kit. Return a fix with: slipstock back app-kit

// Package refuse tells a program that its address asks for something that does not exist.
package refuse

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/geoffmilleraz/fathom/internal/kit/collection"
)

type problem struct {
	Parameter string   `json:"parameter"`
	Message   string   `json:"message"`
	Allowed   []string `json:"allowed,omitempty"`
}

// Read is the address of a request, and what of it cannot be read. Request.URL.Query leaves that out
// without a word, so a filter with a slip in it would show everything.
func Read(r *http.Request) (url.Values, []collection.Problem) {
	asked, err := url.ParseQuery(r.URL.RawQuery)
	if err == nil {
		return asked, nil
	}
	return asked, []collection.Problem{{Param: "address", Message: "A part of the address cannot be read and is left out: " + err.Error() + "."}}
}

// Format refuses a download in a format that does not exist, and reports whether it did. A program would
// get a page in place of its records.
func Format(w http.ResponseWriter, param, format string) bool {
	if format == "" || format == "csv" || format == "json" {
		return false
	}
	Write(w, "", collection.Refuse(collection.Problem{Param: param, Message: fmt.Sprintf("There is no format %q. It can be csv or json.", format), Allowed: []string{"csv", "json"}}))
	return true
}

// Write answers 400 with what is wrong and what is allowed, as JSON or else as lines of text.
func Write(w http.ResponseWriter, format string, r *collection.Refusal) {
	kind := "text/plain; charset=utf-8"
	if format == "json" {
		kind = "application/json"
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusBadRequest)
	if format != "json" {
		_, _ = io.WriteString(w, r.Error()+"\n")
		return
	}
	out := struct {
		Error    string    `json:"error"`
		Problems []problem `json:"problems"`
	}{Error: r.Error()}
	for _, p := range r.Problems {
		out.Problems = append(out.Problems, problem{p.Param, p.Message, p.Allowed})
	}
	_ = json.NewEncoder(w).Encode(out) // the client went away, and there is nobody to tell
}
