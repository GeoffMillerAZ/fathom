package deps

import (
	"context"
	"errors"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	goversion "go/version"
	"io"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang/deps/internal/goruntime"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
	"golang.org/x/mod/semver"
)

const maxPackageEntries = 4096

type goRead struct {
	ctx              context.Context
	repo             repositoryFS
	out              *result
	deferTargetStops bool
	// union and obs are the LX-67 union read (go_union.go): the "any tag"
	// constraint rule for package identity, and an observer of the unknown
	// sites. Every public read leaves them false and nil.
	union bool
	obs   *goObserver
	// anyBuild is WithAnyGoBuild. externalDir is the directory of an external
	// test whose package is there, the one directory it may import as its own.
	anyBuild    bool
	externalDir string
}

type goConfig struct {
	dir             string
	manifest        *modfile.File
	ambiguous       bool
	workspaces      []string
	vendorAmbiguous bool
	blockedModules  map[string]bool
	// vendor maps each package of vendor/modules.txt to its module. A replaced module has no version. It is nil
	// outside vendor mode.
	vendor      map[string]module.Version
	sumsLoaded  bool
	payloadSums map[module.Version]string
}

func readGo(ctx context.Context, repo repositoryFS, src []byte, resolver Resolver, out *result, deferTargetStops, anyBuild bool) {
	_, configured := repo.view.(*goBuildView)
	g := goRead{ctx: ctx, repo: repo, out: out, deferTargetStops: deferTargetStops, anyBuild: anyBuild && !configured}
	pos := token.NewFileSet()
	parsed, err := parser.ParseFile(pos, out.Path, src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		g.unknown(UnknownParseError, "", 0, DecideToolchain)
		return
	}
	dir := path.Dir(out.Path)
	name := path.Base(out.Path)
	admitted := goSomeBuild(name, src)
	// A file that no build includes reads as it does without anyBuild.
	anyFile := g.anyBuild && admitted && !goIgnoredFile(name)
	g.anyBuild = anyFile
	if ext := path.Ext(name); ext != ".go" || (goConditionalName(name) && !anyFile) {
		g.conditionalSourceUnknown("", ext == ".go" && !goIgnoredFile(name))
	}
	out.buildTagged = g.anyBuild && goTaggedFile(name, parsed)
	packageName := parsed.Name.Name
	readingTest := strings.HasSuffix(out.Path, "_test.go")
	external, externalAlways := false, false
	if base, ok := strings.CutSuffix(packageName, "_test"); ok && readingTest && admitted && !goIgnoredFile(name) {
		external, externalAlways = g.packagePresent(dir, base)
	}
	if external {
		g.externalDir = dir
	} else if readingTest && (strings.HasSuffix(packageName, "_test") || packageName == "documentation") {
		// Go can interpret a _test clause as external and ignores documentation files.
		g.unknown(UnknownUnsupportedConstruct, "", 0, DecideToolchain, DecideConfigFile)
	} else if ordinary := g.packageSources(dir, packageName, out.Path, false); readingTest && !ordinary {
		// An ordinary same-package file proves this is an internal test.
		g.unknown(UnknownUnsupportedConstruct, "", 0, DecideToolchain, DecideConfigFile)
	}
	if parsed.Name.Name == "main" {
		// Native PGO auto mode selects the profile next to the main package.
		g.optionalInput(KindBuildInput, path.Join(dir, "default.pgo"), ResolvedFile)
	}
	cfg := g.config(dir)
	var workspace *goWorkspace
	if resolver == nil && len(cfg.workspaces) == 1 && !cfg.vendorAmbiguous {
		workspace = g.workspace(cfg.workspaces[0], &cfg)
		if workspace != nil {
			for _, name := range workspace.manifests {
				g.edge(KindConfigRef, name, name, ResolvedFile, "", 0)
			}
			g.out.Unknowns = slices.DeleteFunc(g.out.Unknowns, func(u Unknown) bool {
				return u.Code == UnknownUnsupportedConstruct && u.Raw == cfg.workspaces[0] && u.Line == 0
			})
		}
	}

	hasEmbed, ownImport := false, false
	for _, spec := range parsed.Imports {
		if ctx.Err() != nil {
			return
		}
		line := pos.PositionFor(spec.Path.Pos(), false).Line
		raw, err := strconv.Unquote(spec.Path.Value)
		if raw == "C" && anyFile {
			continue
		}
		if err != nil || raw == "C" || module.CheckImportPath(raw) != nil || !validPath(raw) {
			g.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
			continue
		}
		hasEmbed = hasEmbed || raw == "embed"
		if cfg.refusesImport(raw) {
			g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain, DecideConfigFile)
			if resolver == nil {
				continue
			}
		}
		if resolver != nil {
			out.resolveExtension(ctx, resolver, ResolveRequest{
				Repo: repo, From: out.Path, Raw: raw, Kind: KindImport, Line: line,
			})
		} else if workspace != nil {
			g.resolveWorkspaceImport(&cfg, workspace, dir, raw, line)
		} else {
			g.resolveImport(&cfg, dir, raw, line)
		}
		if external && cfg.manifest != nil {
			suffix, local := importSuffix(raw, cfg.manifest.Module.Mod.Path)
			ownImport = ownImport || local && path.Join(cfg.dir, suffix) == dir
		}
	}
	g.directives(src, parsed, pos, dir, hasEmbed, anyFile)
	// An external test is built with its package, written import or not.
	if external && resolver == nil && !ownImport {
		g.add(Edge{Kind: KindImport, To: dir, Resolution: ResolvedDirectory, Implied: true, BuildTagged: g.anyBuild && !externalAlways})
	}
}

