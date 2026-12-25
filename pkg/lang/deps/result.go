package deps

import (
	"cmp"
	"context"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goarchive"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goruntime"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/rustruntime"
)

type admission uint8

const (
	unmeasured admission = iota
	measured
	detectOnly
)

// Only preregistered dialect readings set this table. The Go fixture is a
// control of the grading instrument and supplies no admission.
var admissions = map[string]admission{}

const maxIdentityBytes = 512

var (
	pathToken     = regexp.MustCompile(`^[A-Za-z0-9._@+~ -]+(/[A-Za-z0-9._@+~ -]+)*$`)
	dialectToken  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	externalToken = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}:@?[A-Za-z0-9._+~-]+(:[0-9]+/|/)?[A-Za-z0-9._+~/\-]*$`)
	externalBad   = regexp.MustCompile(`^repo:|//|/$|[:/]\.\.?(/|$)`)
	versionToken  = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._+!~-]*|sha(256|384|512):[0-9A-Fa-f]+)$`)
)

// validPath is the written-operand grammar: import specifiers, include and
// embed operands, and the other names a source file spells. It never decides
// whether a tracked tree path may be read; validTreePath does (LX-63).
func validPath(s string) bool {
	return s != "." && len(s) <= maxIdentityBytes && fs.ValidPath(s) && pathToken.MatchString(s)
}

// validTreePath admits a tracked path as literal data: valid UTF-8, no
// control character (Unicode category Cc: C0, U+007F and C1), no empty, "." or ".."
// component, within the identity length limit. Nothing else is refused by
// name. Every validPath name is a validTreePath name.
func validTreePath(s string) bool {
	return s != "." && len(s) <= maxIdentityBytes && fs.ValidPath(s) && utf8.ValidString(s) &&
		strings.IndexFunc(s, unicode.IsControl) < 0
}

// operandChars reports whether a written operand uses only the characters
// of the written-operand grammar, so a join with a literal tree directory
// keeps the operand's own grammar.
func operandChars(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool {
		return !('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9' || strings.ContainsRune("._@+~ -/", r))
	}) < 0
}

func validDialect(s string) bool { return dialectToken.MatchString(s) }

func validExternal(s string) bool {
	return len(s) <= maxIdentityBytes && externalToken.MatchString(s) && !externalBad.MatchString(s)
}

func safeRaw(s string) string {
	if s == "" || s == "." || (validPath(s) && !strings.Contains(s, " ")) {
		return s
	}
	return "***"
}

func validKind(kind Kind) bool {
	switch kind {
	case KindImport, KindInclude, KindEmbed, KindBuildInput, KindExec, KindConfigRef:
		return true
	}
	return false
}

func validEdge(e Edge) bool {
	if !validKind(e.Kind) || e.Line < 0 {
		return false
	}
	switch e.Resolution {
	case ResolvedFile:
		return e.Version == "" && validTreePath(e.To)
	case ResolvedDirectory:
		return e.Version == "" && (validTreePath(e.To) || e.To == ".")
	case ResolvedExternal:
		return validExternal(e.To) && len(e.Version) <= maxIdentityBytes &&
			(e.Version == "" || versionToken.MatchString(e.Version))
	case ResolvedRuntime:
		return e.Version == "" && (goruntime.ContainsTarget(e.To) || rustruntime.ContainsTarget(e.To) || nodeRuntimeTarget(e.To))
	case ResolvedUnknown:
		return e.To == "" && e.Version == ""
	}
	return false
}

// nodeRuntimeTarget accepts any valid node: spelling. That namespace can never
// name a tree file, so no pinned inventory is needed.
func nodeRuntimeTarget(to string) bool {
	return strings.HasPrefix(to, "node:") && validExternal(to)
}

func runtimeOfDialect(dialect, to string) bool {
	switch dialect {
	case "go":
		return goruntime.ContainsTarget(to)
	case "rust":
		return rustruntime.ContainsTarget(to)
	case "javascript", "typescript", "html":
		// A page holds the imports of its inline modules.
		return nodeRuntimeTarget(to)
	}
	return false
}

func validUnknownCode(c UnknownCode) bool {
	switch c {
	case UnknownDynamicImport, UnknownComputedPath, UnknownUnresolvedAlias, UnknownMissingConfig, UnknownUnboundedGlob,
		UnknownUnsupportedConstruct, UnknownParseError, UnknownUnmeasuredReader, UnknownExternalUnpinned, UnknownReadLimit,
		UnknownOutsideTree, UnknownConfigExtendsUnread:
		return true
	}
	return false
}

func validEvidence(s DecidableBy) bool {
	switch s {
	case DecideToolchain, DecideLockfile, DecideConfigFile, DecideObservation, DecideDeclaration:
		return true
	}
	return false
}

type unknownSite uint8

const (
	otherUnknownSite unknownSite = 1 << iota
	goMembershipUnknownSite
	goInertDirectiveUnknownSite
	goConfiguredHeaderUnknownSite
)

type result struct {
	FileDeps
	unknownSites unknownSite
	// buildTagged marks every edge added from here on: the source file is one
	// that not every build includes.
	buildTagged bool
	// into, when set, takes what is read from a script inside a page, at its
	// lines there. base is the line of the script, and line 0 means that line.
	into *result
	base int
}

func newResult(file, dialect string) result {
	return result{FileDeps: FileDeps{Path: file, Dialect: dialect, Edges: []Edge{}, Unknowns: []Unknown{}}}
}

func (f *result) addEdge(e Edge) {
	if f.into != nil {
		e.Line = f.base + max(e.Line, 1) - 1
		f.into.addEdge(e)
		return
	}
	switch e.Provenance {
	case ProvenanceBuiltin, ProvenancePack, ProvenanceExtension, ProvenanceDeclared:
	default:
		f.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Line: e.Line})
		return
	}
	if !validEdge(e) || (e.Resolution == ResolvedRuntime &&
		(!runtimeOfDialect(f.Dialect, e.To) ||
			(e.Provenance == ProvenancePack || (e.Provenance == ProvenanceExtension && f.Dialect != "go")))) {
		f.addUnknown(Unknown{Code: UnknownUnsupportedConstruct, Line: e.Line})
		return
	}
	if e.Resolution == ResolvedExternal && goarchive.IsPinnedTarget(e.To, e.Version) &&
		!goarchive.AdmitsTarget(e.To, e.Version) {
		f.addUnknown(Unknown{Code: UnknownUnresolvedAlias, Raw: e.Raw, Line: e.Line,
			DecidableBy: []DecidableBy{DecideToolchain}})
		return
	}
	e.From, e.Raw = f.Path, safeRaw(e.Raw)
	e.BuildTagged = e.BuildTagged || f.buildTagged
	e.PackageURL, e.PackageWithheld = "", ""
	if e.Resolution == ResolvedExternal {
		e.PackageURL, e.PackageWithheld = ReadPackageURL(e.To, e.Version)
	}
	f.Edges = append(f.Edges, e)
	if e.Resolution == ResolvedExternal && e.Version == "" {
		f.addUnknown(Unknown{Code: UnknownExternalUnpinned, Line: e.Line, Raw: e.Raw,
			DecidableBy: []DecidableBy{DecideLockfile, DecideConfigFile}})
	}
}

func (f *result) addUnknown(u Unknown) {
	f.addUnknownFrom(u, otherUnknownSite)
}

func (f *result) addUnknownFrom(u Unknown, site unknownSite) {
	if f.into != nil {
		u.Line = f.base + max(u.Line, 1) - 1
		f.into.addUnknownFrom(u, site)
		return
	}
	// Track every emission, including unknowns a later pass removes or deduplicates.
	f.unknownSites |= site
	u.From, u.Line = f.Path, max(0, u.Line)
	sources := []DecidableBy{}
	if !validUnknownCode(u.Code) {
		u.Code, u.Raw = UnknownUnsupportedConstruct, ""
	} else {
		u.Raw = safeRaw(u.Raw)
		if (u.Code == UnknownDynamicImport || u.Code == UnknownComputedPath) && u.Raw != "" {
			u.Raw = "***"
		}
		for _, source := range u.DecidableBy {
			if validEvidence(source) {
				sources = append(sources, source)
			}
		}
	}
	slices.Sort(sources)
	u.DecidableBy = slices.Compact(sources)
	f.Unknowns = append(f.Unknowns, u)
}

func (f *result) finish(state admission, known, trust bool) {
	f.Measured = known && state == measured
	f.Trusted = known && state == unmeasured && trust
	if !known {
		f.addUnknown(Unknown{Code: UnknownUnsupportedConstruct})
	}
	if !f.Measured && !f.Trusted {
		f.addUnknown(Unknown{Code: UnknownUnmeasuredReader})
	}
	f.Complete = len(f.Unknowns) == 0 && (f.Measured || f.Trusted)

	slices.SortFunc(f.Edges, compareEdges)
	f.Edges = slices.Compact(f.Edges)
	slices.SortFunc(f.Unknowns, compareUnknowns)
	f.Unknowns = slices.CompactFunc(f.Unknowns, func(a, b Unknown) bool { return compareUnknowns(a, b) == 0 })
}

func compareEdges(a, b Edge) int {
	return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Raw, b.Raw),
		cmp.Compare(a.Resolution, b.Resolution), cmp.Compare(a.To, b.To),
		cmp.Compare(a.Version, b.Version), cmp.Compare(a.Provenance, b.Provenance),
		compareBool(a.Implied, b.Implied), compareBool(a.BuildTagged, b.BuildTagged))
}

func compareUnknowns(a, b Unknown) int {
	return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Code, b.Code),
		cmp.Compare(a.Raw, b.Raw), slices.Compare(a.DecidableBy, b.DecidableBy))
}

func (f *result) resolveExtension(ctx context.Context, resolver Resolver, req ResolveRequest) {
	f.SuppliedResolver = true
	resolved := resolver.Resolve(ctx, req)
	requiresUnknown := len(resolved.Edges) == 0
	for _, e := range resolved.Edges {
		// Only the reader's own package-membership walk may mark an edge implied.
		e.Line, e.Raw, e.Provenance, e.Implied = req.Line, req.Raw, ProvenanceExtension, false
		requiresUnknown = requiresUnknown || e.Resolution == ResolvedUnknown
		if validEdge(e) && (e.Resolution == ResolvedFile || e.Resolution == ResolvedDirectory) {
			info, err := fs.Stat(req.Repo, e.To)
			if err != nil || (e.Resolution == ResolvedFile && !info.Mode().IsRegular()) ||
				(e.Resolution == ResolvedDirectory && !info.IsDir()) {
				requiresUnknown = true
				continue
			}
		}
		f.addEdge(e)
	}
	if resolved.Unknown != nil {
		u := *resolved.Unknown
		u.Line, u.Raw = req.Line, req.Raw
		f.addUnknown(u)
	} else if requiresUnknown {
		f.addUnknown(Unknown{Code: UnknownUnresolvedAlias, Raw: req.Raw, Line: req.Line})
	}
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	}
	return 1
}
