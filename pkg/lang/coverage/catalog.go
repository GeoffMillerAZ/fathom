// Package coverage is provisional: it holds the coverage record with its algebra, and the catalog of the fact keys
// fathom's language readers write.
//
// A Record says how far an analysis stands behind the absence of a fact. MeetCoverage is its only composition. A
// code this package does not recognize reads as the weakest: may-hide and Unvouched.
//
// Each key has a value domain and an absence meaning. ValidateFacts holds a
// stored facts output to the domains.
//
// A template is a key with its variable segments named. "[]" after a segment is
// a list index (kustomize.resources[].path covers kustomize.resources.0.path).
// "{name...}" is a written name, which may itself hold dots. The keys readers
// emit are unchanged. The catalog says nothing about a custom dialect pack.
package coverage

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	// SurfaceFact marks the key of a fact an extract result carries.
	SurfaceFact = "fact"
	// SurfaceResourceAttribute marks an attribute path of a resource read. Its
	// names come from the provider and the author, so its template is open.
	SurfaceResourceAttribute = "resource_attribute"

	// TierProvisional marks a key whose spelling may change in a minor release.
	TierProvisional = "provisional"
)

//go:embed catalog.json
var catalogData []byte

// FactKey is one family of keys.
type FactKey struct {
	Template string   `json:"template"`
	Surface  string   `json:"surface"`
	Dialects []string `json:"dialects"`
	Tier     string   `json:"tier"`
	Domain   Domain   `json:"domain"`
	Absent   Absence  `json:"absent"`
}

// FactCatalog is the catalog, sorted by surface then template.
type FactCatalog struct {
	SchemaVersion int `json:"schema_version"`
	// Digest is "sha256:" and the hex SHA-256 of the compact JSON of Keys.
	Digest string    `json:"digest"`
	Keys   []FactKey `json:"keys"`

	patterns []*regexp.Regexp
}

// LoadFactCatalog reads the embedded catalog.
func LoadFactCatalog() (*FactCatalog, error) { return parseCatalog(catalogData) }

// Lookup returns the entry whose template covers key on a surface for a
// dialect, the longest template where several do. False means the catalog
// does not list the key.
func (c *FactCatalog) Lookup(surface, dialect, key string) (FactKey, bool) {
	var best FactKey
	for i, entry := range c.Keys {
		if len(entry.Template) > len(best.Template) && entry.Surface == surface &&
			slices.Contains(entry.Dialects, dialect) && c.patterns[i].MatchString(key) {
			best = entry
		}
	}
	return best, best.Template != ""
}

var placeholder = regexp.MustCompile(`\[\]|\{[a-z_]+(\.\.\.)?\}`)

// templatePattern turns a template into the expression its instance keys match.
func templatePattern(template string) (*regexp.Regexp, error) {
	var expr strings.Builder
	expr.WriteString(`\A`)
	last := 0
	for _, at := range placeholder.FindAllStringIndex(template, -1) {
		expr.WriteString(regexp.QuoteMeta(template[last:at[0]]))
		switch token := template[at[0]:at[1]]; {
		case token == "[]":
			expr.WriteString(`\.[0-9]+`)
		case strings.HasSuffix(token, "...}"):
			expr.WriteString(`(?s:.+)`)
		default:
			expr.WriteString(`[^.]+`)
		}
		last = at[1]
	}
	if rest := placeholder.ReplaceAllString(template, ""); template == "" || strings.ContainsAny(rest, "{}") {
		return nil, fmt.Errorf("coverage: malformed template %q", template)
	}
	expr.WriteString(regexp.QuoteMeta(template[last:]) + `\z`)
	return regexp.Compile(expr.String())
}

func compareKeys(a, b FactKey) int {
	return cmp.Or(cmp.Compare(a.Surface, b.Surface), cmp.Compare(a.Template, b.Template))
}

func parseCatalog(data []byte) (*FactCatalog, error) {
	var c FactCatalog
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&c); err != nil {
		return nil, fmt.Errorf("coverage: catalog: %w", err)
	}
	slices.SortFunc(c.Keys, compareKeys)
	for i, entry := range c.Keys {
		switch {
		case entry.Surface != SurfaceFact && entry.Surface != SurfaceResourceAttribute:
			return nil, fmt.Errorf("coverage: %q: unknown surface", entry.Template)
		case entry.Tier != TierProvisional:
			return nil, fmt.Errorf("coverage: %q: unknown tier", entry.Template)
		case len(entry.Dialects) == 0 || !slices.IsSorted(entry.Dialects):
			return nil, fmt.Errorf("coverage: %q: dialects must be listed in order", entry.Template)
		case i > 0 && compareKeys(c.Keys[i-1], entry) == 0:
			return nil, fmt.Errorf("coverage: %q: listed twice", entry.Template)
		case !entry.Domain.wellFormed():
			return nil, fmt.Errorf("coverage: %q: malformed domain", entry.Template)
		case !entry.Absent.wellFormed():
			return nil, fmt.Errorf("coverage: %q: malformed absence", entry.Template)
		}
		pattern, err := templatePattern(entry.Template)
		if err != nil {
			return nil, err
		}
		c.patterns = append(c.patterns, pattern)
	}
	body, err := json.Marshal(c.Keys)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	c.Digest = "sha256:" + hex.EncodeToString(sum[:])
	return &c, nil
}