// goIgnoredFile says the go command never builds a file of this name.
func goIgnoredFile(name string) bool {
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
}

// goTaggedFile says that not every build includes the file.
func goTaggedFile(name string, f *ast.File) bool {
	return goConditionalName(name) || hasBuildConstraint(f) || hasCgoImport(f)
}

// goNeverBuilt says no build includes the named source, or that it could not
// be read to tell.
func (g goRead) goNeverBuilt(name string) bool {
	src, code := readSource(g.repo, name)
	if code != "" {
		return true
	}
	return !goSomeBuild(path.Base(name), src)
}

// goSomeBuild says that some target includes a file of this name and source:
// its header constraint and its platform name suffix can hold together. A tag
// that names no target is free, as under goUnionAdmits.
func goSomeBuild(name string, src []byte) bool {
	goBuild, plus := goHeader(src)
	if admitted, _ := goUnionAdmits(src); !admitted {
		return false
	}
	lines := plus
	if goBuild != "" {
		lines = []string{goBuild}
	}
	var exprs []constraint.Expr
	for _, line := range lines {
		if x, err := constraint.Parse(line); err == nil {
			exprs = append(exprs, x)
		}
	}
	stem, _, _ := strings.Cut(name, ".")
	var suffix []string
	if first := strings.IndexByte(stem, '_'); first >= 0 {
		parts := strings.Split(strings.TrimSuffix(stem[first:], "_test"), "_")
		last := parts[len(parts)-1]
		if knownGoTarget(last) {
			suffix = []string{last}
			if len(parts) >= 2 && slices.Contains(goTargetArch, last) && slices.Contains(goTargetOS, parts[len(parts)-2]) {
				suffix = append(suffix, parts[len(parts)-2])
			}
		}
	}
	for _, goos := range goTargetOS {
		for _, arch := range goTargetArch {
			known := func(tag string) (bool, bool) {
				holds := tag == goos || tag == arch || tag == "linux" && goos == "android" ||
					tag == "darwin" && goos == "ios" || tag == "solaris" && goos == "illumos" ||
					tag == "unix" && slices.Contains(goUnixOS, goos)
				return holds, holds || tag == "unix" || knownGoTarget(tag)
			}
			if !slices.ContainsFunc(suffix, func(tag string) bool { holds, _ := known(tag); return !holds }) &&
				!slices.ContainsFunc(exprs, func(x constraint.Expr) bool { return !goTagHolds(x, true, known) }) {
				return true
			}
		}
	}
	return false
}

// packagePresent reports whether dir holds a non-test file of package want
// that the read counts, and whether one that every build includes. A second
// name, an unparsed file or an unreadable directory is not present.
func (g goRead) packagePresent(dir, want string) (present, always bool) {
	entries, code := goPackageEntries(g.repo, dir)
	if code != "" {
		return false, false
	}
	for _, e := range entries {
		name := e.Name()
		if g.ctx.Err() != nil {
			return false, false
		}
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || goIgnoredFile(name) {
			continue
		}
		full := path.Join(dir, name)
		if !validTreePath(full) || !e.Type().IsRegular() {
			continue
		}
		if goConditionalName(name) && !g.anyBuild {
			continue
		}
		f, err, code := goPackageFile(g.repo, full)
		if code != "" || err != nil {
			return false, false
		}
		tagged := goTaggedFile(name, f)
		if tagged && (!g.anyBuild || g.goNeverBuilt(full)) {
			continue
		}
		if f.Name.Name != want {
			return false, false
		}
		present, always = true, always || !tagged
	}
	return present, always
}

func (g goRead) unknown(code UnknownCode, raw string, line int, sources ...DecidableBy) {
	g.unknownFrom(otherUnknownSite, code, raw, line, sources...)
}

func (g goRead) unknownFrom(site unknownSite, code UnknownCode, raw string, line int, sources ...DecidableBy) {
	if g.obs != nil {
		g.obs.unknown(code)
	}
	g.out.addUnknownFrom(Unknown{Code: code, Raw: raw, Line: line, DecidableBy: sources}, site)
}

func (g goRead) conditionalSourceUnknown(raw string, membership bool) {
	site := otherUnknownSite
	if membership {
		site = goMembershipUnknownSite
	}
	g.unknownFrom(site, UnknownUnsupportedConstruct, raw, 0, DecideToolchain, DecideConfigFile)
}

func (g goRead) edge(kind Kind, raw, to string, res Resolution, version string, line int) {
	g.add(Edge{Kind: kind, Raw: raw, To: to, Resolution: res, Version: version, Line: line})
}

