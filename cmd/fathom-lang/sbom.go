package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const sbomSchema = "http://cyclonedx.org/schema/bom-1.6.schema.json"

const sbomUsage = `usage:
  fathom-lang sbom [-root DIR]

Emit CycloneDX 1.6 JSON for external inputs the inventory observes. Each
component carries written evidence. The composition names coverage stops.
`

type sbomDocument struct {
	Schema       string            `json:"$schema"`
	BomFormat    string            `json:"bomFormat"`
	SpecVersion  string            `json:"specVersion"`
	Version      int               `json:"version"`
	Metadata     sbomMetadata      `json:"metadata"`
	Components   []sbomComponent   `json:"components"`
	Compositions []sbomComposition `json:"compositions"`
}

type sbomComposition struct {
	Aggregate string `json:"aggregate"`
}

type sbomMetadata struct {
	Properties []sbomProperty `json:"properties"`
}

type sbomComponent struct {
	Type       string         `json:"type"`
	BOMRef     string         `json:"bom-ref"`
	Group      string         `json:"group,omitempty"`
	Name       string         `json:"name"`
	Version    string         `json:"version,omitempty"`
	PURL       string         `json:"purl,omitempty"`
	Hashes     []sbomHash     `json:"hashes,omitempty"`
	Evidence   sbomEvidence   `json:"evidence"`
	Properties []sbomProperty `json:"properties"`
}

type sbomHash struct {
	Alg     string `json:"alg"`
	Content string `json:"content"`
}

type sbomEvidence struct {
	Occurrences []sbomOccurrence `json:"occurrences"`
}

type sbomOccurrence struct {
	Location string `json:"location"`
	Line     int    `json:"line"`
}

type sbomProperty struct {
	Name  string `json:"name"`
	Value string `json:"value"`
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

func cmdSBOM(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("sbom", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	root := flags.String("root", ".", "repository root")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err := fmt.Fprint(out, sbomUsage)
			return err
		}
		return usageError{errors.New("invalid sbom flags. See fathom-lang sbom -h")}
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("sbom takes no PATH")}
	}
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return err
	}
	reader, err := lang.New()
	if err != nil {
		return err
	}
	states := map[string]string{}
	for _, dialect := range reader.CapabilityMatrix().Dialects {
		for _, capability := range dialect.Capabilities {
			if capability.Name == "inputs" {
				states[dialect.ID] = capability.State
			}
		}
	}
	reader.Close()

	ctx, cancel := context.WithTimeout(ctx, linksDeadline)
	defer cancel()
	files, skipped, _ := readTreeFiles(ctx, repo, defaultTreeLimits(), memory)
	bom := projectSBOM(view.Inventory(files), files, skipped, states)
	header, err := newProvenance(ctx, flags, provenanceSource{dir: *root})
	if err != nil {
		return err
	}
	// The bill withholds a credential-shaped path, so its input list does too.
	for _, tree := range header.Trees {
		if tree.Inputs != nil {
			for i := range *tree.Inputs {
				if in := &(*tree.Inputs)[i]; sbomSafePath(in.Path) == "" {
					in.Path, in.PathUnknown = "", "credential-shaped-path"
				}
			}
		}
	}
	data, err := json.Marshal(header)
	if err != nil {
		return err
	}
	bom.Metadata.Properties = append(bom.Metadata.Properties, sbomProperty{"fathom:provenance", string(data)})
	if err := writeJSON(out, bom); err != nil {
		return err
	}
	return treeReadExit(skipped, "sbom tree read incomplete; see metadata properties")
}

