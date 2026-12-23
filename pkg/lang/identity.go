package lang

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
)

// ReaderIdentityInput is what names a reading besides the tree it read.
type ReaderIdentityInput struct {
	// LibraryVersion is the released version of this module. Empty means the
	// build does not name one.
	LibraryVersion string
	Matrix         CapabilityMatrix
	// CatalogDigest is the fact-key catalog's digest, passed in so this
	// package does not import the catalog.
	CatalogDigest string
	// Options are the settings that can change an answer, by name.
	Options map[string]string
}

// ReaderIdentity names the reader that made an answer, provisional. Digest
// covers the four other values. It is empty, with the reason in Unknown, when
// one of them is not known.
type ReaderIdentity struct {
	LibraryVersion         string `json:"library_version,omitempty"`
	CapabilityMatrixDigest string `json:"capability_matrix_digest,omitempty"`
	CatalogDigest          string `json:"catalog_digest,omitempty"`
	OptionsDigest          string `json:"options_digest,omitempty"`
	Digest                 string `json:"digest,omitempty"`
	Unknown                string `json:"unknown,omitempty"`
}

// ComputeReaderIdentity digests the components of a reader identity,
// provisional. It is not a cache key.
func ComputeReaderIdentity(in ReaderIdentityInput) ReaderIdentity {
	id := ReaderIdentity{
		LibraryVersion:         in.LibraryVersion,
		CapabilityMatrixDigest: jsonDigest(in.Matrix),
		CatalogDigest:          in.CatalogDigest,
		OptionsDigest:          jsonDigest(in.Options),
	}
	switch {
	case id.LibraryVersion == "":
		id.Unknown = "library-version-unknown"
	case id.CapabilityMatrixDigest == "":
		id.Unknown = "capability-matrix-digest-unknown"
	case id.CatalogDigest == "":
		id.Unknown = "catalog-digest-unknown"
	case id.OptionsDigest == "":
		id.Unknown = "options-digest-unknown"
	default:
		id.Digest = jsonDigest([]string{id.LibraryVersion, id.CapabilityMatrixDigest, id.CatalogDigest, id.OptionsDigest})
	}
	return id
}

// jsonDigest is "sha256:" and the hex SHA-256 of the compact JSON of v, or
// empty when v does not encode.
func jsonDigest(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}