// add records a built-in edge.
func (g goRead) add(e Edge) {
	if g.obs != nil && e.Kind == KindImport && e.Resolution == ResolvedDirectory {
		g.obs.dir = e.To
	}
	e.Provenance = ProvenanceBuiltin
	g.out.addEdge(e)
}

func (g goRead) config(start string) goConfig {
	cfg := goConfig{}
	for dir := start; ; dir = path.Dir(dir) {
		if g.ctx.Err() != nil {
			return cfg
		}
		name := path.Join(dir, "go.work")
		if g.optionalInput(KindConfigRef, name, ResolvedFile) {
			cfg.workspaces = append(cfg.workspaces, name)
			g.optionalInput(KindConfigRef, path.Join(dir, "go.work.sum"), ResolvedFile)
			cfg.ambiguous = true
			g.unknown(UnknownUnsupportedConstruct, name, 0, DecideToolchain, DecideConfigFile)
		}
		// A go.work selects its own vendor folder, which is not read.
		if cfg.vendor != nil && len(cfg.workspaces) != 0 {
			cfg.vendor, cfg.ambiguous, cfg.vendorAmbiguous = nil, true, true
			g.unknown(UnknownUnsupportedConstruct, path.Join(cfg.dir, "vendor"), 0, DecideToolchain, DecideConfigFile)
		}
		if cfg.dir == "" {
			name := path.Join(dir, "go.mod")
			if g.optionalInput(KindConfigRef, name, ResolvedFile) {
				cfg.dir = dir
				src, code := readSource(g.repo, name)
				if code != "" {
					g.unknown(code, name, 0, DecideConfigFile)
				} else {
					f, err := modfile.Parse(name, src, goModWrittenVersion)
					switch {
					case err != nil:
						issue := goModParseIssue(err)
						if issue == UnknownParseError {
							g.unknown(issue, name, 0, DecideConfigFile)
						} else {
							g.unknown(issue, name, 0, DecideToolchain, DecideConfigFile)
						}
					case f.Module == nil || module.CheckImportPath(f.Module.Mod.Path) != nil:
						g.unknown(UnknownParseError, name, 0, DecideConfigFile)
					default:
						if issue := goModConfigurationIssue(f); issue != "" {
							g.unknown(issue, name, 0, DecideToolchain, DecideConfigFile)
						} else {
							cfg.manifest = f
							cfg.blockedModules = goModBlockedModules(f)
						}
					}
				}
				g.optionalInput(KindConfigRef, path.Join(dir, "go.sum"), ResolvedFile)
				vendor := path.Join(dir, "vendor")
				if g.optionalInput(KindConfigRef, vendor, ResolvedDirectory) {
					g.optionalInput(KindConfigRef, path.Join(vendor, "modules.txt"), ResolvedFile)
					cfg.vendor = g.vendorList(vendor, cfg.manifest)
					if cfg.vendor == nil {
						cfg.ambiguous = true
						cfg.vendorAmbiguous = true
						g.unknown(UnknownUnsupportedConstruct, vendor, 0, DecideToolchain, DecideConfigFile)
					}
				}
			}
		}
		if dir == "." {
			break
		}
	}
	if cfg.dir == "" {
		g.unknown(UnknownMissingConfig, "", 0, DecideConfigFile)
	}
	return cfg
}

var errGoModuleVersionLookup = errors.New("written module version requires lookup")

// The strict parser's default fixer expands version prefixes. Go instead
// queries them during manifest loading. Validate canonical versions directly
// and preserve the need for a query without performing it.
func goModWrittenVersion(modulePath, version string) (string, error) {
	if strings.HasPrefix(modulePath, "gopkg.in/") {
		if _, fixed, ok := strings.Cut(version, "-gopkgin-"); ok {
			version = fixed
		}
	}
	_, major, ok := module.SplitPathVersion(modulePath)
	if !ok {
		return "", errors.New("invalid module path version suffix")
	}
	if version == "" || module.CanonicalVersion(version) != version {
		return "", errGoModuleVersionLookup
	}
	if err := module.CheckPathMajor(version, major); err != nil {
		return "", err
	}
	return version, nil
}

func goModParseIssue(err error) UnknownCode {
	var diagnostics modfile.ErrorList
	if !errors.As(err, &diagnostics) || len(diagnostics) == 0 {
		return UnknownParseError
	}
	// x/mod returns parsed diagnostics, with no sentinel for unknown syntax.
	issue := UnknownUnsupportedConstruct
	for _, diag := range diagnostics {
		if errors.Is(diag.Err, errGoModuleVersionLookup) {
			issue = UnknownUnresolvedAlias
			continue
		}
		message := diag.Err.Error()
		if !strings.HasPrefix(message, "unknown directive: ") &&
			!strings.HasPrefix(message, "unknown block type: ") {
			return UnknownParseError
		}
	}
	return issue
}

