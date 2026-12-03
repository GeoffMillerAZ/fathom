package iacfacts

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/imagepin"
	"gopkg.in/yaml.v3"
)

const utf8BOM = "\ufeff"

var (
	kubeVersionKey = regexp.MustCompile(`(?m)(?:^|[\r\x{85}\x{2028}\x{2029}{,])[ \t]*["']?apiVersion["']?\s*:`)
	kubeKindKey    = regexp.MustCompile(`(?m)(?:^|[\r\x{85}\x{2028}\x{2029}{,])[ \t]*["']?kind["']?\s*:`)
	yamlFieldName  = regexp.MustCompile(`^[A-Za-z0-9_/-]+$`)
)

// LooksLikeKubernetes recognizes potential manifest headers even in damaged
// streams. Actual documents are identified by their written top-level keys.
func LooksLikeKubernetes(src []byte) bool {
	view := bytes.TrimPrefix(src, []byte(utf8BOM))
	return kubeVersionKey.Match(view) && kubeKindKey.Match(view)
}

// ErrNotKubernetesManifest means a routing candidate had no manifest document.
var ErrNotKubernetesManifest = errors.New("no Kubernetes manifest document")

// ReadResourceYAML decides each decoded YAML document's root once. The
// Kubernetes reader admits only block mappings with plain root identities.
func ReadResourceYAML(file string, src []byte, kubeHint, cloudFormationHint bool, opts ...Option) (*ResourceSet, error) {
	if err := checkSize(file, len(src)); err != nil {
		return nil, err
	}
	converter := convState{
		ix: newSrcIndex(file, src, true), unicodeBreaks: true,
		leadingBOM: bytes.HasPrefix(src, []byte(utf8BOM)),
	}
	set := &ResourceSet{Tool: ToolKubernetes}
	r := kubeResourceReader{
		emitter: emitter{cfg: newConfig(opts)}, file: file,
		observation: ReadObservation{Path: file, Read: true, Complete: true},
	}
	dec := yaml.NewDecoder(bytes.NewReader(src))
	var matched, plainKube, cloudFormation bool
	for document := 1; ; document++ {
		var doc yaml.Node
		if err := dec.Decode(&doc); err != nil {
			if !matched && cloudFormationHint {
				return ReadCloudFormationFile(file, src, opts...)
			}
			set.SyntaxErrors = converter.dups
			if errors.Is(err, io.EOF) {
				if !matched {
					return nil, ErrNotKubernetesManifest
				}
			} else {
				if !matched && !kubeHint {
					return nil, ErrNotKubernetesManifest
				}
				set.SyntaxErrors++
				r.gap(UnknownSyntax, kubeErrorSpan(file, err))
			}
			sortSet(set)
			set.Evidence = BuildReadEvidence([]ReadObservation{r.observation})
			return set, nil
		}
		if len(doc.Content) == 0 || doc.Content[0].Tag == "!!null" {
			continue
		}
		raw := doc.Content[0]
		version, kind, candidate := kubeDocumentRoot(raw)
		if candidate && raw.Style&yaml.FlowStyle != 0 {
			matched = true
			col := raw.Column
			if raw.Line == 1 && converter.leadingBOM {
				col++
			}
			start := converter.ix.offset(raw.Line, col)
			r.gap(UnknownUnsupportedForm, converter.ix.span(start, start))
			continue
		}
		cfnRoot := cloudFormationRoot(raw)
		if !candidate && !plainKube && (cloudFormation || cfnRoot) {
			cloudFormation = true
			continue
		}
		n, err := converter.convert(raw, false, 0, false, 0)
		if err != nil {
			return nil, err
		}
		isKube := version != "" && kind != ""
		plainKube = plainKube || isKube
		cloudFormation = cloudFormation || cfnRoot
		if plainKube && cloudFormation {
			return nil, errors.New("iac: ambiguous resource format: Kubernetes and CloudFormation root identities")
		}
		site := "document[" + strconv.Itoa(document) + "]"
		matched = matched || candidate
		if isKube {
			r.document(set, raw, n, site, version, kind)
		} else {
			r.drop(set, site, n.span)
		}
		if r.err != nil {
			return nil, r.err
		}
	}
}

func kubeErrorSpan(file string, err error) Span {
	span := Span{File: file}
	line, found := strings.CutPrefix(err.Error(), "yaml: line ")
	if !found {
		return span
	}
	line, _, _ = strings.Cut(line, ":")
	if n, parseErr := strconv.Atoi(line); parseErr == nil && n > 0 {
		span.StartLine, span.EndLine = n, n
	}
	return span
}