func projectSBOM(inventory []view.InventoryEntry, files []view.FileResult, skipped []linkSkip, states map[string]string) sbomDocument {
	bom := sbomDocument{
		Schema: sbomSchema, BomFormat: "CycloneDX", SpecVersion: "1.6", Version: 1,
		Components:   []sbomComponent{},
		Compositions: []sbomComposition{{Aggregate: "complete"}},
		Metadata: sbomMetadata{Properties: []sbomProperty{{
			"fathom:scope", "written inventory inputs in Dockerfile, Compose, Kubernetes, GitHub Actions, Terraform and Helm",
		}}},
	}
	stops := make(map[linkSkip]bool)
	for _, skip := range skipped {
		if skip.Reason != "vcs-metadata" {
			stops[skip] = true
		}
	}
	for _, file := range files {
		switch {
		case file.Err != "":
			if file.Err != "vcs-metadata" {
				stops[linkSkip{Path: file.Path, Reason: file.Err}] = true
			}
		case file.Result.Skipped != "":
			stops[linkSkip{Path: file.Path, Reason: file.Result.Skipped}] = true
		case file.Result.Incomplete:
			stops[linkSkip{Path: file.Path, Reason: "read-incomplete"}] = true
		default:
			switch file.Result.Dialect {
			case "dockerfile", "docker-compose", "kubernetes", "github-actions", "terraform", "helm":
				if states[file.Result.Dialect] != "proven" {
					stops[linkSkip{Path: file.Path, Reason: "input-capability-unproven"}] = true
				}
			default:
				stops[linkSkip{Path: file.Path, Reason: "outside-inventory-dialects"}] = true
			}
		}
	}
	groups := make(map[sbomIdentity][]view.InputSite)
	withheld := 0
	for _, item := range inventory {
		if reason := sbomWithholdReason(item); reason != "" {
			withheld++
			location := sbomLocation{Path: sbomSafePath(item.Source.Path), Line: item.Source.Line}
			data, _ := json.Marshal(struct {
				Source sbomLocation `json:"source"`
				Reason string       `json:"reason"`
			}{location, reason})
			bom.Metadata.Properties = append(bom.Metadata.Properties, sbomProperty{"fathom:withheld", string(data)})
			continue
		}
		id := inventoryIdentity(item)
		groups[id] = append(groups[id], item.Source)
	}
	if len(stops) > 0 || withheld > 0 {
		bom.Compositions[0].Aggregate = "incomplete"
	}
	for stop := range stops {
		reason := stop.Reason
		if sbomSecretLiteral.MatchString(reason) {
			reason = "credential-shaped-evidence"
		}
		data, _ := json.Marshal(struct {
			Path    string `json:"path,omitempty"`
			Reason  string `json:"reason"`
			Subtree bool   `json:"subtree,omitempty"`
		}{sbomSafePath(stop.Path), reason, stop.Subtree})
		bom.Metadata.Properties = append(bom.Metadata.Properties, sbomProperty{"fathom:coverage-stop", string(data)})
	}
	bom.Metadata.Properties = append(bom.Metadata.Properties, sbomProperty{"fathom:withheld-count", strconv.Itoa(withheld)})
	slices.SortFunc(bom.Metadata.Properties, func(a, b sbomProperty) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Value, b.Value))
	})
	for id, sites := range groups {
		bom.Components = append(bom.Components, sbomComponentFor(id, sites))
	}
	slices.SortFunc(bom.Components, func(a, b sbomComponent) int {
		return cmp.Or(cmp.Compare(a.Type, b.Type), cmp.Compare(a.Group, b.Group),
			cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version), cmp.Compare(a.BOMRef, b.BOMRef))
	})
	return bom
}

func sbomSafePath(path string) string {
	if sbomSecretLiteral.MatchString(path) {
		return ""
	}
	return path
}

