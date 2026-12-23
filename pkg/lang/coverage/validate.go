package coverage

import (
	"cmp"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
)

// The kinds of value domain.
const (
	DomainSet    = "set"    // one of the listed words
	DomainClass  = "class"  // one of the listed classes of a value the reader does not repeat
	DomainRange  = "range"  // a decimal integer from Min to Max
	DomainSpan   = "span"   // text as written, at a line from 1
	DomainDigest = "digest" // algorithm:hex, or empty where no digest is written
)

// The absence meanings: what a key with no fact says.
const (
	// AbsentNotPresent says the source does not write it. That holds only where
	// the file's coverage record reads Vouched.
	AbsentNotPresent = "not_present"
	// AbsentNotRead says the reader may have passed over it, for the grounds cited.
	AbsentNotRead = "not_read"
	// AbsentWithheld says the reader may have held it back on purpose.
	AbsentWithheld = "withheld"
)

// masked is what a reader writes in place of a value under a credential key.
// Every domain admits it.
const masked = "***"

// Domain is what a key's value may be.
type Domain struct {
	Kind   string   `json:"kind"`
	Values []string `json:"values,omitempty"`
	Min    int      `json:"min,omitempty"`
	Max    int      `json:"max,omitempty"`
}

// Absence is what a missing key means. Grounds are may-hide codes of a Record.
type Absence struct {
	Meaning string `json:"meaning"`
	Grounds []Code `json:"grounds"`
}

func (d Domain) wellFormed() bool {
	switch d.Kind {
	case DomainSet, DomainClass:
		return len(d.Values) > 0 && slices.IsSorted(d.Values)
	case DomainRange:
		return d.Min <= d.Max
	case DomainSpan, DomainDigest:
		return true
	}
	return false
}

func (a Absence) wellFormed() bool {
	for _, c := range a.Grounds {
		if _, known := ceilings[c]; !known || c.Class() != MayHide {
			return false
		}
	}
	switch a.Meaning {
	case AbsentNotPresent, AbsentWithheld:
		return true
	case AbsentNotRead:
		return len(a.Grounds) > 0
	}
	return false
}

var digestValue = regexp.MustCompile(`\A[a-zA-Z][a-zA-Z0-9]*(?:[+._-][a-zA-Z][a-zA-Z0-9]*)*:[a-f0-9]{32,}\z`)

func (d Domain) admits(value string, line int) bool {
	if value == masked {
		return true
	}
	switch d.Kind {
	case DomainSet, DomainClass:
		return slices.Contains(d.Values, value)
	case DomainRange:
		n, err := strconv.Atoi(value)
		return err == nil && strconv.Itoa(n) == value && n >= d.Min && n <= d.Max
	case DomainDigest:
		return value == "" || digestValue.MatchString(value)
	}
	return line > 0
}

// Violation is the position of a fact the catalog does not admit. It holds no value.
type Violation struct {
	Path    string `json:"path"`
	Dialect string `json:"dialect"`
	Surface string `json:"surface"`
	Key     string `json:"key"`
	Line    int    `json:"line"`
	// Reason is "unlisted-key" or "outside-" and the domain kind.
	Reason string `json:"reason"`
}

// Unchecked names a file whose facts were not all there to check, and why:
// error, skipped, incomplete or dialect-not-cataloged.
type Unchecked struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Validation is the result of ValidateFacts, sorted.
type Validation struct {
	SchemaVersion int    `json:"schema_version"`
	CatalogDigest string `json:"catalog_digest"`
	// Checked counts the facts and resource attributes held to the catalog.
	Checked    int         `json:"checked"`
	Violations []Violation `json:"violations"`
	Unchecked  []Unchecked `json:"unchecked"`
}

