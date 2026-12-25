package extractor

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/core"
	"gopkg.in/yaml.v3"
)

// ExtractDoorDoc adds Kubernetes source disclosures and identity facts to the
// standalone reader. Ingestion continues to use the same native extraction.
func (k *K8sExtractor) ExtractDoorDoc(service, relPath string, src []byte) (DocResult, error) {
	return k.ExtractDoorDocWithEmbeddedDiagnostic(service, relPath, src, "")
}

// ExtractDoorDocWithEmbeddedDiagnostic keeps the same diagnostic precedence
// for plain and embedded manifests. The embedded route supplies its own
// incumbent diagnostic after checking the embedded document.
func (k *K8sExtractor) ExtractDoorDocWithEmbeddedDiagnostic(service, relPath string, src []byte, embeddedDiagnostic string) (DocResult, error) {
	legacy, err := k8sDoorExistingExtractor()
	if err != nil {
		return DocResult{}, err
	}
	var out DocResult
	var incomplete []string
	var legacyErr error
	observe := func(chunk k8sChunk, root *yaml.Node, document k8sDoc) bool {
		kind, name, namespace := document.Kind, document.Metadata.Name, document.Metadata.Namespace
		offset := chunk.lineStart - 1
		if root != nil && name == "" && k8sLiteral(kind) && strings.HasSuffix(kind, "List") &&
			len(k8sYSeq(k8sYGet(root, "items"))) != 0 {
			for _, line := range readK8sList(&out, newYAMLRanger([]byte(chunk.text)), root, service, relPath, offset) {
				incomplete = append(incomplete, fmt.Sprintf("unkeyed list item at line %d", line))
			}
			return true
		}
		if root == nil || k8sHasExpression(kind) || k8sHasExpression(name) ||
			k8sHasExpression(namespace) || k8sHasExpression(document.APIVersion) ||
			((kind == "" || name == "") && k8sChunkHasTemplate(chunk.text)) {
			reason := "templated"
			if root == nil && !k8sChunkHasTemplate(chunk.text) {
				reason = "undecodable"
			}
			if root == nil {
				kind, name = "", ""
			}
			k8sDoorDocumentUnknown(&out, reason, chunk.lineStart, kind, name)
			incomplete = append(incomplete, fmt.Sprintf("%s document at line %d", reason, chunk.lineStart))
			return false
		}
		owner := readK8sDoorObject(&out, root, document, offset, false)
		if owner == "" {
			// No literal kind and name (a generateName object): its images and
			// references have no owner to hang on, so the read is not complete.
			k8sDoorDocumentUnknown(&out, "unsupported-source-shape", chunk.lineStart, kind, "")
			incomplete = append(incomplete, fmt.Sprintf("unkeyed document at line %d", chunk.lineStart))
		}
		if legacyErr == nil && owner != "" {
			legacyErr = readK8sDoorExisting(&out, legacy, service, relPath, owner, chunk, root)
		}
		return true
	}
	chunks := k8sSplitDoorDocs(src)
	nodes, why, err := k.extractReport(service, relPath, chunks, observe)
	out.Nodes = slices.DeleteFunc(append(nodes, out.Nodes...), func(node core.SymbolNode) bool {
		switch node.Kind {
		case core.KindK8sContainer, core.KindK8sFact:
			return k8sHasExpression(node.Name) || k8sHasExpression(node.Signature)
		}
		return false
	})
	incumbent := why
	// When the boundaries agree both routes compute the same diagnostic.
	// Otherwise obtain it from the incumbent parser before adding the
	// standalone reason. The typed disclosures still come from the door.
	if original := k8sSplitDocs(src); err == nil && !slices.Equal(original, chunks) {
		_, incumbent, err = k.extractReport(service, relPath, original, nil)
	}
	for _, gap := range out.Unresolved {
		if strings.HasPrefix(gap.Edge, "k8s.env") && gap.Reason == "unsupported-source-shape" {
			incomplete = append(incomplete, fmt.Sprintf("unread environment at line %d", gap.Line))
		}
	}
	out.Incomplete = cmp.Or(incumbent, embeddedDiagnostic, why, strings.Join(incomplete, ", "))
	if err == nil {
		err = legacyErr
	}
	return out, err
}

