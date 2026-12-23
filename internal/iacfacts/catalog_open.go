package iacfacts

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// OpenIaCCatalogManifest reads a catalog's manifest and checks it whole: format, kind, source, line, and a version
// list that is valid, strictly ascending and inside the line. It reads no version index and no blob, so it is cheap,
// and it is what the public door (pkg/lang/iac.OpenCatalog) validates a catalog by.
func OpenIaCCatalogManifest(path string) (IaCCatalogManifest, error) {
	m, err := ReadIaCCatalogManifest(path)
	if err != nil {
		return m, err
	}
	if err := checkManifestVersions(m); err != nil {
		return m, err
	}
	return m, nil
}

// SameProviderSource reports whether a catalog built for catalogSource answers for a provider address the caller
// wrote: namespace and name equal, and the registry hosts equal or both one of the two default registries
// (design iac-facts.md section 5). An address with no host is on the default registry. Addresses compare lower case.
func SameProviderSource(catalogSource, source string) bool {
	if strings.TrimSpace(source) == "" || strings.TrimSpace(catalogSource) == "" {
		return false
	}
	return sameProvider(strings.ToLower(catalogSource), normalizeProviderSource(source, ""))
}

// ListIaCCatalogTypes returns the type names one release holds, sorted, keyed by section name. It reads the version
// index alone, under the same bounds as a fact read.
func ListIaCCatalogTypes(path, version string) (map[string][]string, error) {
	return listIaCCatalogTypes(path, version, DefaultIaCLimits())
}

func listIaCCatalogTypes(path, version string, lim IaCLimits) (map[string][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	z, err := openCatZip(f, st.Size(), lim)
	if err != nil {
		return nil, err
	}
	m, err := readCatHead(z, lim, version)
	if err != nil {
		return nil, err
	}
	name := "versions/" + version + ".json"
	e, found, err := z.find(name)
	if err != nil {
		return nil, err
	}
	if !found || !m.Versions.found {
		return nil, refuse(RefuseNotFound, "the catalog %s holds no version %s", filepath.Base(path), version)
	}
	r, err := z.open(name, e, lim.IndexBytes, RefuseIndexBytes)
	if err != nil {
		return nil, err
	}
	b, err := readEntryBytes(r, e)
	if err != nil {
		return nil, scanRefusal(err, "version index "+name, lim)
	}
	ix, err := parseVersionIndex(b)
	if err != nil {
		return nil, corruptf("version index %s: %v", name, err)
	}
	return map[string][]string{
		SectionResource:  slices.Sorted(maps.Keys(ix.resources)),
		SectionData:      slices.Sorted(maps.Keys(ix.data)),
		SectionEphemeral: slices.Sorted(maps.Keys(ix.ephemeral)),
	}, nil
}
