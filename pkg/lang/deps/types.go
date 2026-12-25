// Package deps reads direct file dependencies using a caller-supplied repository
// view. Results disclose uncertainty so consumers can widen or run when inputs
// are incomplete. The package performs no toolchain calls, closure or hashing.
package deps

import "github.com/geoffmilleraz/fathom/pkg/lang/coverage"

// Kind is the dependency construct.
type Kind string

const (
	KindImport     Kind = "import"
	KindInclude    Kind = "include"
	KindEmbed      Kind = "embed"
	KindBuildInput Kind = "build-input"
	KindExec       Kind = "exec"
	KindConfigRef  Kind = "config-ref"
)

// Resolution describes the target's identity.
type Resolution string

const (
	ResolvedFile      Resolution = "file"
	ResolvedDirectory Resolution = "directory"
	ResolvedExternal  Resolution = "external"
	ResolvedRuntime   Resolution = "runtime"
	ResolvedUnknown   Resolution = "unknown"
)

// Provenance names the provider of an edge.
type Provenance string

const (
	ProvenanceBuiltin   Provenance = "builtin"
	ProvenancePack      Provenance = "pack"
	ProvenanceExtension Provenance = "extension"
	ProvenanceDeclared  Provenance = "declared"
)

// UnknownCode gives the reason a file's dependency evidence is incomplete.
type UnknownCode string

const (
	UnknownDynamicImport        UnknownCode = "dynamic-import"
	UnknownComputedPath         UnknownCode = "computed-path"
	UnknownUnresolvedAlias      UnknownCode = "unresolved-alias"
	UnknownMissingConfig        UnknownCode = "missing-config"
	UnknownUnboundedGlob        UnknownCode = "unbounded-glob"
	UnknownUnsupportedConstruct UnknownCode = "unsupported-construct"
	UnknownParseError           UnknownCode = "parse-error"
	UnknownUnmeasuredReader     UnknownCode = "unmeasured-reader"
	// UnknownExternalUnpinned asserts an external package and needs the proof
	// that the package is absent from the tree.
	UnknownExternalUnpinned UnknownCode = "external-unpinned"
	UnknownReadLimit        UnknownCode = "read-limit"
	// UnknownOutsideTree means the reader proved that no tracked file in the
	// tree can supply the name, and makes no claim about what does. A build
	// (DecideToolchain) or a lockfile (DecideLockfile) decides it. A Python file that is not a script reads it too for
	// a standard module name that a file beside it also has, since the standard module wins.
	UnknownOutsideTree UnknownCode = "outside-tree"
	// UnknownConfigExtendsUnread names a parent of a tsconfig.json or
	// jsconfig.json that was not read, so what the file inherits is not known.
	UnknownConfigExtendsUnread UnknownCode = "config-extends-unread"
)

// DecidableBy names evidence that could resolve an unknown.
type DecidableBy string

const (
	DecideToolchain   DecidableBy = "toolchain"
	DecideLockfile    DecidableBy = "lockfile"
	DecideConfigFile  DecidableBy = "config-file"
	DecideObservation DecidableBy = "observation"
	DecideDeclaration DecidableBy = "declaration"
)

// Edge is one direct dependency. From is a repository-relative slash path. To
// is a logical repository path or an ecosystem:name ID for an external or
// runtime target. Version is populated only from a lockfile or manifest pin
// and is empty for runtime targets. Line is one-based when known and zero for
// evidence without a source line. Implied marks an edge that no statement in
// From wrote: the language runs the target because of where From sits, such
// as a Python package initializer of the file's own package. An implied edge
// has Raw empty and Line zero. A consumer that wants only written dependencies
// leaves implied edges out.
type Edge struct {
	From       string     `json:"from"`
	Kind       Kind       `json:"kind"`
	Raw        string     `json:"raw"`
	To         string     `json:"to"`
	Resolution Resolution `json:"resolution"`
	Version    string     `json:"version"`
	Line       int        `json:"line"`
	Provenance Provenance `json:"provenance"`
	Implied    bool       `json:"implied,omitempty"`
	// BuildTagged marks, under WithAnyGoBuild, an edge that some build lacks:
	// it starts at or leads to a file that not every build includes.
	BuildTagged bool `json:"build_tagged,omitempty"`
	// PackageURL and PackageWithheld are set on external edges only, exactly
	// one of them. See ReadPackageURL.
	PackageURL      string `json:"package_url,omitempty"`
	PackageWithheld string `json:"package_withheld,omitempty"`
}

// Unknown discloses missing evidence. Line is zero when no source line is
// available. An empty DecidableBy grants no trust.
type Unknown struct {
	From        string        `json:"from"`
	Code        UnknownCode   `json:"code"`
	Raw         string        `json:"raw"`
	Line        int           `json:"line"`
	DecidableBy []DecidableBy `json:"decidable_by"`
}

// FileDeps holds a file's sorted edges and unknowns, including empty arrays.
// Complete covers every edge kind and requires passing admission (Measured)
// or explicit opt-in to an unmeasured reader (Trusted), with zero unknowns.
type FileDeps struct {
	Path     string `json:"path"`
	Dialect  string `json:"dialect"`
	Measured bool   `json:"measured"`
	Trusted  bool   `json:"trusted"`
	Complete bool   `json:"complete"`
	// CompleteKinds lists the edge kinds proved complete when Complete is false.
	// Any unknown is independent of those kinds. The built-in Go reader can
	// certify imports and embeds when unknowns concern only package membership
	// or admitted inert directives.
	// The list is sorted by wire value and omitted when empty.
	CompleteKinds []Kind    `json:"complete_kinds,omitempty"`
	Edges         []Edge    `json:"edges"`
	Unknowns      []Unknown `json:"unknowns"`
	// SuppliedResolver reports that the read invoked a consumer resolver.
	SuppliedResolver bool `json:"supplied_resolver,omitempty"`
	// engineGrounds holds what a pack reader's engine said it did not read. ProjectFileCoverage reads it. It is
	// not part of the JSON document.
	engineGrounds []coverage.Code
}

// Input names a repository-relative file. A blank Dialect infers the reader
// from Path where possible.
type Input struct {
	Path    string
	Dialect string
}
