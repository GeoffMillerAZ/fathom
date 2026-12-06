package deps

import (
	"cmp"
	"maps"
	"path"
	"slices"
)

// NeedsExposure counts the provider's checked entries and written Go names.
type NeedsExposure struct {
	Totals           *NeedsExposureTotals       `json:"totals,omitempty"`
	Directories      []NeedsExposureDirectory   `json:"directories,omitempty"`
	DeclaredByReason []NeedsExposureDeclaration `json:"declared_by_reason,omitempty"`
	GoPackages       []NeedsGoPackageExposure   `json:"go_packages,omitempty"`
	// Withheld is NeedsUnproven when the check cannot account for the tree.
	Withheld string `json:"withheld,omitempty"`
}

// NeedsExposureCount splits non-link entries from their regular-file bytes.
type NeedsExposureCount struct {
	Files int   `json:"files"`
	Bytes int64 `json:"bytes"`
}

// NeedsExposureProof counts entries under the first step kind of their
// kept chain, "declared", or "unexplained".
type NeedsExposureProof struct {
	Proof string `json:"proof"`
	NeedsExposureCount
}

// NeedsExposureTotals counts one directory or the entire provider.
// Symlinks are listed apart, with no bytes and no proof class.
type NeedsExposureTotals struct {
	NeedsExposureCount
	Symlinks int                  `json:"symlinks"`
	ByProof  []NeedsExposureProof `json:"by_proof"`
}

// NeedsExposureDirectory groups files directly inside Directory, a slash
// path relative to the tree root. ChainLength and ChainStart describe its
// shortest kept chain, with ties broken by the kept file's path.
type NeedsExposureDirectory struct {
	Directory string `json:"directory"`
	NeedsExposureTotals
	ChainLength int    `json:"chain_length,omitempty"`
	ChainStart  string `json:"chain_start,omitempty"`
}

// NeedsExposureDeclaration counts declared entries sharing an exact reason.
type NeedsExposureDeclaration struct {
	Reason string `json:"reason"`
	NeedsExposureCount
}

const (
	needsExposureDeclared    = "declared"
	needsExposureUnexplained = "unexplained"
)

type needsExposureBreakdown struct {
	NeedsExposureCount
	symlinks int
	proofs   map[string]NeedsExposureCount
}

func (c *NeedsExposureCount) add(size int64) {
	c.Files++
	c.Bytes += size
}

func (b *needsExposureBreakdown) add(proof string, size int64) {
	b.NeedsExposureCount.add(size)
	if b.proofs == nil {
		b.proofs = make(map[string]NeedsExposureCount)
	}
	count := b.proofs[proof]
	count.add(size)
	b.proofs[proof] = count
}

func (b *needsExposureBreakdown) unprovenBytes() int64 {
	return b.proofs[needsExposureDeclared].Bytes + b.proofs[needsExposureUnexplained].Bytes
}

func (b *needsExposureBreakdown) totals() NeedsExposureTotals {
	proofs := make([]NeedsExposureProof, 0, len(b.proofs))
	for _, proof := range slices.Sorted(maps.Keys(b.proofs)) {
		proofs = append(proofs, NeedsExposureProof{Proof: proof, NeedsExposureCount: b.proofs[proof]})
	}
	return NeedsExposureTotals{NeedsExposureCount: b.NeedsExposureCount, Symlinks: b.symlinks, ByProof: proofs}
}

type needsExposureDirectory struct {
	name string
	needsExposureBreakdown
	chain []NeedsStep
}

// buildNeedsExposure reuses the check's entries and its kept and declared
// attestations and adds qualified-name evidence from resolved Go imports.
func (n *needsRun) buildNeedsExposure(files []string, links []needsCheckLink, irregular []string, sizes map[string]int64) *NeedsExposure {
	if n.rep.Check.Verdict == NeedsUnproven {
		return &NeedsExposure{Withheld: NeedsUnproven}
	}
	groups := make(map[string]*needsExposureDirectory)
	group := func(file string) *needsExposureDirectory {
		name := path.Dir(file)
		d := groups[name]
		if d == nil {
			d = &needsExposureDirectory{name: name}
			groups[name] = d
		}
		return d
	}
	declared := make(map[string]bool, len(n.rep.Check.Declared))
	reasons := make(map[string]NeedsExposureCount)
	for _, entry := range n.rep.Check.Declared {
		declared[entry.Path] = true
		count := reasons[entry.Reason]
		count.add(sizes[entry.Path])
		reasons[entry.Reason] = count
	}
	var provider needsExposureBreakdown
	for _, file := range files {
		dir := group(file)
		proof := needsExposureUnexplained
		if kept, ok := n.kept[file]; ok {
			proof = kept.Chain[0].Kind
			// WalkDir listed the files of each directory in path order.
			if dir.chain == nil || len(kept.Chain) < len(dir.chain) {
				dir.chain = kept.Chain
			}
		} else if declared[file] {
			proof = needsExposureDeclared
		}
		size := sizes[file]
		dir.add(proof, size)
		provider.add(proof, size)
	}
	for _, file := range irregular {
		group(file).add(needsExposureUnexplained, 0)
		provider.add(needsExposureUnexplained, 0)
	}
	for _, link := range links {
		group(link.name).symlinks++
		provider.symlinks++
	}

	ranked := slices.Collect(maps.Values(groups))
	slices.SortFunc(ranked, func(a, b *needsExposureDirectory) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), cmp.Compare(b.unprovenBytes(), a.unprovenBytes()), cmp.Compare(a.name, b.name))
	})
	exposure := &NeedsExposure{
		Directories:      make([]NeedsExposureDirectory, 0, len(ranked)),
		DeclaredByReason: make([]NeedsExposureDeclaration, 0, len(reasons)),
		GoPackages:       n.buildNeedsGoPackageExposure(),
	}
	totals := provider.totals()
	exposure.Totals = &totals
	for _, dir := range ranked {
		entry := NeedsExposureDirectory{Directory: dir.name, NeedsExposureTotals: dir.totals(), ChainLength: len(dir.chain)}
		if len(dir.chain) > 0 {
			entry.ChainStart = dir.chain[0].File
		}
		exposure.Directories = append(exposure.Directories, entry)
	}
	for _, reason := range slices.Sorted(maps.Keys(reasons)) {
		exposure.DeclaredByReason = append(exposure.DeclaredByReason, NeedsExposureDeclaration{
			Reason: reason, NeedsExposureCount: reasons[reason],
		})
	}
	return exposure
}
