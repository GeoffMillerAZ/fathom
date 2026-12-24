package callgraph

import (
	"slices"
	"sync"

	"github.com/geoffmilleraz/fathom/internal/core"
)

// defaultCacheCapacity is how many services' graphs one cache keeps. Eight
// is a fleet's worth of hot services, not a memory budget derived from
// measurement: the entry that matters is the one for the service the current
// session is working in, and the LRU exists so a fleet-wide sweep cannot
// pin every service's graph in the daemon at once.
const defaultCacheCapacity = 8

// CachedCallGraph memoizes built graphs per (service, store watermark)
// (bench-pyramid BP-28, invariant I21).
//
// The watermark is the STORE's, not the tree's: it changes on every ingest
// and only on an ingest, so a hit can never serve a graph built from
// observations the store has since replaced. A miss on a service whose
// watermark moved EVICTS the stale entry rather than keeping both — a graph
// is derived data with exactly one correct version, and holding the previous
// ingest's copy would make "which graph answered" a question the caller
// cannot see. That eviction is the whole of I21's "never across ingests".
//
// Why it exists: impact.BlastRadiusWithTypedEdges rebuilt the entire call
// graph on every call, which on this repository's ~10.6k symbols cost ~9.7s
// per blast_radius query (the L0 self oracle's first run, docs/bench/
// README.md). Nothing about that work is per-query.
//
// Safe for concurrent use. A *Graph handed out by Graph() is READ-ONLY for
// the caller: it is shared with every other holder of the same watermark, so
// AddTypedEdges on it would mutate an answer someone else is reading.
type CachedCallGraph struct {
	mu  sync.Mutex
	cap int
	// entries is ordered least-recently-used first. A linear scan over at
	// most cap entries is cheaper than the map+list bookkeeping an O(1) LRU
	// needs at this size.
	entries []cacheEntry
	hits    int
	misses  int
}

type cacheEntry struct {
	service   string
	watermark string
	graph     *Graph
}

// NewCachedCallGraph returns a cache holding at most capacity services'
// graphs. A capacity of zero or less uses the default (8).
func NewCachedCallGraph(capacity int) *CachedCallGraph {
	if capacity <= 0 {
		capacity = defaultCacheCapacity
	}
	return &CachedCallGraph{cap: capacity}
}

// Graph returns the memoized graph for (service, watermark), calling build
// exactly once per distinct pair. An EMPTY watermark is never cached: the
// caller could not name the ingest its nodes came from, so there is no key
// under which a later hit would be honest — build runs and the result is
// handed back uncached.
func (c *CachedCallGraph) Graph(service, watermark string, build func() *Graph) *Graph {
	if c == nil || watermark == "" {
		return build()
	}
	c.mu.Lock()
	for i, e := range c.entries {
		if e.service != service {
			continue
		}
		if e.watermark == watermark {
			// Hit: promote to most-recently-used.
			c.entries = append(append(c.entries[:i:i], c.entries[i+1:]...), e)
			c.hits++
			c.mu.Unlock()
			return e.graph
		}
		// Same service, different watermark: the store was re-ingested.
		// Drop the stale graph before building the new one.
		c.entries = append(c.entries[:i:i], c.entries[i+1:]...)
		break
	}
	c.misses++
	c.mu.Unlock()

	g := build()

	c.mu.Lock()
	defer c.mu.Unlock()
	// Re-check: a concurrent caller may have inserted the same key while
	// build ran. Prefer the entry already published so every holder of this
	// watermark shares one graph.
	for i, e := range c.entries {
		if e.service == service && e.watermark == watermark {
			c.entries = append(append(c.entries[:i:i], c.entries[i+1:]...), e)
			return e.graph
		}
	}
	c.entries = append(c.entries, cacheEntry{service: service, watermark: watermark, graph: g})
	if len(c.entries) > c.cap {
		c.entries = c.entries[len(c.entries)-c.cap:]
	}
	return g
}

// Invalidate drops any memoized graph for service. Callers that KNOW an
// ingest just happened need not wait for the watermark comparison.
func (c *CachedCallGraph) Invalidate(service string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	kept := c.entries[:0]
	for _, e := range c.entries {
		if e.service != service {
			kept = append(kept, e)
		}
	}
	c.entries = kept
}

// Clear drops every memoized graph (the tenancy ladder's refuse rung,
// RT-34). A build in flight still returns its graph to its caller.
func (c *CachedCallGraph) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.entries = nil
	c.mu.Unlock()
}

// InvalidatePackage (SU-4, docs/plans/substrate.md §A, ADR-041 decision 3)
// is Invalidate's package-granular sibling: when service's watermark
// changed for a reason that only ever touches ONE Go package's worth of
// data — typed edges reloaded for that package (internal/fusion/
// typedcalls.go), or one file's observations/syntax edges re-ingested
// (SU-5's ReingestFile) — the memoized graph is PATCHED in place
// (Graph.ReplacePackage) instead of dropped, so the next Graph() call for
// the SAME (service, watermark) key is still a cache hit and never pays a
// full Build.
//
// newNodes is the package's complete new node set (nil when only typed
// edges changed — SU-4's typedcalls.go wiring — leaving syntax nodes/edges
// untouched); typedEdges is the package's complete new typed-edge set (nil
// when only syntax data changed — SU-5's ReingestFile wiring, which
// explicitly leaves typed edges as they are). A no-op when no graph is
// cached for service at all — there is nothing to patch, and the next
// Graph() call will build fresh from current data regardless.
func (c *CachedCallGraph) InvalidatePackage(service, pkg string, newNodes []core.SymbolNode, typedEdges []core.Edge) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.service != service {
			continue
		}
		c.entries[i].graph = e.graph.ReplacePackage(pkg, newNodes, typedEdges)
		return
	}
}