func sbomWithholdReason(item view.InventoryEntry) string {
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

func sbomCredentialShape(item view.InventoryEntry) bool {
	if sbomSecretLiteral.MatchString(item.Reference) || strings.Contains(item.Reference, "?") ||
		strings.Contains(item.Reference, "***") {
		return true
	}
	switch item.Kind {
	case view.InputTerraformModule, view.InputTerraformProvider, view.InputHelmChart:
		return strings.ContainsAny(item.Reference, "@#")
	case view.InputImage:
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

func inventoryIdentity(item view.InventoryEntry) sbomIdentity {
	id := sbomIdentity{
		Kind: string(item.Kind), Type: "library", Name: item.Reference, Reference: item.Reference,
		Pin: item.PinClass, Class: item.ValueClass, Constraint: item.Constraint, PURLReason: "locator-form-not-admitted",
	}
	switch item.Kind {
	case view.InputImage:
		id.Type = "container"
		id.Group = item.Registry
		if item.Repository != "" {
			id.Name = item.Repository
		}
		imageIdentity(&id, item)
	case view.InputGitHubActionsUse:
		actionIdentity(&id, item)
	case view.InputHelmChart:
		if sbomSegment.MatchString(item.Reference) {
			id.PURL = "pkg:generic/" + item.Reference
			id.PURLReason = ""
		}
	}
	return id
}

func imageIdentity(id *sbomIdentity, item view.InventoryEntry) {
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

func actionIdentity(id *sbomIdentity, item view.InventoryEntry) {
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

func digestHash(digest string) sbomHash {
	algorithm, encoded, _ := strings.Cut(digest, ":")
	data, err := hex.DecodeString(encoded)
	if err != nil {
		return sbomHash{}
	}
	switch {
	case algorithm == "md5" && len(data) == 16:
		return sbomHash{"MD5", encoded}
	case algorithm == "sha1" && len(data) == 20:
		return sbomHash{"SHA-1", encoded}
	case algorithm == "sha256" && len(data) == sha256.Size:
		return sbomHash{"SHA-256", encoded}
	case algorithm == "sha384" && len(data) == 48:
		return sbomHash{"SHA-384", encoded}
	case algorithm == "sha512" && len(data) == 64:
		return sbomHash{"SHA-512", encoded}
	case algorithm == "blake3" && len(data) == 32:
		return sbomHash{"BLAKE3", encoded}
	default:
		return sbomHash{}
	}
}

func sbomComponentFor(id sbomIdentity, sites []view.InputSite) sbomComponent {
	identity, _ := json.Marshal(id)
	out := sbomComponent{
		Type: id.Type, BOMRef: fmt.Sprintf("fathom:component:%x", sha256.Sum256(identity)),
		Group: id.Group, Name: id.Name, Version: id.Version, PURL: id.PURL,
		Properties: []sbomProperty{
			{"fathom:reference", id.Reference}, {"fathom:pin-class", id.Pin},
			{"fathom:source-kind", id.Kind}, {"fathom:input-sites", strconv.Itoa(len(sites))},
		},
	}
	if id.Version == "" {
		out.Properties = append(out.Properties, sbomProperty{"fathom:version-reason", "no-exact-written-version"})
	}
	if id.Class != "" {
		out.Properties = append(out.Properties, sbomProperty{"fathom:value-class", id.Class})
	}
	if id.Constraint != "" {
		out.Properties = append(out.Properties, sbomProperty{"fathom:constraint", id.Constraint})
	}
	if id.PURLReason != "" {
		out.Properties = append(out.Properties, sbomProperty{"fathom:purl-reason", id.PURLReason})
	}
	if id.Digest != "" {
		if hash := digestHash(id.Digest); hash.Alg != "" {
			out.Hashes = []sbomHash{hash}
		} else {
			out.Properties = append(out.Properties, sbomProperty{"fathom:hash-reason", "digest-unrepresentable"})
		}
	}
	for _, site := range sites {
		out.Evidence.Occurrences = append(out.Evidence.Occurrences, sbomOccurrence{site.Path, site.Line})
		data, _ := json.Marshal(site)
		out.Properties = append(out.Properties, sbomProperty{"fathom:source-site", string(data)})
	}
	out.Evidence.Occurrences = slices.Compact(out.Evidence.Occurrences)
	return out
}
