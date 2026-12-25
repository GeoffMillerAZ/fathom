package export

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// cycloneDXSchema names the CycloneDX 1.6 schema. It names the document and is never fetched.
const cycloneDXSchema = "http://cyclonedx.org/schema/bom-1.6.schema.json"

// BOM is a CycloneDX 1.6 document.
type BOM struct {
	Schema       string           `json:"$schema"`
	BomFormat    string           `json:"bomFormat"`
	SpecVersion  string           `json:"specVersion"`
	Version      int              `json:"version"`
	Metadata     BOMMetadata      `json:"metadata"`
	Components   []BOMComponent   `json:"components"`
	Compositions []BOMComposition `json:"compositions"`
}

// BOMComposition states whether the components are the complete inventory.
type BOMComposition struct {
	Aggregate string `json:"aggregate"`
}

// BOMMetadata carries the scope and the coverage facts as properties.
type BOMMetadata struct {
	Properties []BOMProperty `json:"properties"`
}

// BOMComponent is one declared external input, grouped by identity.
type BOMComponent struct {
	Type     string      `json:"type"`
	BOMRef   string      `json:"bom-ref"`
	Group    string      `json:"group,omitempty"`
	Name     string      `json:"name"`
	Version  string      `json:"version,omitempty"`
	PURL     string      `json:"purl,omitempty"`
	Hashes   []BOMHash   `json:"hashes,omitempty"`
	Evidence BOMEvidence `json:"evidence"`
	// Crypto is set on a cryptographic-asset component only.
	Crypto     *BOMCryptoProperties `json:"cryptoProperties,omitempty"`
	Properties []BOMProperty        `json:"properties"`
}

// BOMHash is a content hash of a component.
type BOMHash struct {
	Alg     string `json:"alg"`
	Content string `json:"content"`
}

// BOMEvidence lists the written places a component occurs.
type BOMEvidence struct {
	Occurrences []BOMOccurrence `json:"occurrences"`
}

// BOMOccurrence is one written place: a path and a line. A call site also has its column as Offset.
type BOMOccurrence struct {
	Location string `json:"location"`
	Line     int    `json:"line"`
	Offset   *int   `json:"offset,omitempty"`
}

// BOMProperty is a name and value pair in the fathom namespace.
type BOMProperty struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Input is what WriteCycloneDX documents: the written inventory and the coverage stops of one tree read.
type Input struct {
	Inventory []InventoryEntry
	// Stops are the paths the read did not cover. Callers drop duplicates: the writer does not merge them.
	Stops []CoverageStop
	// Imports are the external imports of the source files. Nil means imports were not read, and the document
	// then covers the inventory only.
	Imports []Import
	// Crypto is the cryptography read. Nil means it was not asked for.
	Crypto *CryptoRead
	// Provenance is the provenance header as JSON. Empty writes no fathom:provenance property.
	Provenance string
}

// InventoryEntry is one declared external input. An empty Reference means the reference was withheld. Kind is
// one of image, github-actions-use, terraform-module, terraform-provider or helm-chart.
type InventoryEntry struct {
	Kind       string
	Reference  string
	PinClass   string
	ValueClass string
	Registry   string
	Repository string
	Constraint string
	Source     InputSite
}

// InputSite is the written place of one input occurrence. Its JSON form is the fathom:source-site property.
type InputSite struct {
	Path   string `json:"path"`
	Entity string `json:"entity"`
	Fact   string `json:"fact"`
	Line   int    `json:"line"`
}

// CoverageStop is a path or subtree the tree read did not cover, with the reason.
type CoverageStop struct {
	Path    string
	Reason  string
	Subtree bool
}

// WriteCycloneDX writes the CycloneDX 1.6 document of in as indented JSON. Credential-shaped references and
// paths are withheld, and the bytes are the same for the same input.
func WriteCycloneDX(w io.Writer, in Input) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(BuildCycloneDX(in))
}

