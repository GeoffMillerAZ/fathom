package extractor

import "gopkg.in/yaml.v3"

func readK8sDoorImages(out *DocResult, root *yaml.Node, owner string, offset int) {
	for _, podPath := range k8sPodPaths {
		pod := k8sYGet(root, podPath...)
		for _, list := range k8sContainerLists {
			for _, container := range k8sYSeq(k8sYGet(pod, list)) {
				node := k8sYGet(container, "image")
				raw := k8sYScalar(node)
				if raw == "" {
					continue
				}
				line := node.Line + offset
				if k8sHasExpression(raw) {
					appendContainerImageFacts(out, owner, containerImage{pin: "unknown"}, "expression", line)
					k8sDoorUnknown(out, owner, "runs", "expression", line)
					k8sDoorExpressionNote(out, line)
					continue
				}
				image := splitContainerImage(raw)
				if image.pin == "unknown" {
					appendContainerImageFacts(out, owner, image, "unknown", line)
					k8sDoorUnknown(out, owner, "runs", "invalid-image-reference", line)
					continue
				}
				appendContainerImageFacts(out, owner, image, "literal", line)
				out.CrossFile = append(out.CrossFile, DocCrossFileRef{
					From: owner, Edge: "runs", Strategy: "image-ref", Raw: raw, Target: raw, Line: line,
				})
			}
		}
	}
}
