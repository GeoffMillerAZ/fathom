package deps

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"strings"

	"golang.org/x/mod/module"
)

// Go drops this historical empty go.mod digest even on archive-form lines.
const goHistoricalEmptyModSum = "h1:G7mAYYxgmS0lVkHyy2hEOLQCFB0DlQFTMLWggykrydY="

// goModulePayloadSums checks source-local archive checksum records.
// A go.mod-only record authenticates metadata and cannot pin a package payload.
func goModulePayloadSums(data []byte) map[module.Version]string {
	payloads, _ := goModuleSums(data)
	return payloads
}

// goModuleSums also returns the /go.mod pins, which name versions the module
// graph has read. Both are nil for a malformed file.
func goModuleSums(data []byte) (map[module.Version]string, map[module.Version]string) {
	payloads := make(map[module.Version]string)
	manifests := make(map[module.Version]string)
	encoding := base64.StdEncoding.Strict()
	for line := range bytes.Lines(data) {
		fields := bytes.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 3 {
			return nil, nil
		}
		if string(fields[2]) == goHistoricalEmptyModSum {
			continue
		}
		version, metadata := strings.CutSuffix(string(fields[1]), "/go.mod")
		key := module.Version{Path: string(fields[0]), Version: version}
		if module.CanonicalVersion(version) != version || module.Check(key.Path, key.Version) != nil {
			return nil, nil
		}
		hash, ok := strings.CutPrefix(string(fields[2]), "h1:")
		if !ok || len(hash) != encoding.EncodedLen(sha256.Size) {
			return nil, nil
		}
		decoded, err := encoding.DecodeString(hash)
		if err != nil || len(decoded) != sha256.Size {
			return nil, nil
		}
		checksums := payloads
		if metadata {
			checksums = manifests
		}
		if prior, exists := checksums[key]; exists && prior != hash {
			return nil, nil
		}
		checksums[key] = hash
	}
	return payloads, manifests
}