// BuildCycloneDX returns the document WriteCycloneDX writes.
func BuildCycloneDX(in Input) BOM {
	bom := BOM{
		Schema: cycloneDXSchema, BomFormat: "CycloneDX", SpecVersion: "1.6", Version: 1,
		Components:   []BOMComponent{},
		Compositions: []BOMComposition{{Aggregate: "complete"}},
		Metadata: BOMMetadata{Properties: []BOMProperty{{
			"fathom:scope", "written inventory inputs in Dockerfile, Compose, Kubernetes, GitHub Actions, Terraform and Helm",
		}}},
	}
	groups := make(map[sbomIdentity][]InputSite)
	withheld := 0
	for _, item := range in.Inventory {
		if reason := sbomWithholdReason(item); reason != "" {
			withheld++
			location := sbomLocation{Path: SafePath(item.Source.Path), Line: item.Source.Line}
			data, _ := json.Marshal(struct {
				Source sbomLocation `json:"source"`
				Reason string       `json:"reason"`
			}{location, reason})
			bom.Metadata.Properties = append(bom.Metadata.Properties, BOMProperty{"fathom:withheld", string(data)})
			continue
		}
		id := inventoryIdentity(item)
		groups[id] = append(groups[id], item.Source)
	}
	if len(in.Stops) > 0 || withheld > 0 {
		bom.Compositions[0].Aggregate = "incomplete"
	}
	for _, stop := range in.Stops {
		bom.Metadata.Properties = append(bom.Metadata.Properties, coverageStopProperty(stop))
	}
	bom.Metadata.Properties = append(bom.Metadata.Properties, BOMProperty{"fathom:withheld-count", strconv.Itoa(withheld)})
	slices.SortFunc(bom.Metadata.Properties, func(a, b BOMProperty) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Value, b.Value))
	})
	if in.Provenance != "" {
		bom.Metadata.Properties = append(bom.Metadata.Properties, BOMProperty{"fathom:provenance", in.Provenance})
	}
	for id, sites := range groups {
		bom.Components = append(bom.Components, sbomComponentFor(id, sites))
	}
	sortComponents(bom.Components)
	if in.Imports != nil {
		AddImportEvidence(&bom, in.Imports)
	}
	if in.Crypto != nil {
		AddCryptoComponents(&bom, *in.Crypto)
	}
	return bom
}

func coverageStopProperty(stop CoverageStop) BOMProperty {
	reason := stop.Reason
	if sbomSecretLiteral.MatchString(reason) {
		reason = "credential-shaped-evidence"
	}
	data, _ := json.Marshal(struct {
		Path    string `json:"path,omitempty"`
		Reason  string `json:"reason"`
		Subtree bool   `json:"subtree,omitempty"`
	}{SafePath(stop.Path), reason, stop.Subtree})
	return BOMProperty{"fathom:coverage-stop", string(data)}
}

// addProperties adds to the sorted metadata properties. The provenance property stays last.
func addProperties(bom *BOM, added []BOMProperty) {
	var properties, provenance []BOMProperty
	for _, p := range append(bom.Metadata.Properties, added...) {
		if p.Name == "fathom:provenance" {
			provenance = append(provenance, p)
			continue
		}
		properties = append(properties, p)
	}
	slices.SortFunc(properties, func(a, b BOMProperty) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Value, b.Value))
	})
	bom.Metadata.Properties = append(properties, provenance...)
}

func sortComponents(components []BOMComponent) {
	slices.SortFunc(components, func(a, b BOMComponent) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.Group, b.Group),
			cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version), cmp.Compare(a.BOMRef, b.BOMRef))
	})
}

type sbomLocation struct {
	Path string `json:"path,omitempty"`
	Line int    `json:"line"`
}

type sbomIdentity struct {
	Kind, Type, Group, Name, Reference string
	Version, Pin, Class, Constraint    string
	PURL, PURLReason, Digest           string
}

// SafePath returns path, or the empty string when path carries a credential-shaped literal. Callers that write a
// path outside the document use it, so the check is the writer's.
func SafePath(path string) string {
	if sbomSecretLiteral.MatchString(path) {
		return ""
	}
	return path
}

