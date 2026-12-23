package lang

import "sort"

// Joins holds, for each reference, unresolved reference and fact of a Result,
// the position in Result.Symbols it joins to, or -1 when no one symbol is
// known. Positions index the sorted arrays the Result exports, so they join
// rows exactly where Keys repeat (two Go init functions in one file share a
// Key, and one-line overloads share Key and span). Each slice has one entry
// per element of the array it describes.
type Joins struct {
	// ReferenceTo is the position of the one same-file symbol whose Key or
	// Name equals the reference's To: the symbol its ToKey names. -1 when
	// ToKey is empty. It is a name match inside one file, not proof that the
	// target lives there.
	ReferenceTo []int
	// ReferenceFrom is the position of the referencing symbol. For a code
	// reference it is the symbol of the node that makes it, so it is never
	// -1. For a reference a document reader declared by an entity's name, it
	// is the one symbol with that Name, and -1 when none or several have it.
	ReferenceFrom []int
	// UnresolvedFrom is, for each unresolved reference, the one symbol whose
	// Name is the entity that makes it, -1 when none or several.
	UnresolvedFrom []int
	// FactEntity is, for each fact, the one symbol whose Name is the fact's
	// entity, -1 when none or several.
	FactEntity []int
	// BodyTokenCounts holds the normalized Go or Python body count at each sorted
	// symbol position. Zero means absent. Nil when no body count was read.
	BodyTokenCounts []int `json:"body_token_counts,omitempty"`
}

// origin is where fill took an element from: the node whose symbol makes it
// (node >= 0), or the entity name a document reader gave (node -1).
type origin struct {
	node int
	name string
}

// joinSeed records the origin of each reference, unresolved reference and
// fact in fill's order, before the sort. symbol0 is the position of the first
// node's symbol: node n is the symbol at symbol0+n before the sort.
type joinSeed struct {
	symbol0    int
	refs       []origin
	unresolved []origin
	facts      []origin
	bodyTokens []int
}

func newJoinSeed(res *Result) *joinSeed {
	s := &joinSeed{symbol0: len(res.Symbols)}
	none := origin{node: -1}
	for range res.References {
		s.refs = append(s.refs, none)
	}
	for range res.Unresolved {
		s.unresolved = append(s.unresolved, none)
	}
	for range res.Facts {
		s.facts = append(s.facts, none)
	}
	return s
}

// sortPerms holds, for each sorted array, perm[i]: the position before the
// sort of the element the sort put at i.
type sortPerms struct {
	symbols, references, unresolved, facts []int
}

type permSorter[T any] struct {
	s    []T
	p    []int
	less func(a, b T) bool
}

func (x permSorter[T]) Len() int           { return len(x.s) }
func (x permSorter[T]) Less(i, j int) bool { return x.less(x.s[i], x.s[j]) }
func (x permSorter[T]) Swap(i, j int) {
	x.s[i], x.s[j] = x.s[j], x.s[i]
	x.p[i], x.p[j] = x.p[j], x.p[i]
}

// stableWithPerm sorts s stably by less and returns where each element came
// from. A stable sort has one output for one input, so the order is the one
// sort.SliceStable gives.
func stableWithPerm[T any](s []T, less func(a, b T) bool) []int {
	p := make([]int, len(s))
	for i := range p {
		p[i] = i
	}
	sort.Stable(permSorter[T]{s, p, less})
	return p
}

// setJoins computes Joins on the sorted arrays. seed is fill's record, nil for
// a native extractor, whose references name their source by Key: a native
// element then joins the one symbol with that Key, and none when several share it.
func (res *Result) setJoins(seed *joinSeed, p sortPerms) {
	pos := make([]int, len(res.Symbols)) // position before the sort -> after
	byKey := map[string][]int{}
	byName := map[string][]int{}
	for i, old := range p.symbols {
		pos[old] = i
		s := res.Symbols[i]
		byKey[s.Key] = append(byKey[s.Key], i)
		byName[s.Name] = append(byName[s.Name], i)
	}
	one := func(xs ...[]int) int {
		seen := -1
		for _, x := range xs {
			for _, j := range x {
				if seen >= 0 && seen != j {
					return -1
				}
				seen = j
			}
		}
		return seen
	}
	at := func(seeds []origin, old int, key string) int {
		if seed == nil || old >= len(seeds) {
			if key == "" {
				return -1
			}
			return one(byKey[key])
		}
		o := seeds[old]
		switch {
		case o.node >= 0 && seed.symbol0+o.node < len(pos):
			return pos[seed.symbol0+o.node]
		case o.name != "":
			return one(byName[o.name])
		}
		return -1
	}
	var refs, unresolved, facts []origin
	if seed != nil {
		refs, unresolved, facts = seed.refs, seed.unresolved, seed.facts
	}
	j := &Joins{
		ReferenceTo:    make([]int, len(res.References)),
		ReferenceFrom:  make([]int, len(res.References)),
		UnresolvedFrom: make([]int, len(res.Unresolved)),
		FactEntity:     make([]int, len(res.Facts)),
	}
	if seed != nil && len(seed.bodyTokens) > 0 {
		j.BodyTokenCounts = make([]int, len(res.Symbols))
		for node, count := range seed.bodyTokens {
			j.BodyTokenCounts[pos[seed.symbol0+node]] = count
		}
	}
	for i, r := range res.References {
		j.ReferenceTo[i] = -1
		if r.ToKey != "" {
			j.ReferenceTo[i] = one(byKey[r.To], byName[r.To])
		}
		j.ReferenceFrom[i] = at(refs, p.references[i], r.From)
	}
	for i, u := range res.Unresolved {
		j.UnresolvedFrom[i] = at(unresolved, p.unresolved[i], u.From)
	}
	for i, f := range res.Facts {
		j.FactEntity[i] = at(facts, p.facts[i], f.Entity)
	}
	res.Joins = j
}
