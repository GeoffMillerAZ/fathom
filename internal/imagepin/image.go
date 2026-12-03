// Package imagepin splits written container image references without resolving them.
package imagepin

import (
	"regexp"
	"strings"
)

// ImageParts hold the written components and pin class of an image reference.
type ImageParts struct {
	Registry, Repository, Tag, Digest, Pin string
}

var (
	imageRegistry = regexp.MustCompile(`^(?:[A-Za-z0-9]+(?:[.-][A-Za-z0-9]+)*|\[[0-9A-Fa-f:]+\])(?::[0-9]+)?$`)
	imageRepo     = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*$`)
	imageTag      = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
	imageDigest   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9]*(?:[+._-][a-zA-Z][a-zA-Z0-9]*)*:[a-f0-9]{32,}$`)
)

// SplitImageReference verifies the reference and separates its written components.
func SplitImageReference(raw string) ImageParts {
	unknown := ImageParts{Pin: "unknown"}
	name, digest, hasDigest := strings.Cut(raw, "@")
	if hasDigest {
		if !imageDigest.MatchString(digest) {
			return unknown
		}
		algorithm, encoded, _ := strings.Cut(digest, ":")
		expectedLength := map[string]int{"sha256": 64, "sha384": 96, "sha512": 128}[algorithm]
		if expectedLength != 0 && len(encoded) != expectedLength {
			return unknown
		}
	}
	tag := ""
	if colon := strings.LastIndexByte(name, ':'); colon > strings.LastIndexByte(name, '/') {
		tag, name = name[colon+1:], name[:colon]
		if !imageTag.MatchString(tag) {
			return unknown
		}
	}
	registry := ""
	if first, rest, slash := strings.Cut(name, "/"); slash &&
		(first == "localhost" || strings.ContainsAny(first, ".:") || strings.ToLower(first) != first) {
		if !imageRegistry.MatchString(first) {
			return unknown
		}
		registry, name = first, rest
	}
	if !imageRepo.MatchString(name) {
		return unknown
	}
	pin := "untagged"
	switch {
	case hasDigest:
		pin = "digest"
	case tag != "":
		pin = "tag"
	}
	return ImageParts{registry, name, tag, digest, pin}
}

// SplitKubernetesReference reads a closed subset of the distribution
// reference grammar. It bounds the entire written name, admits no IPv6
// registry and admits only SHA-256 digests. The Dockerfile split is shared.
func SplitKubernetesReference(raw string) ImageParts {
	parts := SplitImageReference(raw)
	nameLength := len(parts.Repository)
	if parts.Registry != "" {
		nameLength += len(parts.Registry) + 1
	}
	if nameLength > 255 || strings.HasPrefix(parts.Registry, "[") ||
		(parts.Digest != "" && !strings.HasPrefix(parts.Digest, "sha256:")) {
		return ImageParts{Pin: "unknown"}
	}
	return parts
}

// Fields returns the shared image fact keys in their established order.
func (p ImageParts) Fields(valueClass string) [6]struct{ Key, Value string } {
	return [6]struct{ Key, Value string }{
		{"registry", p.Registry}, {"repository", p.Repository}, {"tag", p.Tag},
		{"digest", p.Digest}, {"pin_class", p.Pin}, {"value_class", valueClass},
	}
}