func goModConfigurationIssue(manifest *modfile.File) UnknownCode {
	if manifest.Go != nil && goversion.Compare("go"+manifest.Go.Version, goDirectiveOracleVersion) > 0 {
		return UnknownUnsupportedConstruct
	}
	if !validGoModReplacements(manifest) {
		return UnknownParseError
	}
	for _, tool := range manifest.Tool {
		if module.CheckImportPath(tool.Path) != nil {
			return UnknownParseError
		}
	}
	for _, debug := range manifest.Godebug {
		if strings.ContainsAny(debug.Key, " \t,") || strings.ContainsAny(debug.Value, " \t,") {
			return UnknownParseError
		}
		if debug.Key == "default" {
			// go/version also accepts custom toolchain suffixes. The directive
			// accepts only the bare version and its required go prefix.
			if strings.Contains(debug.Value, "-") || !goversion.IsValid(debug.Value) {
				return UnknownParseError
			}
			if goversion.Compare(debug.Value, goDirectiveOracleVersion) > 0 {
				return UnknownUnsupportedConstruct
			}
		} else if _, known := slices.BinarySearch(goGodebugKeys, debug.Key); !known {
			return UnknownUnsupportedConstruct
		}
	}
	return ""
}

func validGoModReplacements(manifest *modfile.File) bool {
	if len(manifest.Replace) == 0 {
		return true
	}
	replacements := make(map[module.Version]module.Version, len(manifest.Replace))
	for _, replace := range manifest.Replace {
		if prior, exists := replacements[replace.Old]; exists && prior != replace.New {
			return false
		}
		replacements[replace.Old] = replace.New
	}
	// Evaluate only the roots that can be selected from this manifest.
	// Transitive selections remain outside a source-only replacement check.
	excluded := make(map[module.Version]bool, len(manifest.Exclude))
	for _, exclude := range manifest.Exclude {
		excluded[exclude.Mod] = true
	}
	roots := make(map[string]module.Version, len(manifest.Require)+2)
	for _, requirement := range manifest.Require {
		m := requirement.Mod
		if !excluded[m] && semver.Compare(m.Version, roots[m.Path].Version) > 0 {
			roots[m.Path] = m
		}
	}
	goVersion := "1.16"
	if manifest.Go != nil {
		goVersion = manifest.Go.Version
	}
	roots["go"] = module.Version{Path: "go", Version: goVersion}
	if manifest.Toolchain != nil {
		roots["toolchain"] = module.Version{Path: "toolchain", Version: manifest.Toolchain.Name}
	}
	owners := make(map[module.Version]string)
	for _, m := range roots {
		source, replaced := replacements[m]
		if !replaced {
			source, replaced = replacements[module.Version{Path: m.Path}]
		}
		if !replaced {
			source = m
		}
		if prior, exists := owners[source]; exists && prior != m.Path {
			return false
		}
		owners[source] = m.Path
	}
	return true
}

const goDirectiveOracleVersion = "go1.27.4"

// These are the active setting names in the pinned native oracle's
// internal/godebugs table. Removed and unrecognized settings depend on the
// selected toolchain. The reader uses no ambient version or installation.
var goGodebugKeys = []string{
	"allowmultiplevcs", "containermaxprocs", "cryptocustomrand", "dataindependenttiming",
	"decoratemappings", "embedfollowsymlinks", "execerrdot", "fips140", "fips140ems",
	"gocachehash", "gocachetest", "gocacheverify", "gotestjsonbuildtext", "htmlmetacontenturlescape",
	"http2client", "http2debug", "http2server", "httpcookiemaxnum", "httplaxcontentlength",
	"httpmuxgo121", "httpservecontentkeepheaders", "httpservecontentmaxranges", "installgoroot",
	"jstmpllitinterp", "multipartmaxheaders", "multipartmaxparts", "multipathtcp",
	"netdns", "netedns0", "panicnil", "randautoseed", "randseednop", "rsa1024min", "tarinsecurepath",
	"tlsmaxrsasize", "tlsmlkem", "tlssecpmlkem", "tlssha1", "tracebacklabels", "updatemaxprocs",
	"urlmaxqueryparams", "urlstrictcolons", "winreadlinkvolume", "winsymlink", "x509negativeserial",
	"x509rsacrt", "x509sha256skid", "x509sslcertoverrideplatform", "x509usefallbackroots", "x509usepolicies",
	"zipinsecurepath",
}

// A changed module and its containing, declared modules may provide a package
// under competing prefixes. Keep the refusal at those component boundaries.
func goModBlockedModules(manifest *modfile.File) map[string]bool {
	if len(manifest.Replace) == 0 && len(manifest.Exclude) == 0 {
		return nil
	}
	declared := map[string]bool{manifest.Module.Mod.Path: true}
	for _, req := range manifest.Require {
		declared[req.Mod.Path] = true
	}
	blocked := make(map[string]bool)
	block := func(modulePath string) {
		blocked[modulePath] = true
		for prefix := path.Dir(modulePath); prefix != "." && prefix != "/"; prefix = path.Dir(prefix) {
			if declared[prefix] {
				blocked[prefix] = true
			}
		}
	}
	for _, replace := range manifest.Replace {
		block(replace.Old.Path)
	}
	for _, exclude := range manifest.Exclude {
		block(exclude.Mod.Path)
	}
	return blocked
}