type storedFacts struct {
	SchemaVersion int `json:"schema_version"`
	Files         *[]struct {
		Path       string `json:"path"`
		Dialect    string `json:"dialect"`
		Error      string `json:"error"`
		Skipped    string `json:"skipped"`
		Incomplete bool   `json:"incomplete"`
		Facts      []struct {
			Key   string          `json:"key"`
			Value json.RawMessage `json:"value"`
			Line  int             `json:"line"`
		} `json:"facts"`
	} `json:"files"`
	// Skipped names what the tree read passed over, some of it in no other list.
	Skipped []struct {
		Path   string `json:"path"`
		Reason string `json:"reason"`
	} `json:"skipped"`
	Resources []struct {
		Path   string `json:"path"`
		Error  string `json:"error"`
		Result *struct {
			SyntaxErrors int               `json:"syntax_errors"`
			Dropped      []json.RawMessage `json:"dropped"`
			Evidence     struct {
				Unread []string `json:"unread"`
			} `json:"evidence"`
			Resources []struct {
				Tool  string `json:"tool"`
				Attrs []struct {
					Path string `json:"path"`
					Span struct {
						StartLine int `json:"start_line"`
					} `json:"span"`
				} `json:"attrs"`
			} `json:"resources"`
		} `json:"result"`
	} `json:"resources"`
}

// ValidateFacts holds a stored facts output, the JSON of fathom-lang facts, to
// the catalog's keys and value domains. A resource attribute is held to its key
// only, since its template is open. An error means data is no facts output.
func ValidateFacts(data []byte) (*Validation, error) {
	catalog, err := LoadFactCatalog()
	if err != nil {
		return nil, err
	}
	var doc storedFacts
	if err := json.Unmarshal(data, &doc); err != nil {
		// The decoder's text may quote the input, so it is not passed on.
		return nil, errors.New("coverage: not a facts output: malformed JSON")
	}
	if doc.SchemaVersion != 1 || doc.Files == nil {
		return nil, errors.New("coverage: not a facts output: needs schema_version 1 and files")
	}
	out := &Validation{SchemaVersion: 1, CatalogDigest: catalog.Digest, Violations: []Violation{}, Unchecked: []Unchecked{}}
	cataloged := map[string]bool{}
	for _, entry := range catalog.Keys {
		for _, dialect := range entry.Dialects {
			cataloged[dialect] = true
		}
	}
	gap := func(path, reason string) { out.Unchecked = append(out.Unchecked, Unchecked{path, reason}) }
	for _, file := range *doc.Files {
		switch {
		case file.Error != "":
			gap(file.Path, "error")
		case file.Skipped != "":
			gap(file.Path, "skipped")
		case file.Incomplete:
			gap(file.Path, "incomplete")
		}
		if len(file.Facts) > 0 && !cataloged[file.Dialect] {
			gap(file.Path, "dialect-not-cataloged")
			continue
		}
		for _, f := range file.Facts {
			out.Checked++
			entry, ok := catalog.Lookup(SurfaceFact, file.Dialect, f.Key)
			reason := "unlisted-key"
			if ok {
				var value string
				if json.Unmarshal(f.Value, &value) == nil && entry.Domain.admits(value, f.Line) {
					continue
				}
				reason = "outside-" + entry.Domain.Kind
			}
			out.Violations = append(out.Violations, Violation{file.Path, file.Dialect, SurfaceFact, f.Key, f.Line, reason})
		}
	}
	for _, skip := range doc.Skipped {
		// Version control metadata is never part of the tree being read.
		if skip.Reason != "vcs-metadata" {
			gap(skip.Path, "skipped")
		}
	}
	for _, file := range doc.Resources {
		if file.Error != "" || file.Result == nil {
			gap(file.Path, "error")
			continue
		}
		if file.Result.SyntaxErrors > 0 || len(file.Result.Dropped) > 0 || len(file.Result.Evidence.Unread) > 0 {
			gap(file.Path, "incomplete")
		}
		for _, r := range file.Result.Resources {
			dialect := r.Tool
			if dialect == "pulumi" {
				dialect = "pulumi-yaml"
			}
			for _, a := range r.Attrs {
				// The one attribute with no path stands for properties not walked.
				if a.Path == "" {
					gap(file.Path, "incomplete")
					continue
				}
				out.Checked++
				if _, ok := catalog.Lookup(SurfaceResourceAttribute, dialect, a.Path); !ok {
					out.Violations = append(out.Violations,
						Violation{file.Path, dialect, SurfaceResourceAttribute, a.Path, a.Span.StartLine, "unlisted-key"})
				}
			}
		}
	}
	slices.SortFunc(out.Violations, func(a, b Violation) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Surface, b.Surface),
			cmp.Compare(a.Key, b.Key), cmp.Compare(a.Reason, b.Reason))
	})
	slices.SortFunc(out.Unchecked, func(a, b Unchecked) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	out.Unchecked = slices.Compact(out.Unchecked)
	return out, nil
}
