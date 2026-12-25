package boundaries

import (
	"cmp"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goarchive"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goruntime"
)

const withheld = "***"

// FileDeps can also be assembled by callers. Apply the dependency contract's
// identity and redaction rules before using those records as evidence.
var (
	dependencyPath      = regexp.MustCompile(`^[A-Za-z0-9._@+~ -]+(/[A-Za-z0-9._@+~ -]+)*$`)
	dependencyExternal  = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}:@?[A-Za-z0-9._+~-]+(:[0-9]+/|/)?[A-Za-z0-9._+~/\-]*$`)
	invalidExternalPart = regexp.MustCompile(`^repo:|//|/$|[:/]\.\.?(/|$)`)
	dependencyVersion   = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._+!~-]*|sha(256|384|512):[0-9A-Fa-f]+)$`)
)

func validDependencyPath(name string) bool {
	return len(name) <= 512 && name != "." && fs.ValidPath(name) && dependencyPath.MatchString(name)
}

func safeOperand(raw string) string {
	switch raw {
	case "", ".", withheld:
		return raw
	}
	if validDependencyPath(raw) && !strings.Contains(raw, " ") {
		return raw
	}
	return withheld
}

// checkedFiles leaves unsafe identities out of the evidence. If a file path
// is malformed, its scope is unknowable, so every rule discloses the gap.
func checkedFiles(files []deps.FileDeps) ([]deps.FileDeps, bool) {
	checked := make([]deps.FileDeps, 0, len(files))
	unknownScope := false
	for _, file := range files {
		if !validDependencyPath(file.Path) {
			unknownScope = true
			continue
		}
		goImportsComplete := file.Dialect == "go" && slices.Contains(file.CompleteKinds, deps.KindImport)
		file.Complete = (file.Measured || file.Trusted) && (file.Complete && len(file.Unknowns) == 0 || goImportsComplete)
		if file.Dialect != "" && !ruleID.MatchString(file.Dialect) {
			file.Dialect = ""
			file.Complete = false
		}
		var imports []deps.Edge
		for _, edge := range file.Edges {
			if edge.Implied {
				// An implied edge is no written import: a rule cannot be satisfied by
				// removing it. Only the membership shape is exempt. A record that
				// carries a written operand, line or an unrelated target is not
				// membership evidence, so the file cannot be judged complete.
				if !validImplied(edge, file.Path, file.Dialect) {
					file.Complete = false
				}
				continue
			}
			if edge.Kind != deps.KindImport {
				continue
			}
			if !validImport(edge, file.Path, file.SuppliedResolver) || (edge.Resolution == deps.ResolvedRuntime && file.Dialect != "go") {
				file.Complete = false
				continue
			}
			edge.Raw = safeOperand(edge.Raw)
			imports = append(imports, edge)
		}
		file.Edges = imports
		file.Unknowns = checkedUnknowns(file.Path, file.Unknowns)
		checked = append(checked, file)
	}
	return checked, unknownScope
}

// validImplied reports the one shape the reader emits for package membership:
// no operand, line zero, a builtin file edge from a .py file to a canonical
// (path.Clean(to) == to) ancestor package initializer. validDependencyPath
// (fs.ValidPath) is the real guard against dot and empty segments; the Clean
// check is defense in depth and no control can tell it apart.
func validImplied(edge deps.Edge, file, dialect string) bool {
	if validJSXRuntime(edge, file, dialect) {
		return true
	}
	return (dialect == "" || dialect == "python") && path.Ext(file) == ".py" && edge.To != file && edge.From == file && edge.Kind == deps.KindImport && edge.Resolution == deps.ResolvedFile &&
		edge.Provenance == deps.ProvenanceBuiltin && edge.Raw == "" && edge.Line == 0 && edge.Version == "" &&
		path.Clean(edge.To) == edge.To && path.Base(edge.To) == "__init__.py" && validDependencyPath(edge.To) &&
		path.Dir(edge.To) != "." && strings.HasPrefix(file, path.Dir(edge.To)+"/")
}

// validJSXRuntime reports the import the compiler writes for the JSX of a file.
func validJSXRuntime(edge deps.Edge, file, dialect string) bool {
	switch path.Ext(file) {
	case ".tsx", ".jsx", ".js", ".mjs", ".cjs":
	default:
		return false
	}
	return (dialect == "" || dialect == "typescript" || dialect == "javascript") && edge.From == file &&
		edge.Kind == deps.KindImport && edge.Line == 0 && edge.Provenance == deps.ProvenanceBuiltin &&
		(strings.HasSuffix(edge.Raw, "/jsx-runtime") || strings.HasSuffix(edge.Raw, "/jsx-dev-runtime"))
}

func validImport(edge deps.Edge, file string, resolverDisclosed bool) bool {
	if edge.From != file || edge.Line < 0 {
		return false
	}
	switch edge.Provenance {
	case deps.ProvenanceBuiltin, deps.ProvenancePack, deps.ProvenanceExtension, deps.ProvenanceDeclared:
	default:
		return false
	}
	switch edge.Resolution {
	case deps.ResolvedFile:
		return edge.Version == "" && validDependencyPath(edge.To)
	case deps.ResolvedDirectory:
		return edge.Version == "" && (edge.To == "." || validDependencyPath(edge.To))
	case deps.ResolvedRuntime:
		return edge.Version == "" && goruntime.ContainsTarget(edge.To) &&
			(edge.Provenance == deps.ProvenanceBuiltin || edge.Provenance == deps.ProvenanceDeclared ||
				(edge.Provenance == deps.ProvenanceExtension && resolverDisclosed))
	case deps.ResolvedExternal:
		if len(edge.To) > 512 || len(edge.Version) > 512 ||
			!dependencyExternal.MatchString(edge.To) || invalidExternalPart.MatchString(edge.To) ||
			(edge.Version != "" && !dependencyVersion.MatchString(edge.Version)) {
			return false
		}
		return !goarchive.IsPinnedTarget(edge.To, edge.Version) ||
			(goarchive.AdmitsTarget(edge.To, edge.Version) && (edge.Provenance != deps.ProvenanceExtension || resolverDisclosed))
	default:
		return false
	}
}

func checkedUnknowns(file string, in []deps.Unknown) []deps.Unknown {
	out := make([]deps.Unknown, 0, len(in))
	for _, unknown := range in {
		switch unknown.Code {
		case deps.UnknownDynamicImport, deps.UnknownComputedPath, deps.UnknownUnresolvedAlias, deps.UnknownMissingConfig,
			deps.UnknownUnboundedGlob, deps.UnknownUnsupportedConstruct, deps.UnknownParseError, deps.UnknownUnmeasuredReader,
			deps.UnknownExternalUnpinned, deps.UnknownReadLimit, deps.UnknownOutsideTree, deps.UnknownConfigExtendsUnread:
		default:
			continue
		}
		sources := make([]deps.DecidableBy, 0, len(unknown.DecidableBy))
		for _, source := range unknown.DecidableBy {
			switch source {
			case deps.DecideToolchain, deps.DecideLockfile, deps.DecideConfigFile, deps.DecideObservation, deps.DecideDeclaration:
				sources = append(sources, source)
			}
		}
		slices.Sort(sources)
		out = append(out, deps.Unknown{
			From: file, Code: unknown.Code, Raw: safeOperand(unknown.Raw), Line: max(0, unknown.Line), DecidableBy: sources,
		})
	}
	slices.SortFunc(out, compareUnknowns)
	return out
}

func compareUnknowns(a, b deps.Unknown) int {
	return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Code, b.Code), cmp.Compare(a.Raw, b.Raw),
		slices.Compare(a.DecidableBy, b.DecidableBy))
}

func compareUnverified(a, b UnverifiedFile) int {
	return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Dialect, b.Dialect), compareFlag(a.Measured, b.Measured),
		compareFlag(a.Trusted, b.Trusted), slices.CompareFunc(a.Unknowns, b.Unknowns, compareUnknowns))
}

func compareFlag(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return 1
	default:
		return -1
	}
}