func (cfg goConfig) refusesImport(operand string) bool {
	if len(cfg.blockedModules) == 0 {
		return false
	}
	for prefix := operand; prefix != "."; prefix = path.Dir(prefix) {
		if cfg.blockedModules[prefix] {
			return true
		}
	}
	return false
}

// A present or uninspectable input can affect the build.
func (g goRead) optionalInput(kind Kind, name string, resolution Resolution) bool {
	info, err := g.repo.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil || (resolution == ResolvedFile && !info.Mode().IsRegular()) ||
		(resolution == ResolvedDirectory && !info.IsDir()) {
		g.unknown(UnknownMissingConfig, name, 0, DecideConfigFile)
		return true
	}
	g.edge(kind, name, name, resolution, "", 0)
	return true
}

func (g goRead) resolveImport(cfg *goConfig, fromDir, raw string, line int) {
	if cfg.ambiguous || cfg.manifest == nil {
		g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain, DecideConfigFile)
		return
	}
	if required, ok := cfg.vendor[raw]; ok {
		target := path.Join(cfg.dir, "vendor", raw)
		// A vendor folder reads as it does without anyBuild.
		vendored := g
		vendored.anyBuild = false
		if !goInternalImportVisible(cfg, fromDir, raw) || !vendored.bindImportTarget(target, raw, line) {
			g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain, DecideConfigFile)
		} else if required.Version != "" {
			g.edge(KindImport, raw, "go:"+required.Path+"+"+raw, ResolvedExternal, required.Version, line)
		}
		return
	}
	if suffix, local := importSuffix(raw, cfg.manifest.Module.Mod.Path); local {
		// Legacy graphs can hide a transitive provider. A dotless first
		// component can also name a package supplied by the toolchain.
		first, _, _ := strings.Cut(raw, "/")
		legacyGraph := cfg.vendor == nil && len(cfg.manifest.Require) != 0 &&
			(cfg.manifest.Go == nil || goversion.Compare("go"+cfg.manifest.Go.Version, "go1.17") < 0)
		if legacyGraph || !strings.Contains(first, ".") {
			g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain, DecideConfigFile)
			return
		}
		for _, req := range cfg.manifest.Require {
			if _, overlap := importSuffix(raw, req.Mod.Path); overlap && cfg.vendor == nil {
				g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain, DecideConfigFile)
				return
			}
		}
		target := path.Join(cfg.dir, suffix)
		if (target == fromDir && target != g.externalDir) || !g.withinPackage(cfg.dir, target) || !g.bindImportTarget(target, raw, line) {
			g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain, DecideConfigFile)
		}
		return
	}
	if g.resolveRuntimeImport(cfg.manifest, raw, line) {
		return
	}
	if cfg.vendor != nil {
		// The list names every vendored package, so a path it lacks has no source.
		g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain, DecideConfigFile)
		return
	}
	required := goImportRequirement(cfg.manifest, raw)
	if required.Path != "" && g.hasGoModulePayloadPin(cfg, required) {
		if !goInternalImportVisible(cfg, fromDir, raw) {
			g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain)
			return
		}
		g.edge(KindImport, raw, "go:"+required.Path+"+"+raw, ResolvedExternal, required.Version, line)
		return
	}
	g.edge(KindImport, raw, "go:"+raw, ResolvedExternal, "", line)
}

// resolveRuntimeImport handles the remaining dotless imports in an
// unambiguous module context after the local namespace check.
func (g goRead) resolveRuntimeImport(manifest *modfile.File, raw string, line int) bool {
	first, _, _ := strings.Cut(raw, "/")
	if strings.Contains(first, ".") {
		return false
	}
	for _, require := range manifest.Require {
		if _, covers := importSuffix(raw, require.Mod.Path); covers {
			return false
		}
	}
	target := "go:" + raw
	if !goruntime.ContainsTarget(target) {
		g.unknown(UnknownUnresolvedAlias, raw, line, DecideToolchain)
		return true
	}
	g.edge(KindImport, raw, target, ResolvedRuntime, "", line)
	return true
}

func goInternalImportVisible(cfg *goConfig, fromDir, raw string) bool {
	// The last internal component sets the most restrictive package prefix.
	padded := "/" + raw + "/"
	parentEnd := strings.LastIndex(padded, "/internal/")
	if parentEnd < 0 {
		return true
	}
	if parentEnd == 0 {
		return false
	}
	relative := fromDir
	if cfg.dir != "." {
		relative, _ = importSuffix(fromDir, cfg.dir)
	}
	importer := path.Join(cfg.manifest.Module.Mod.Path, relative)
	if vendored, ok := strings.CutPrefix(relative, "vendor/"); ok && cfg.vendor != nil {
		importer = vendored
	}
	_, visible := importSuffix(importer, padded[1:parentEnd])
	return visible
}

// goImportRequirement returns the unique covering requirement, if any.
func goImportRequirement(manifest *modfile.File, raw string) module.Version {
	var match module.Version
	for _, require := range manifest.Require {
		if _, covers := importSuffix(raw, require.Mod.Path); !covers {
			continue
		}
		if match.Path != "" {
			return module.Version{}
		}
		match = require.Mod
	}
	return match
}

