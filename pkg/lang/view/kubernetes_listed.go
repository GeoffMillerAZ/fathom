package view

import (
	"bytes"
	"path"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/geoffmilleraz/fathom/internal/extractor"
)

// k8sListedBudget bounds the mapping pairs read from one document.
const k8sListedBudget = 100_000

// k8sManifestName reports a file whose bytes may hold a Kubernetes List.
func k8sManifestName(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".yaml", ".yml", ".json":
		return true
	}
	return false
}

// k8sListedSelectors adds the selector of each Service inside a List. The
// reader gives the listed object and not its selector. A listed Service in a
// document that does not decode has no object either, and the file reads as
// unreadable.
func k8sListedSelectors(file FileResult, owners map[string]k8sLinkObject, sites map[k8sSiteKey]k8sLinkSite) {
	services := map[[2]string]string{} // the entity by namespace and name
	for entity, owner := range owners {
		if owner.fields["kind"] == "Service" {
			services[[2]string{owner.fields["namespace"], owner.fields["name"]}] = entity
		}
	}
	if len(services) == 0 || !bytes.Contains(file.Src, []byte("List")) {
		return
	}
	line := 0
	for _, document := range k8sDocuments(k8sLineEndings(file.Src)) {
		if !k8sListedDocument(document, line, services, sites) {
			// Any Service of the file may be the listed one that was not reached.
			for _, entity := range services {
				sites[k8sSiteKey{entity, "listed." + strconv.Itoa(line)}] = k8sLinkSite{edge: "selects", line: line + 1, reason: "unreadable"}
			}
		}
		line += bytes.Count(document, []byte("\n"))
	}
}

func k8sLineEndings(src []byte) []byte {
	return bytes.ReplaceAll(bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
}

// k8sDocuments splits at each document marker in the first column, so that a
// document that does not decode hides no other one.
func k8sDocuments(src []byte) [][]byte {
	var out [][]byte
	start, at := 0, 0
	for line := range bytes.Lines(src) {
		if tail, marker := bytes.CutPrefix(line, []byte("---")); marker && at > start &&
			(len(tail) == 0 || bytes.ContainsRune([]byte(" \t\n"), rune(tail[0]))) {
			out = append(out, src[start:at])
			start = at
		}
		at += len(line)
	}
	return append(out, src[start:])
}

// k8sListedDocument reports false when it gave up before the last item.
func k8sListedDocument(src []byte, offset int, services map[[2]string]string, sites map[k8sSiteKey]k8sLinkSite) bool {
	var document yaml.Node
	if yaml.Unmarshal(src, &document) != nil || len(document.Content) != 1 {
		return true
	}
	budget := k8sListedBudget
	field := func(node *yaml.Node, names ...string) *yaml.Node {
		for _, name := range names {
			members, _ := yamlMembers(node, &budget)
			node = yamlField(members, name)
		}
		return node
	}
	text := func(node *yaml.Node) string {
		if node == nil || node.Kind != yaml.ScalarNode || node.Tag == "!!null" {
			return ""
		}
		return node.Value
	}
	root := document.Content[0]
	items := field(root, "items")
	if !strings.HasSuffix(text(field(root, "kind")), "List") || text(field(root, "metadata", "name")) != "" ||
		items == nil || items.Kind != yaml.SequenceNode {
		return budget >= 0
	}
	for i, item := range items.Content {
		item = yamlTarget(item)
		// The API ignores the selector of an ExternalName Service.
		if text(field(item, "kind")) != "Service" || text(field(item, "spec", "type")) == "ExternalName" {
			continue
		}
		owner, read := services[[2]string{text(field(item, "metadata", "namespace")), text(field(item, "metadata", "name"))}]
		selector := field(item, "spec", "selector")
		if !read || selector == nil || selector.Tag == "!!null" ||
			selector.Kind == yaml.MappingNode && len(selector.Content) == 0 {
			continue
		}
		site := k8sLinkSite{edge: "selects", line: selector.Line + offset}
		site.labels, site.reason = k8sListedLabels(selector, &budget)
		sites[k8sSiteKey{owner, "listed." + strconv.Itoa(offset) + "." + strconv.Itoa(i)}] = site
	}
	return budget >= 0
}

func k8sListedLabels(selector *yaml.Node, budget *int) (map[string]string, string) {
	members, ok := yamlMembers(selector, budget)
	if !ok {
		return nil, "unreadable"
	}
	written := map[string]bool{}
	for i := 0; i+1 < len(selector.Content); i += 2 {
		key := selector.Content[i].Value
		if written[key] {
			return nil, "unreadable"
		}
		written[key] = true
	}
	labels, reason := map[string]string{}, ""
	for _, member := range members {
		key, value := yamlTarget(member[0]), yamlTarget(member[1])
		if key.Kind != yaml.ScalarNode || value.Kind != yaml.ScalarNode {
			return nil, "unreadable"
		}
		labels[key.Value] = value.Value
		if value.Tag == "!!null" {
			labels[key.Value] = ""
		}
		// A value the reader withholds elsewhere is not read here either.
		if extractor.CredentialKey(key.Value) || strings.Contains(value.Value, "$(") ||
			strings.Contains(value.Value, "${") || strings.Contains(value.Value, "{{") {
			reason = "needs-render"
		}
	}
	return labels, reason
}
