package export

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
)

const cryptoScope = "calls of the packages in fathom:crypto-packages only. Other cryptography is not read. " +
	"No strength or quantum-safety verdict."

// CryptoRead is one read of the cryptography calls of a tree: the packages looked for, the call sites found
// and the paths the read did not cover.
type CryptoRead struct {
	Packages []string
	Sites    []CryptoSite
	Skipped  []CoverageStop
}

// CryptoSite is one call site. Line and Column start at 1. Class is literal, computed, withheld or unresolved.
// Algorithm is empty when the read could not name it, and KeySize is zero when no size was read.
type CryptoSite struct {
	Path      string
	Line      int
	Column    int
	Class     string
	Algorithm string
	KeySize   int
}

// BOMCryptoProperties describes a cryptographic asset.
type BOMCryptoProperties struct {
	AssetType string                  `json:"assetType"`
	Algorithm *BOMAlgorithmProperties `json:"algorithmProperties,omitempty"`
}

// BOMAlgorithmProperties holds what a call states about its algorithm: a written key size.
type BOMAlgorithmProperties struct {
	ParameterSetIdentifier string `json:"parameterSetIdentifier"`
}

type cryptoAsset struct {
	algorithm string
	size      int
}

type cryptoPlace struct {
	path         string
	line, column int
}

// AddCryptoComponents adds one cryptographic-asset component per algorithm and key size, with its call sites.
// A site whose algorithm or key size was not read is counted by reason, and it and every skipped path make the
// composition incomplete. It gives no strength or quantum-safety verdict.
func AddCryptoComponents(bom *BOM, read CryptoRead) {
	sites := map[cryptoAsset][]cryptoPlace{}
	unknown := map[string]int{}
	for _, site := range read.Sites {
		switch {
		case SafePath(site.Path) == "" || sbomSecretLiteral.MatchString(site.Algorithm):
			unknown["credential-shaped-evidence"]++
			continue
		case site.Algorithm == "":
			unknown["algorithm-"+site.Class]++
			continue
		case site.KeySize == 0 && site.Class != "literal":
			unknown["key-size-"+site.Class]++
		}
		asset := cryptoAsset{site.Algorithm, site.KeySize}
		sites[asset] = append(sites[asset], cryptoPlace{site.Path, site.Line, site.Column})
	}

	packages, _ := json.Marshal(append([]string{}, read.Packages...))
	added := []BOMProperty{{"fathom:crypto-packages", string(packages)}, {"fathom:crypto-scope", cryptoScope}}
	for _, reason := range slices.Sorted(maps.Keys(unknown)) {
		data, _ := json.Marshal(struct {
			Reason string `json:"reason"`
			Count  int    `json:"count"`
		}{reason, unknown[reason]})
		added = append(added, BOMProperty{"fathom:crypto-unknown", string(data)})
	}
	for _, stop := range read.Skipped {
		added = append(added, coverageStopProperty(CoverageStop{stop.Path, "crypto-" + stop.Reason, stop.Subtree}))
	}
	if len(unknown) > 0 || len(read.Skipped) > 0 {
		bom.Compositions[0].Aggregate = "incomplete"
	}
	addProperties(bom, added)

	for asset, places := range sites {
		bom.Components = append(bom.Components, cryptoComponent(asset, places))
	}
	sortComponents(bom.Components)
}

func cryptoComponent(asset cryptoAsset, places []cryptoPlace) BOMComponent {
	slices.SortFunc(places, func(a, b cryptoPlace) int {
		return cmp.Or(cmp.Compare(a.path, b.path), cmp.Compare(a.line, b.line), cmp.Compare(a.column, b.column))
	})
	places = slices.Compact(places)
	occurrences := make([]BOMOccurrence, len(places))
	for i, place := range places {
		occurrences[i] = BOMOccurrence{Location: place.path, Line: place.line, Offset: &places[i].column}
	}
	ref := "fathom:crypto:" + asset.algorithm
	crypto := &BOMCryptoProperties{AssetType: "algorithm"}
	if asset.size > 0 {
		size := strconv.Itoa(asset.size)
		ref += ":" + size
		crypto.Algorithm = &BOMAlgorithmProperties{ParameterSetIdentifier: size}
	}
	return BOMComponent{
		Type: "cryptographic-asset", BOMRef: ref, Name: asset.algorithm, Crypto: crypto,
		Evidence: BOMEvidence{Occurrences: occurrences},
		Properties: []BOMProperty{
			{"fathom:source-kind", "cryptography-call"}, {"fathom:input-sites", strconv.Itoa(len(occurrences))},
		},
	}
}