func sbomWithholdReason(item InventoryEntry) string {
	if item.Reference == "" {
		return "reference-withheld"
	}
	if sbomCredentialShape(item) {
		return "credential-shaped-reference"
	}
	for _, value := range []string{item.Source.Path, item.Source.Entity, item.Source.Fact,
		item.Registry, item.Repository, item.Constraint} {
		if sbomSecretLiteral.MatchString(value) {
			return "credential-shaped-evidence"
		}
	}
	return ""
}

func sbomCredentialShape(item InventoryEntry) bool {
	if sbomSecretLiteral.MatchString(item.Reference) || strings.Contains(item.Reference, "?") ||
		strings.Contains(item.Reference, "***") {
		return true
	}
	switch item.Kind {
	case "terraform-module", "terraform-provider", "helm-chart":
		return strings.ContainsAny(item.Reference, "@#")
	case "image":
		return strings.Contains(item.Reference, "#") || strings.Count(item.Reference, "@") > 1 || strings.Contains(item.Reference, "://")
	default:
		// One at sign introduces an image digest or an Actions ref.
		return strings.Count(item.Reference, "@") > 1 || strings.Contains(item.Reference, "://")
	}
}

var (
	// Match the finite literal classes in guardspec/enforce.go. Word
	// boundaries admit locator delimiters and avoid matching inside a word.
	sbomSecretLiteral = regexp.MustCompile(
		`\b(?:AKIA[0-9A-Z]{16}|ASIA[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{36,}|xox[baprs]-[A-Za-z0-9-]{10,})\b` +
			`|-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----`)
	sbomSegment   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	sbomRegistry  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*(?::[0-9]+)?$`)
	sbomPathPart  = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
	sbomTag       = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	sbomActionTag = regexp.MustCompile(`^[A-Za-z0-9_#][A-Za-z0-9_.#-]*$`)
)

func sbomNamePath(name string) bool {
	for _, segment := range strings.Split(name, "/") {
		if !sbomSegment.MatchString(segment) {
			return false
		}
	}
	return true
}

func inventoryIdentity(item InventoryEntry) sbomIdentity {
	id := sbomIdentity{
		Kind: item.Kind, Type: "library", Name: item.Reference, Reference: item.Reference,
		Pin: item.PinClass, Class: item.ValueClass, Constraint: item.Constraint, PURLReason: "locator-form-not-admitted",
	}
	switch item.Kind {
	case "image":
		id.Type = "container"
		id.Group = item.Registry
		if item.Repository != "" {
			id.Name = item.Repository
		}
		imageIdentity(&id, item)
	case "github-actions-use":
		actionIdentity(&id, item)
	case "helm-chart":
		if sbomSegment.MatchString(item.Reference) {
			id.PURL = "pkg:generic/" + item.Reference
			id.PURLReason = ""
		}
	}
	return id
}

func imageIdentity(id *sbomIdentity, item InventoryEntry) {
	prefix := item.Repository
	if item.Registry != "" {
		prefix = item.Registry + "/" + prefix
	}
	suffix, ok := strings.CutPrefix(item.Reference, prefix)
	if !ok || item.Repository == "" {
		return
	}
	tag, digest, _ := strings.Cut(suffix, "@")
	tag = strings.TrimPrefix(tag, ":")
	id.Version, id.Digest = tag, digest
	if id.Version == "" {
		id.Version = digest
	}
	if item.ValueClass != "literal" {
		id.PURLReason = "image-reference-not-literal"
		return
	}
	if item.Registry == "" {
		id.PURLReason = "registry-not-written"
		return
	}
	if !sbomNamePath(item.Repository) || !sbomRegistry.MatchString(item.Registry) ||
		(tag != "" && !sbomTag.MatchString(tag)) || (digest != "" && digestHash(digest).Alg == "") {
		return
	}
	id.PURL = "pkg:docker/" + item.Repository
	pin := digest
	if pin == "" {
		pin = tag
	}
	if pin != "" {
		id.PURL += "@" + pin
	}
	id.PURL += "?repository_url=" + item.Registry
	id.PURLReason = ""
}

func actionIdentity(id *sbomIdentity, item InventoryEntry) {
	name, ref, ok := strings.Cut(item.Reference, "@")
	if !ok || ref == "" || strings.Contains(ref, "@") {
		return
	}
	if item.PinClass == "commit" || item.PinClass == "tag" {
		id.Version = ref
	}
	parts := strings.Split(name, "/")
	if len(parts) < 2 || !sbomSegment.MatchString(parts[0]) ||
		!sbomPathPart.MatchString(parts[1]) || parts[1] == "." || parts[1] == ".." {
		return
	}
	for _, segment := range parts[2:] {
		if !sbomPathPart.MatchString(segment) || segment == "." || segment == ".." {
			return
		}
	}
	id.Group, id.Name = parts[0], parts[1]
	id.PURL = "pkg:github/" + strings.ToLower(parts[0]+"/"+parts[1])
	if id.Version != "" {
		tag := strings.TrimPrefix(id.Version, "refs/tags/")
		if !sbomActionTag.MatchString(tag) {
			id.PURL = ""
			return
		}
		id.PURL += "@" + strings.ReplaceAll(tag, "#", "%23")
	}
	if len(parts) > 2 {
		id.PURL += "#" + strings.Join(parts[2:], "/")
	}
	id.PURLReason = ""
}

func digestHash(digest string) BOMHash {
	algorithm, encoded, _ := strings.Cut(digest, ":")
	data, err := hex.DecodeString(encoded)
	if err != nil {
		return BOMHash{}
	}
	switch {
	case algorithm == "md5" && len(data) == 16:
		return BOMHash{"MD5", encoded}
	case algorithm == "sha1" && len(data) == 20:
		return BOMHash{"SHA-1", encoded}
	case algorithm == "sha256" && len(data) == sha256.Size:
		return BOMHash{"SHA-256", encoded}
	case algorithm == "sha384" && len(data) == 48:
		return BOMHash{"SHA-384", encoded}
	case algorithm == "sha512" && len(data) == 64:
		return BOMHash{"SHA-512", encoded}
	case algorithm == "blake3" && len(data) == 32:
		return BOMHash{"BLAKE3", encoded}
	default:
		return BOMHash{}
	}
}

func sbomComponentFor(id sbomIdentity, sites []InputSite) BOMComponent {
	identity, _ := json.Marshal(id)
	out := BOMComponent{
		Type: id.Type, BOMRef: fmt.Sprintf("fathom:component:%x", sha256.Sum256(identity)),
		Group: id.Group, Name: id.Name, Version: id.Version, PURL: id.PURL,
		Properties: []BOMProperty{
			{"fathom:reference", id.Reference}, {"fathom:pin-class", id.Pin},
			{"fathom:source-kind", id.Kind}, {"fathom:input-sites", strconv.Itoa(len(sites))},
		},
	}
	if id.Version == "" {
		out.Properties = append(out.Properties, BOMProperty{"fathom:version-reason", "no-exact-written-version"})
	}
	if id.Class != "" {
		out.Properties = append(out.Properties, BOMProperty{"fathom:value-class", id.Class})
	}
	if id.Constraint != "" {
		out.Properties = append(out.Properties, BOMProperty{"fathom:constraint", id.Constraint})
	}
	if id.PURLReason != "" {
		out.Properties = append(out.Properties, BOMProperty{"fathom:purl-reason", id.PURLReason})
	}
	if id.Digest != "" {
		if hash := digestHash(id.Digest); hash.Alg != "" {
			out.Hashes = []BOMHash{hash}
		} else {
			out.Properties = append(out.Properties, BOMProperty{"fathom:hash-reason", "digest-unrepresentable"})
		}
	}
	for _, site := range sites {
		out.Evidence.Occurrences = append(out.Evidence.Occurrences, BOMOccurrence{Location: site.Path, Line: site.Line})
		data, _ := json.Marshal(site)
		out.Properties = append(out.Properties, BOMProperty{"fathom:source-site", string(data)})
	}
	out.Evidence.Occurrences = slices.Compact(out.Evidence.Occurrences)
	return out
}