// kubeDocumentRoot returns exact identifying values and whether the root
// claims both header keys, including a form that must be disclosed as unknown.
func kubeDocumentRoot(raw *yaml.Node) (version, kind string, candidate bool) {
	version, kind = kubeScalar(raw, "apiVersion"), kubeScalar(raw, "kind")
	if version != "" && kind != "" {
		return version, kind, true
	}
	if raw.Kind != yaml.MappingNode {
		return "", "", false
	}
	var hasVersion, hasKind bool
	for i := 0; i < len(raw.Content); i += 2 {
		key := raw.Content[i]
		if key.Kind == yaml.ScalarNode {
			hasVersion = hasVersion || strings.EqualFold(key.Value, "apiVersion")
			hasKind = hasKind || strings.EqualFold(key.Value, "kind")
		}
	}
	return version, kind, hasVersion && hasKind
}

type kubeResourceReader struct {
	emitter
	file        string
	observation ReadObservation
}

func (r *kubeResourceReader) gap(code UnknownCode, span Span) {
	r.observation.Complete = false
	r.observation.Unknowns = append(r.observation.Unknowns, UnknownReason{Code: code, Span: span})
}

func (r *kubeResourceReader) drop(set *ResourceSet, site string, span Span) {
	set.Dropped = append(set.Dropped, site)
	r.gap(UnknownUnsupportedForm, span)
}

func (r *kubeResourceReader) document(set *ResourceSet, raw *yaml.Node, n *node, site, version, kind string) {
	items, at := kubeField(raw, "items")
	if !kubeListKind(raw, kind) {
		r.occurrence(set, raw, n, site, version, kind)
		return
	}
	if items == nil || items.Kind != yaml.SequenceNode {
		r.drop(set, site, n.span)
		return
	}
	for i, item := range items.Content {
		itemSite := site + ".items[" + strconv.Itoa(i+1) + "]"
		r.occurrence(set, item, n.pairs[at].val.items[i], itemSite,
			kubeScalar(item, "apiVersion"), kubeScalar(item, "kind"))
	}
}

// The flat native list forms either say List or name a typed list such
// as ConfigMapList. Each admitted item still needs its own written GVK.
func kubeListKind(raw *yaml.Node, kind string) bool {
	if kind == "List" {
		return true
	}
	if raw != nil && raw.Kind == yaml.MappingNode && strings.HasSuffix(kind, "List") {
		for i := 0; i < len(raw.Content); i += 2 {
			key := raw.Content[i]
			if key.Kind == yaml.ScalarNode && strings.EqualFold(key.Value, "items") {
				return true
			}
		}
	}
	return false
}

func (r *kubeResourceReader) occurrence(set *ResourceSet, raw *yaml.Node, n *node, site, version, kind string) {
	meta, _ := kubeField(raw, "metadata")
	name := kubeScalar(meta, "name")
	if version == "" || kind == "" || name == "" || kubeListKind(raw, kind) {
		r.drop(set, site, n.span)
		return
	}
	resource := Resource{Tool: ToolKubernetes, Mode: ModeManaged, Type: version + "/" + kind, Name: name,
		Span: n.span, Multiplicity: Multiplicity{Kind: MultiSingle}}
	// The displayed type retains both written components. A slash in
	// kind cannot enter the closed policy table as a group/version.
	policyType := resource.Type
	if strings.ContainsRune(kind, '/') {
		policyType = ""
	}
	r.walk(&resource, policyType, raw, n, "", n.span)
	set.Resources = append(set.Resources, resource)
}

func plainKubeNode(n *yaml.Node) bool {
	return n != nil && n.Kind != yaml.AliasNode && n.Anchor == "" && n.Style&yaml.TaggedStyle == 0
}

func plainKubeMapping(n *yaml.Node) bool {
	if !plainKubeNode(n) || n.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		if !plainKubeNode(key) || key.Kind != yaml.ScalarNode || key.Tag != "!!str" || key.Value == "<<" {
			return false
		}
	}
	return true
}

// kubeField follows only exact keys with no other spelling in their fold group.
func kubeField(n *yaml.Node, field string) (*yaml.Node, int) {
	if !plainKubeMapping(n) {
		return nil, -1
	}
	index := -1
	for i := 0; i < len(n.Content); i += 2 {
		key := n.Content[i]
		if strings.EqualFold(key.Value, field) {
			if index >= 0 || key.Value != field {
				return nil, -1
			}
			index = i
		}
	}
	if index < 0 || !plainKubeNode(n.Content[index+1]) {
		return nil, -1
	}
	return n.Content[index+1], index / 2
}

func kubeScalar(n *yaml.Node, field string) string {
	v, _ := kubeField(n, field)
	if v == nil || v.Kind != yaml.ScalarNode || v.Tag != "!!str" || kubeExpression(v.Value) {
		return ""
	}
	return v.Value
}