// Has reports whether a graph is memoized for service under ANY watermark —
// the question a package-scoped patch asks before paying to list a
// package's nodes: with nothing cached there is nothing to patch, and the
// next Graph() call builds fresh from current data regardless.
func (c *CachedCallGraph) Has(service string) bool {
	if c == nil {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.entries {
		if e.service == service {
			return true
		}
	}
	return false
}

// Stats reports the cache's size and its process-lifetime hit/miss counts —
// the numbers that say whether the memo is doing anything, rather than an
// assurance that it is.
func (c *CachedCallGraph) Stats() (entries, hits, misses int) {
	if c == nil {
		return 0, 0, 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries), c.hits, c.misses
}

// BuildBoth is the build function most callers want under a cache: the
// syntax graph plus the typed pass's edges, exactly what
// impact.BlastRadiusWithTypedEdges and the find_callers depth annotation
// walk today.
func BuildBoth(nodes []core.SymbolNode, typed []core.Edge) *Graph {
	g := Build(nodes)
	if len(typed) > 0 {
		AddTypedEdges(g, typed)
	}
	return g
}

// WithTypedEdges clones the completed graph and adds typed edges to the clone.
// The receiver remains immutable for readers holding the published syntax graph.
// Node payloads are immutable; adjacency slices and every mutable map are copied.
func (g *Graph) WithTypedEdges(typed []core.Edge) *Graph {
	ng := &Graph{
		packagePatched: g.packagePatched,
		nodes:          cloneNodes(g.nodes),
		callees:        cloneAdjacency(g.callees),
		callers:        cloneAdjacency(g.callers),
		byName:         cloneStrMap(g.byName),
		byPkgName:      cloneStrMap(g.byPkgName),
		byDirName:      cloneStrMap(g.byDirName),
		byNameAll:      cloneAdjacency(g.byNameAll),
		bySuffix:       cloneSuffixMap(g.bySuffix),
		byDotSuffix:    cloneSuffixMap(g.byDotSuffix),
		edgeKind:       cloneEdgeKindMap(g.edgeKind),
		typedFiles:     cloneBoolMap(g.typedFiles),
		typedDirs:      cloneBoolMap(g.typedDirs),
	}
	// These helpers predate this path and turn nil into an empty map. Keep
	// optional maps nil until the typed pass populates them, just as Build does.
	if g.dispatchOut != nil {
		ng.dispatchOut = cloneIntMap(g.dispatchOut)
	}
	if g.testStartup != nil {
		ng.testStartup = cloneBoolMap(g.testStartup)
	}
	if g.instantiates != nil {
		ng.instantiates = cloneAdjacency(g.instantiates)
	}
	AddTypedEdges(ng, typed)
	return ng
}

// CanReuseSyntax requires an unpatched syntax graph with exactly the supplied
// snapshot's node values. A watermark alone cannot identify a generation while
// a package refresh publishes its snapshot and graphs separately. Reverse input
// order preserves Build's last-observation-wins rule for duplicate keys.
func (g *Graph) CanReuseSyntax(nodes []core.SymbolNode) bool {
	if g == nil || g.packagePatched || len(nodes) < len(g.nodes) {
		return false
	}
	seen := make(map[string]struct{}, len(g.nodes))
	for i := len(nodes) - 1; i >= 0; i-- {
		n := nodes[i]
		key := n.Key()
		if _, ok := seen[key]; ok {
			continue
		}
		old, ok := g.nodes[key]
		if !ok || !sameSymbolNode(old, n) {
			return false
		}
		seen[key] = struct{}{}
	}
	return len(seen) == len(g.nodes)
}

func sameSymbolNode(a, b core.SymbolNode) bool {
	return a.Service == b.Service && a.Package == b.Package && a.Name == b.Name &&
		a.Kind == b.Kind && a.FilePath == b.FilePath && a.Line == b.Line && a.EndLine == b.EndLine &&
		a.Signature == b.Signature && a.Tier == b.Tier && a.Complexity == b.Complexity &&
		a.ToolKind == b.ToolKind && (a.Calls == nil) == (b.Calls == nil) && slices.Equal(a.Calls, b.Calls)
}

// WithPackagePatch is the memo's copy-on-write package patch, with provenance
// that prevents its approximation from seeding a formerly fresh combined load.
// ReplacePackage and its existing approximation contract remain unchanged.
func (g *Graph) WithPackagePatch(pkg string, nodes []core.SymbolNode, typed []core.Edge) *Graph {
	ng := g.ReplacePackage(pkg, nodes, typed)
	ng.packagePatched = true
	return ng
}