// This check supports the manifest's candidate version. GOD-M1 checks the
// selected module version and package against native resolution independently.
func (g goRead) hasGoModulePayloadPin(cfg *goConfig, required module.Version) bool {
	if cfg.manifest.Go == nil || goversion.Compare("go"+cfg.manifest.Go.Version, "go1.17") < 0 {
		return false
	}
	if !cfg.sumsLoaded {
		cfg.sumsLoaded = true
		if body, code := readSource(g.repo, path.Join(cfg.dir, "go.sum")); code == "" {
			cfg.payloadSums = goModulePayloadSums(body)
		}
	}
	_, present := cfg.payloadSums[required]
	return present
}

func importSuffix(operand, prefix string) (string, bool) {
	if operand == prefix {
		return "", true
	}
	return strings.CutPrefix(operand, prefix+"/")
}

// withinPackage rules out symlinks and module boundaries below base, including
// the target directory. Paths have already been checked as logical identities.
func (g goRead) withinPackage(base, dir string) bool {
	for dir != base {
		info, err := g.repo.Stat(dir)
		if err != nil || !info.IsDir() {
			return false
		}
		_, err = g.repo.Stat(path.Join(dir, "go.mod"))
		if !errors.Is(err, fs.ErrNotExist) {
			return false
		}
		dir = path.Dir(dir)
	}
	return true
}

// A constrained target file can lose its stop only after this written import
// has its directory edge. A failed probe keeps all of its original stops.
func (g goRead) bindImportTarget(dir, raw string, line int) bool {
	var paths []string
	var pending *[]string
	if g.deferTargetStops {
		pending = &paths
	}
	found := g.importTarget(dir, pending)
	if found {
		// The constructor records an unknown on refusal. An accepted built-in
		// directory edge needs no additional disclosure.
		before := len(g.out.Unknowns)
		tagged := false
		if g.anyBuild {
			_, always := g.packagePresent(dir, g.targetPackage(dir))
			tagged = !always
		}
		g.add(Edge{Kind: KindImport, Raw: raw, To: dir, Resolution: ResolvedDirectory, Line: line, BuildTagged: tagged})
		if len(g.out.Unknowns) == before {
			return true
		}
	}
	for _, full := range paths {
		g.unknown(UnknownUnsupportedConstruct, full, 0, DecideToolchain, DecideConfigFile)
	}
	return found
}

// packageSources inspects a single package directory. When current is set it
// records sibling build inputs. An import target needs at least one ordinary
// non-main source file and gives its directory identity. Workspace targets
// additionally refuse documentation sources, which the native loader ignores.
func (g goRead) packageSources(dir, wantPackage, current string, workspaceTarget bool) bool {
	return g.scanPackageSources(dir, wantPackage, current, workspaceTarget, nil)
}

func (g goRead) scanPackageSources(dir, wantPackage, current string, workspaceTarget bool, pending *[]string) bool {
	build, configured := g.repo.view.(*goBuildView)
	entries, code := goPackageEntries(g.repo, dir)
	if code != "" {
		g.unknown(code, dir, 0, DecideObservation)
		return false
	}
	target := configured && current == "" && !g.union
	binds := target && build.directory(g.ctx, dir).canBind
	foundOrdinary := false
	readingTest := strings.HasSuffix(current, "_test.go")
	for _, e := range entries {
		if g.ctx.Err() != nil {
			return false
		}
		name := e.Name()
		// Ordinary builds and imports do not compile test companion files.
		testCompanion := strings.HasSuffix(name, "_test.go")
		if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") ||
			(!readingTest && testCompanion) {
			continue
		}
		full := path.Join(dir, name)
		if full == current || e.IsDir() {
			continue
		}
		if !strings.HasSuffix(name, ".go") {
			if nativeCompanion(name) && g.anyBuild && validTreePath(full) && e.Type().IsRegular() {
				// The toolchain picks native files by target and cgo.
				if current != "" {
					g.add(Edge{Kind: KindBuildInput, Raw: full, To: full, Resolution: ResolvedFile, BuildTagged: true})
				}
			} else if nativeCompanion(name) {
				g.unknown(UnknownUnsupportedConstruct, full, 0, DecideToolchain)
			}
			continue
		}
		if binds {
			file := build.file(g.ctx, full)
			if file.selection == goBuildUndecided {
				g.configuredTargetUnknown(full, file.refusal, e.Type().IsRegular())
			}
			continue
		}
		conditionalName := goConditionalName(name)
		valid, regular := validTreePath(full), e.Type().IsRegular()
		if !valid || (conditionalName && !g.anyBuild) || !regular {
			if conditionalName && regular && g.deferImportConstraintStop(full, nil, pending) {
				continue
			}
			g.conditionalSourceUnknown(full, current != "" && conditionalName && valid && regular)
			continue
		}
		f, err, code := goPackageFile(g.repo, full)
		if code != "" {
			g.unknown(code, full, 0, DecideObservation)
			continue
		}
		if err != nil {
			g.unknown(UnknownParseError, full, 0, DecideToolchain)
			continue
		}
		constraintComment, cgoImport := hasBuildConstraint(f), hasCgoImport(f)
		conditional := conditionalName || constraintComment || cgoImport
		// The toolchain sets such a file aside, its package name too.
		if conditional && g.anyBuild && g.goNeverBuilt(full) {
			continue
		}
		if wantPackage == "" {
			wantPackage = f.Name.Name
		}
		if readingTest && testCompanion && f.Name.Name == wantPackage+"_test" {
			continue
		}
		if workspaceTarget && f.Name.Name == "documentation" {
			g.unknown(UnknownUnsupportedConstruct, full, 0, DecideToolchain)
			continue
		}
		counted := conditional && g.anyBuild
		if (conditional && !counted) || f.Name.Name != wantPackage || (current == "" && f.Name.Name == "main") {
			if conditional && g.deferImportConstraintStop(full, f, pending) {
				continue
			}
			g.conditionalSourceUnknown(full, current != "" && (conditionalName || constraintComment) && !cgoImport)
			continue
		}
		foundOrdinary = foundOrdinary || !testCompanion
		if current != "" {
			g.add(Edge{Kind: KindBuildInput, Raw: full, To: full, Resolution: ResolvedFile, BuildTagged: counted})
		}
	}
	if target {
		return binds
	}
	return foundOrdinary
}

