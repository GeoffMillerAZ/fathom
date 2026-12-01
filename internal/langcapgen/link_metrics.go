package langcapgen

import "fmt"

func resolvedLinkSitesCoverage(reading []byte, pattern string) (*coverage, string, error) {
	counts, err := namedCounts(reading, pattern, "resolved", "sites", "unknown", "ungraded", "disagreed")
	if err != nil {
		return nil, "", err
	}
	resolved, sites, unknown, ungraded, disagreed := counts[0], counts[1], counts[2], counts[3], counts[4]
	// Subtract in order so malformed counts cannot overflow the sum.
	if sites <= 0 || resolved > sites || unknown > sites-resolved ||
		ungraded > sites-resolved-unknown || disagreed != sites-resolved-unknown-ungraded {
		return nil, "", fmt.Errorf("invalid resolved link counts")
	}
	residue := fmt.Sprintf(" Remaining link sites: %d unknown, %d ungraded, %d disagreed.", unknown, ungraded, disagreed)
	return &coverage{"resolved_link_sites", resolved, sites, float64(resolved) / float64(sites), ""}, residue, nil
}
