package deps

import (
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goarchive"
)

// Reasons an external edge holds no package URL.
const (
	withheldUnpinned   = "unpinned"
	withheldEcosystem  = "ecosystem-unmeasured"
	withheldTargetForm = "target-shape"
)

// ReadPackageURL reads the package URL of one external target and its pinned
// version. Exactly one result is set. The URL claims the name and version of
// the pin and never the registry, which the target does not carry. Encoding
// and letter case follow what packageurl-python 0.17.6 prints.
func ReadPackageURL(to, version string) (url, withheld string) {
	namespace, operand, _ := strings.Cut(to, ":")
	if namespace != "go" && namespace != "npm" && namespace != "cargo" {
		return "", withheldEcosystem
	}
	if version == "" {
		return "", withheldUnpinned
	}
	var kind, name, sub string
	switch namespace {
	case "go":
		mod, pkg, paired := strings.Cut(operand, "+")
		if !paired || !goarchive.AdmitsTarget(to, version) {
			return "", withheldTargetForm
		}
		kind, name, sub = "golang", mod, strings.TrimPrefix(strings.TrimPrefix(pkg, mod), "/")
	case "npm":
		parts := strings.Split(operand, "/")
		n := 1
		if strings.HasPrefix(operand, "@") {
			n = 2
		}
		if len(parts) < n || parts[0] == "@" || !purlSegments(parts) {
			return "", withheldTargetForm
		}
		// The parser lower-cases an npm name and keeps the case of its scope.
		parts[n-1] = strings.ToLower(parts[n-1])
		kind, name, sub = "npm", strings.Join(parts[:n], "/"), strings.Join(parts[n:], "/")
	case "cargo":
		if strings.Contains(operand, "/") || !purlSegments([]string{operand}) {
			return "", withheldTargetForm
		}
		kind, name = "cargo", operand
	}
	url = "pkg:" + kind + "/" + purlEscape(name) + "@" + purlEscape(version)
	if sub != "" {
		url += "#" + purlEscape(sub)
	}
	return url, ""
}

func purlSegments(parts []string) bool {
	return !slices.ContainsFunc(parts, func(p string) bool { return p == "" || p == "." || p == ".." })
}

// purlEscape percent-encodes every byte but the unreserved ones, the colon and
// the slash that separates segments.
func purlEscape(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for _, c := range []byte(s) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("_.-~:/", c) >= 0 {
			b.WriteByte(c)
		} else {
			b.Write([]byte{'%', hex[c>>4], hex[c&15]})
		}
	}
	return b.String()
}
