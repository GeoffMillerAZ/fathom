package export

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// importScope replaces the inventory scope once imports were read.
const importScope = "written inventory inputs in Dockerfile, Compose, Kubernetes, GitHub Actions, Terraform and Helm, " +
	"and language packages that source files import directly. No transitive package is listed."

// Import is one external import as a source file wrote it. Exactly one of URL, its package URL, and Withheld,
// the reason it has none, is set. An implied import was written by no line.
type Import struct {
	Path     string
	Line     int
	URL      string
	Withheld string
	Implied  bool
}

// AddImportEvidence adds one component per package URL without its subpath, with the sites that import it. An
// import without a URL is counted by reason and makes the composition incomplete. An implied import is only
// counted. It states no judgement about any package.
func AddImportEvidence(bom *BOM, imports []Import) {
	sites := map[string][]BOMOccurrence{}
	withheld := map[string]int{}
	implied := 0
	for _, item := range imports {
		if item.Implied || item.Line <= 0 {
			implied++
			continue
		}
		key, _, _ := strings.Cut(item.URL, "#")
		reason := item.Withheld
		switch {
		case SafePath(item.Path) == "" || sbomSecretLiteral.MatchString(key):
			reason = "credential-shaped-evidence"
		case key == "" && reason == "":
			reason = "package-url-missing"
		}
		if reason != "" {
			withheld[reason]++
			continue
		}
		sites[key] = append(sites[key], BOMOccurrence{item.Path, item.Line})
	}

	// The provenance property stays last.
	var provenance []BOMProperty
	properties := bom.Metadata.Properties[:0]
	for _, p := range bom.Metadata.Properties {
		switch p.Name {
		case "fathom:provenance":
			provenance = append(provenance, p)
			continue
		case "fathom:scope":
			p.Value = importScope
		}
		properties = append(properties, p)
	}
	for _, reason := range slices.Sorted(maps.Keys(withheld)) {
		data, _ := json.Marshal(struct {
			Reason string `json:"reason"`
			Count  int    `json:"count"`
		}{reason, withheld[reason]})
		properties = append(properties, BOMProperty{"fathom:import-withheld", string(data)})
		bom.Compositions[0].Aggregate = "incomplete"
	}
	properties = append(properties, BOMProperty{"fathom:implied-import-count", strconv.Itoa(implied)})
	slices.SortFunc(properties, func(a, b BOMProperty) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Value, b.Value))
	})
	bom.Metadata.Properties = append(properties, provenance...)

	for key, occurrences := range sites {
		bom.Components = append(bom.Components, packageComponent(key, occurrences))
	}
	sortComponents(bom.Components)
}

func packageComponent(key string, occurrences []BOMOccurrence) BOMComponent {
	slices.SortFunc(occurrences, func(a, b BOMOccurrence) int {
		return cmp.Or(cmp.Compare(a.Location, b.Location), cmp.Compare(a.Line, b.Line))
	})
	occurrences = slices.Compact(occurrences)
	_, rest, _ := strings.Cut(key, "/")
	name, version, _ := strings.Cut(rest, "@")
	name, _ = url.PathUnescape(name)
	version, _ = url.PathUnescape(version)
	group := ""
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		group, name = name[:i], name[i+1:]
	}
	return BOMComponent{
		Type: "library", BOMRef: fmt.Sprintf("fathom:package:%x", sha256.Sum256([]byte(key))),
		Group: group, Name: name, Version: version, PURL: key,
		Evidence: BOMEvidence{Occurrences: occurrences},
		Properties: []BOMProperty{
			{"fathom:source-kind", "package-import"}, {"fathom:input-sites", strconv.Itoa(len(occurrences))},
		},
	}
}