func kubeExpression(value string) bool {
	return strings.Contains(value, "${") || strings.Contains(value, "$(") || strings.Contains(value, "{{")
}

func kubeKey(prefix, key string) string {
	if yamlFieldName.MatchString(key) {
		return joinPath(prefix, key)
	}
	return prefix + "[" + strconv.Quote(key) + "]"
}

func (r *kubeResourceReader) unknown(resource *Resource, path string, span Span) {
	r.emit(r.file, &resource.Attrs, path, readRes{class: ClassUnknown}, span)
	r.gap(UnknownUnsupportedForm, span)
}

func (r *kubeResourceReader) walk(resource *Resource, policyType string, raw *yaml.Node, n *node, path string, span Span) {
	if r.err != nil {
		return
	}
	if len(path) > MaxPathBytes {
		r.fail(r.file, fmt.Sprintf("an attribute path is over %d bytes", MaxPathBytes))
		return
	}
	if kubeDisclosedType(policyType, path).kind == kubeImage {
		r.writeImage(resource, raw, n, path, span)
		return
	}
	if !plainKubeNode(raw) {
		r.unknown(resource, path, span)
		return
	}
	switch n.kind {
	case nodeMap:
		if !plainKubeMapping(raw) {
			r.unknown(resource, path, span)
			return
		}
		r.walkMapping(resource, policyType, raw, n, path, span)
	case nodeSeq:
		itemPath := path + "[*]"
		for i, item := range n.items {
			if r.err != nil {
				return
			}
			r.walk(resource, policyType, raw.Content[i], item, itemPath, item.span)
		}
		if len(n.items) == 0 {
			r.emit(r.file, &resource.Attrs, path, readRes{class: ClassLiteral}, span)
		}
	case nodeScalar:
		r.attribute(resource, policyType, n, path, span)
	default:
		r.unknown(resource, path, span)
	}
}

func (r *kubeResourceReader) walkMapping(resource *Resource, policyType string, raw *yaml.Node, n *node, path string, span Span) {
	if len(n.pairs) == 0 {
		r.emit(r.file, &resource.Attrs, path, readRes{class: ClassLiteral}, span)
		return
	}
	folds := make(map[string]int, len(n.pairs))
	for _, p := range n.pairs {
		folds[foldKey(p.key.value)]++
	}
	if len(folds) == len(n.pairs) {
		r.reference(resource, policyType, raw, path, span)
	}
	disclosed := make(map[string]bool)
	for i, p := range n.pairs {
		if r.err != nil {
			return
		}
		name := p.key.value
		child := kubeKey(path, name)
		if folds[foldKey(name)] > 1 {
			if !disclosed[name] {
				r.unknown(resource, child, p.span)
				disclosed[name] = true
			}
			continue
		}
		r.walk(resource, policyType, raw.Content[2*i+1], p.val, child, p.span)
	}
}

func (r *kubeResourceReader) attribute(resource *Resource, policyType string, n *node, path string, span Span) {
	if n.isStr() && kubeExpression(n.value) {
		r.emit(r.file, &resource.Attrs, path, readRes{class: ClassExpression}, span)
		r.observation.Unknowns = append(r.observation.Unknowns, UnknownReason{Code: UnknownExpression, Span: span})
		return
	}
	val, allowed := kubePolicyValue(kubeDisclosedType(policyType, path), n)
	r.emit(r.file, &resource.Attrs, path, readRes{class: ClassLiteral, val: val, hasV: allowed}, span)
}

func (r *kubeResourceReader) writeImage(resource *Resource, raw *yaml.Node, n *node, path string, span Span) {
	parts := imagepin.ImageParts{Pin: "unknown"}
	switch {
	case !plainKubeNode(raw) || !n.isStr():
		r.unknown(resource, path, span)
	case kubeExpression(n.value):
		r.emit(r.file, &resource.Attrs, path, readRes{class: ClassExpression}, span)
		r.observation.Unknowns = append(r.observation.Unknowns, UnknownReason{Code: UnknownExpression, Span: span})
	default:
		parts = imagepin.SplitKubernetesReference(n.value)
		if parts.Pin == "unknown" {
			r.unknown(resource, path, span)
		} else {
			r.emit(r.file, &resource.Attrs, path, readRes{class: ClassLiteral}, span)
		}
	}
	r.image(resource, path, span, parts)
}

func (r *kubeResourceReader) image(resource *Resource, path string, span Span, parts imagepin.ImageParts) {
	for _, field := range parts.Fields(string(ClassLiteral)) {
		value := readRes{class: ClassUnknown}
		if parts.Pin != "unknown" {
			value = readRes{class: ClassLiteral, val: field.Value, hasV: true}
		}
		r.emit(r.file, &resource.Attrs, path+"."+field.Key, value, span)
	}
}