// kubectl unwraps Kubernetes List items. The standalone door only admits
// items whose own source supplies their kind and version, and returns the
// line of each item it could not key, disclosed as unsupported-source-shape.
func readK8sList(out *DocResult, ranger *yamlRanger, root *yaml.Node, service, relPath string, offset int) []int {
	var skipped []int
	for _, item := range k8sYSeq(k8sYGet(root, "items")) {
		document, ok := k8sDocFromNode(item)
		owner := ""
		if ok && k8sLiteral(document.APIVersion) {
			owner = readK8sDoorObject(out, item, document, offset, true)
		}
		if owner == "" {
			line := item.Line + offset
			k8sDoorDocumentUnknown(out, "unsupported-source-shape", line, document.Kind, "")
			skipped = append(skipped, line)
			continue
		}
		out.Nodes = append(out.Nodes, core.SymbolNode{
			Service: service, Package: pkgFromPath(relPath), Name: owner,
			Kind: core.KindK8sWorkload, FilePath: relPath, Line: item.Line + offset,
			EndLine:   k8sEndLine(ranger, item, item.Column, offset),
			Signature: document.APIVersion, Tier: core.TierVerified, ToolKind: k8sDocToolKind(document.APIVersion),
		})
	}
	return skipped
}

func readK8sDoorObject(out *DocResult, root *yaml.Node, document k8sDoc, offset int, listed bool) string {
	kind, name, namespace := document.Kind, document.Metadata.Name, document.Metadata.Namespace
	if !k8sLiteral(kind) || !k8sLiteral(name) || k8sHasExpression(namespace) {
		return ""
	}
	owner := kind + "/" + name
	if namespace != "" {
		owner = kind + "/" + namespace + "/" + name
	}
	k8sDoorIdentity(out, root, owner, document, offset)
	readK8sDoorImages(out, root, owner, offset)
	k8sSourceRefs{out: out, owner: owner, namespace: namespace, offset: offset, listed: listed}.read(root, kind)
	scanK8sContainerFacts(root, kind, func(key string, line int) {
		line += offset
		k8sDoorUnknown(out, owner, "k8s.value."+key, "expression", line)
		k8sDoorExpressionNote(out, line)
	})
	readK8sEnvironment(out, root, kind, owner, offset)
	readK8sConfigKeys(out, root, kind, document.APIVersion, owner, offset)
	return owner
}

func k8sDoorIdentity(out *DocResult, root *yaml.Node, owner string, document k8sDoc, offset int) {
	add := func(key, value string, node *yaml.Node) {
		if node != nil {
			out.Facts = append(out.Facts, DocFact{Entity: owner, Key: "k8s.object." + key, Value: value, Line: node.Line + offset})
		}
	}
	if version := document.APIVersion; version != "" {
		group, value, qualified := strings.Cut(version, "/")
		if !qualified {
			group, value = "", version
		}
		add("group", group, k8sYGet(root, "apiVersion"))
		add("version", value, k8sYGet(root, "apiVersion"))
	}
	add("kind", document.Kind, k8sYGet(root, "kind"))
	add("name", document.Metadata.Name, k8sYGet(root, "metadata", "name"))
	add("namespace", document.Metadata.Namespace, k8sYGet(root, "metadata", "namespace"))
	template := k8sYGet(root, "spec", "template")
	if document.Kind == "CronJob" {
		template = k8sYGet(root, "spec", "jobTemplate", "spec", "template")
	}
	labelRoot := root
	if template != nil {
		labelRoot = template
		add("podTemplate", "true", template)
	}
	switch {
	case document.Kind == "Service":
		k8sDoorPorts(k8sYGet(root, "spec"), true, add)
	case document.Kind == "Pod":
		k8sDoorPorts(k8sYGet(root, "spec"), false, add)
	case template != nil:
		k8sDoorPorts(k8sYGet(template, "spec"), false, add)
	}
	if document.Kind == "Namespace" || document.Kind == "Pod" || template != nil {
		k8sDoorLabels(k8sYGet(labelRoot, "metadata", "labels"), add)
	}
}

func k8sChunkHasTemplate(text string) bool {
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "#") && (strings.HasPrefix(line, "{{") || strings.Contains(line, ": {{")) {
			return true
		}
	}
	return false
}

func k8sHasExpression(text string) bool {
	return text != "" && !k8sLiteral(text)
}

func k8sDoorUnknown(out *DocResult, owner, edge, reason string, line int) {
	out.Unresolved = append(out.Unresolved, DocUnresolved{From: owner, Edge: edge, Reason: reason, Line: line})
}

func k8sDoorExpressionNote(out *DocResult, line int) {
	out.Notes = append(out.Notes, fmt.Sprintf("expression at line %d", line))
}

// Literal kind and name bound the references a dropped document could
// satisfy. An empty part means the source did not supply a literal value.
func k8sDoorDocumentUnknown(out *DocResult, reason string, line int, kind, name string) {
	kind, name = k8sLiteralOrEmpty(kind), k8sLiteralOrEmpty(name)
	unknown := DocUnresolved{Edge: "k8s.document", Reason: reason, Line: line}
	if kind != "" || name != "" {
		unknown.Raw = kind + "/" + name
	}
	out.Unresolved = append(out.Unresolved, unknown)
}

func k8sLiteralOrEmpty(text string) string {
	if k8sLiteral(text) {
		return text
	}
	return ""
}