// targetPackage is the package name of dir's first non-test source that every
// build includes, or of its first source.
func (g goRead) targetPackage(dir string) string {
	entries, _ := goPackageEntries(g.repo, dir)
	first := ""
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !e.Type().IsRegular() || !strings.HasSuffix(name, ".go") ||
			strings.HasSuffix(name, "_test.go") || goIgnoredFile(name) {
			continue
		}
		f, err, code := goPackageFile(g.repo, path.Join(dir, name))
		if code != "" || err != nil || f.Name.Name == "documentation" {
			continue
		}
		if !goTaggedFile(name, f) {
			return f.Name.Name
		}
		if first == "" && !g.goNeverBuilt(path.Join(dir, name)) {
			first = f.Name.Name
		}
	}
	return first
}

func (g goRead) configuredTargetUnknown(name string, code UnknownCode, regular bool) {
	switch {
	case !regular || code == UnknownUnsupportedConstruct || code == "":
		g.conditionalSourceUnknown(name, false)
	case code == UnknownParseError:
		g.unknown(code, name, 0, DecideToolchain)
	default:
		g.unknown(code, name, 0, DecideObservation)
	}
}

func (g goRead) deferImportConstraintStop(full string, file *ast.File, pending *[]string) bool {
	if pending == nil || safeRaw(full) != full {
		return false
	}
	if file == nil {
		// Platform names are skipped before parsing and cannot choose the
		// package clause. Check their source only to decide about this stop.
		parsed, err, code := goPackageFile(g.repo, full)
		if code != "" || err != nil {
			return false
		}
		file = parsed
	}
	if file.Name.Name == "main" || file.Name.Name == "documentation" {
		return false
	}
	*pending = append(*pending, full)
	return true
}

