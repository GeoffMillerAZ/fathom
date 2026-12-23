package extractor

import (
	"maps"
	"slices"
	"strconv"
	"sync"

	"gopkg.in/yaml.v3"
)

var k8sDoorExistingExtractor = sync.OnceValues(func() (*DocExtractor, error) {
	return NewDocDialectExtractor("kubernetes")
})

// Reuse the incumbent declaration paths for the existing Service selector
// and local resource references. Ingestion still uses its original route.
func readK8sDoorExisting(out *DocResult, reader *DocExtractor, service, path, owner string, chunk k8sChunk, root *yaml.Node) error {
	doc, err := reader.ExtractDoc(service, path, []byte(chunk.text))
	if err != nil {
		return err
	}
	offset := chunk.lineStart - 1
	docSite := "incumbent." + strconv.Itoa(chunk.lineStart) + "."
	r := k8sSourceRefs{out: out, owner: owner}
	// The API ignores the selector of an ExternalName Service.
	external := k8sYScalar(k8sYGet(root, "kind")) == "Service" && k8sYScalar(k8sYGet(root, "spec", "type")) == "ExternalName"
	for i, reference := range doc.Refs {
		if reference.From != owner {
			continue
		}
		switch reference.Edge {
		case "service_account", "config_map_ref", "secret_ref":
		default:
			continue
		}
		reference.Line += offset
		field := docSite + strconv.Itoa(i)
		if !k8sLiteral(reference.To) {
			r.unavailable(reference.Edge, field, "expression", reference.Line)
			continue
		}
		r.fact(field, reference.Edge, reference.Line)
		r.fact(field+".target.name", reference.To, reference.Line)
		r.reference(reference.Edge, reference.To, "entity-name", reference.Line)
	}
	for i, reference := range doc.CrossFile {
		if external || reference.Edge != "selects" || reference.From != owner {
			continue
		}
		reference.Line += offset
		field := docSite + "selectors." + strconv.Itoa(i)
		labels := slices.Sorted(maps.Keys(reference.Labels))
		withheld := slices.ContainsFunc(labels, func(key string) bool {
			return CredentialKey(key) || k8sHasExpression(reference.Labels[key])
		})
		if withheld {
			r.unavailable(reference.Edge, field, "value-withheld", reference.Line)
			continue
		}
		r.fact(field, reference.Edge, reference.Line)
		for _, label := range labels {
			r.fact(field+".matchLabels."+label, reference.Labels[label], reference.Line)
		}
		out.CrossFile = append(out.CrossFile, reference)
	}
	return nil
}