func packageEntries(repo repositoryFS, name string) ([]fs.DirEntry, UnknownCode) {
	info, err := repo.Stat(name)
	if err != nil || !info.IsDir() {
		return nil, UnknownMissingConfig
	}
	f, err := repo.Open(name)
	if err != nil {
		return nil, UnknownMissingConfig
	}
	defer f.Close()
	d, ok := f.(fs.ReadDirFile)
	if !ok {
		return nil, UnknownMissingConfig
	}
	var entries []fs.DirEntry
	for len(entries) <= maxPackageEntries {
		more, err := d.ReadDir(maxPackageEntries + 1 - len(entries))
		entries = append(entries, more...)
		if len(entries) > maxPackageEntries {
			return nil, UnknownReadLimit
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || len(more) == 0 {
			return nil, UnknownMissingConfig
		}
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, ""
}

func hasBuildConstraint(file *ast.File) bool {
	for _, group := range file.Comments {
		for _, c := range group.List {
			if constraint.IsGoBuild(c.Text) || constraint.IsPlusBuild(c.Text) {
				return true
			}
		}
	}
	return false
}

func hasCgoImport(file *ast.File) bool {
	for _, spec := range file.Imports {
		if raw, _ := strconv.Unquote(spec.Path.Value); raw == "C" {
			return true
		}
	}
	return false
}

// Filename suffixes used by Go's build matching, including historical targets.
var goTargetOS = strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios js linux nacl netbsd openbsd plan9 solaris wasip1 windows zos")

// The targets the unix tag holds for.
var goUnixOS = strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios linux netbsd openbsd solaris")

var goTargetArch = strings.Fields("386 amd64 amd64p32 arm armbe arm64 arm64be loong64 mips mipsle mips64 mips64le mips64p32 mips64p32le ppc ppc64 ppc64le riscv riscv64 s390 s390x sparc sparc64 wasm")

func knownGoTarget(tag string) bool {
	return slices.Contains(goTargetOS, tag) || slices.Contains(goTargetArch, tag)
}

func goConditionalName(name string) bool {
	// go/build (goodOSArchFile) matches _GOOS/_GOARCH on the name cut at
	// its first dot, after dropping a trailing _test element.
	stem, _, _ := strings.Cut(name, ".")
	stem = strings.TrimSuffix(stem, "_test")
	j := strings.LastIndexByte(stem, '_')
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") ||
		(j >= 0 && knownGoTarget(stem[j+1:]))
}

func nativeCompanion(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".c", ".cc", ".cpp", ".cxx", ".m", ".h", ".hh", ".hpp", ".hxx",
		".f", ".for", ".f90", ".s", ".syso", ".swig", ".swigcxx":
		return true
	}
	return false
}

func (g goRead) directives(src []byte, f *ast.File, pos *token.FileSet, dir string, hasEmbed, anyFile bool) {
	var anyLines []int
	if header := configuredGoHeader(src); anyFile && !header.invalid {
		anyLines = header.lines
	}
	var headerLines []int
	if build, ok := g.repo.view.(*goBuildView); ok && hasBuildConstraint(f) {
		// ReadFile can supply bytes independently of the repository view.
		// Certify the header of the source this AST describes.
		header := configuredGoHeader(src)
		if len(header.lines) > 0 && (build.target.cgo || !hasCgoImport(f)) &&
			build.file(g.ctx, g.out.Path).selection == goBuildIn &&
			header.selection(g.ctx, build.target) == goBuildIn {
			headerLines = header.lines
		}
	}

	// KindEmbed belongs to a standalone var or a var spec. Flag directives elsewhere
	// explicitly, even when the parser accepts the surrounding Go syntax.
	embeds := make(map[*ast.CommentGroup]bool)
	for _, decl := range f.Decls {
		v, ok := decl.(*ast.GenDecl)
		if !ok || v.Tok != token.VAR {
			continue
		}
		for _, s := range v.Specs {
			spec := s.(*ast.ValueSpec)
			if len(spec.Names) == 1 && len(spec.Values) == 0 && spec.Type != nil {
				embeds[spec.Doc] = true
				if !v.Lparen.IsValid() {
					embeds[v.Doc] = true
				}
			}
		}
	}
	for _, group := range f.Comments {
		for _, comment := range group.List {
			if g.ctx.Err() != nil {
				return
			}
			line := pos.PositionFor(comment.Pos(), false).Line
			d, ok := ast.ParseDirective(comment.Pos(), comment.Text)
			switch {
			case ok && d.Tool == "go" && d.Name == "embed":
				args, err := d.ParseArgs()
				if !hasEmbed || !embeds[group] || err != nil || len(args) == 0 {
					g.unknown(UnknownUnsupportedConstruct, "", line, DecideToolchain)
					continue
				}
				for _, arg := range args {
					g.resolveEmbed(dir, arg.Arg, pos.PositionFor(arg.Pos, false).Line)
				}
			case strings.HasPrefix(comment.Text, "//go:") || constraint.IsPlusBuild(comment.Text):
				if slices.Contains(anyLines, line) && (constraint.IsGoBuild(comment.Text) || constraint.IsPlusBuild(comment.Text)) {
					continue
				}
				site := otherUnknownSite
				if ok && goDependencyInertDirective(d) {
					site = goInertDirectiveUnknownSite
				}
				if slices.Contains(headerLines, line) {
					site = goConfiguredHeaderUnknownSite
				}
				g.unknownFrom(site, UnknownUnsupportedConstruct, "", line, DecideToolchain, DecideConfigFile)
			}
		}
	}
}

// goDependencyInertDirective reports whether the directive can be left
// unmodelled without hiding or changing an import or embed edge.
func goDependencyInertDirective(d ast.Directive) bool {
	if d.Tool != "go" {
		return false
	}
	switch d.Name {
	case "generate", "noinline", "nocheckptr", "nosplit", "noescape", "norace", "uintptrescapes":
		return true
	case "fix":
		return d.Args == "inline"
	}
	return false
}

func (g goRead) resolveEmbed(dir, raw string, line int) {
	name := strings.TrimPrefix(raw, "all:")
	if strings.ContainsAny(name, "*?[\\") {
		g.unknown(UnknownUnboundedGlob, raw, line, DecideToolchain)
		return
	}
	if !validPath(name) || module.CheckFilePath(name) != nil {
		g.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
		return
	}
	for _, part := range strings.Split(name, "/") {
		switch part {
		case ".git", ".hg", ".svn", ".bzr", "vendor":
			g.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
			return
		}
	}
	target := path.Join(dir, name)
	info, err := g.repo.Stat(target)
	switch {
	case err != nil:
		g.unknown(UnknownMissingConfig, raw, line, DecideObservation)
	case info.IsDir():
		g.unknown(UnknownUnboundedGlob, raw, line, DecideToolchain)
	case !info.Mode().IsRegular() || !g.withinPackage(dir, path.Dir(target)):
		g.unknown(UnknownUnsupportedConstruct, raw, line, DecideToolchain)
	default:
		g.edge(KindEmbed, raw, target, ResolvedFile, "", line)
	}
}
