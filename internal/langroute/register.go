package langroute

// register.go — NewRouter, the extractor registration table (every extension, basename and
// tool format the pipeline dispatches), sniffedExtractor, refusedDialects, RegisterExtractor
// and ResolveExtractor, the per-file dispatch. Moved out of internal/fusion (ADR-092, LL-4):
// a construction failure is an error here, and fusion.New keeps its panic.

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/internal/langclass"
)

// NewRouter constructs a Router with extractors pre-registered for all
// supported file types, or the first construction error. Options add what a
// library consumer leaves out: the CUE family and the product-only formats.
// Additional extractors can be added or replaced by calling RegisterExtractor
// after construction.
func NewRouter(opts ...Option) (out *Router, err error) {
	r := &Router{
		exts:      map[string]extractor.Extractor{},
		toolExts:  map[ToolKind]extractor.Extractor{},
		sniffExts: map[string]extractor.Extractor{},
		sniffExt:  map[string]bool{},
	}
	for _, o := range opts {
		o(r)
	}
	defer func() {
		if err != nil {
			r.Close() // a half-built table must not leak its pooled modules
		}
	}()

	// Go
	r.exts[".go"] = extractor.NewGoExtractor()

	// Python — tree-sitter via wazero/WASM (ADR-021 §4), calibration-gated
	// against the CGO pyextract.go it replaced (docs/plans/extraction-treesitter.md
	// XT-3; the walker was deleted by LB-F393); see PROVENANCE.md and the plan's
	// recorded scores.
	py, err := extractor.NewTSExtractor("python")
	if err != nil {
		return nil, fmt.Errorf("tsextract python: %w", err)
	}
	r.exts[".py"] = py

	// Jupyter notebooks (LB-Q-jupyter, language-breadth: new, a native dialect). A
	// notebook's code cells are parsed with the pipeline's own python extractor
	// (one pooled module), and its definitions land on the lines of the notebook
	// file; Close releases the module through py.
	r.exts[".ipynb"] = extractor.NewNotebookExtractor(py)

	// Simulink models (LB-Q-simulink, a native dialect): a .slx OPC zip read in
	// memory under the reader's caps, which BinaryExcluded lets through only
	// because the manifest's match.container claims it (ADR-021 (1), amended
	// 2026-10-24); a classic .mdl as its brace tree.
	simulink := extractor.NewSimulinkExtractor()
	r.exts[".slx"] = simulink
	r.exts[".mdl"] = simulink

	// JavaScript / TypeScript / JSX / TSX — tree-sitter via wazero/WASM
	// (ADR-021 §4), calibration-gated (XT-2).
	js, err := extractor.NewTSExtractor("javascript")
	if err != nil {
		return nil, fmt.Errorf("tsextract javascript: %w", err)
	}
	r.exts[".js"] = js
	r.exts[".jsx"] = js
	r.exts[".ts"] = js
	r.exts[".tsx"] = js
	// J1 (app-kit O18/O32/O33): .mjs/.cjs/.mts/.cts were classified as
	// "js"/"ts" (langclass.extClassMap) but never DISPATCHED to an
	// extractor here — the actual root cause of find_symbol missing every
	// exported symbol in a new .mjs/.cjs file after ingest. Same extractor
	// instance; tsextract.go's own variantForExt picks the right grammar
	// per extension.
	r.exts[".mjs"] = js
	r.exts[".cjs"] = js
	r.exts[".mts"] = js
	r.exts[".cts"] = js

	// Java. The tags port (internal/extractor/dialects/java/) replaced the CGO
	// javaextract.go in ingest (LB-F301, ADR-048 amendment D1, dispatch at
	// parity): lang-parity read it at least as good on every metric up to its
	// demonstrated level, L4, on guava and retrofit once the file resolver let
	// a single-type import and a file's own type shadow the package scope
	// (MERGE, docs/bench/readings/lang/parity/java.json, O513). It adds a
	// JavaAnnotation per annotation type, signs every definition, and records
	// a constructor invocation as a call to its class (LB-F230, O268);
	// javaextract.go was deleted (LB-F393), its MERGE kept in the parity reading.
	jv, err := extractor.NewTSExtractor("java")
	if err != nil {
		return nil, fmt.Errorf("tsextract java: %w", err)
	}
	r.exts[".java"] = jv

	// Rust. The tags port (internal/extractor/dialects/rust/) replaced the CGO
	// rustextract.go in ingest (ADR-048 amendment D1, dispatch at parity): lang-parity
	// read it at least as good on every metric up to its demonstrated level on ripgrep and
	// clap (docs/bench/readings/lang/parity/rust.json). It names an impl by its head type,
	// and adds signatures, trait methods, unions, aliases, consts, statics and macros;
	// rustextract.go was deleted (LB-F390), its MERGE kept in the parity reading.
	rustPort, err := extractor.NewTSExtractor("rust")
	if err != nil {
		return nil, fmt.Errorf("tsextract rust: %w", err)
	}
	r.exts[".rs"] = rustPort

	// C. The tags port (internal/extractor/dialects/c/) replaced the CGO
	// cextract.go in ingest (LB-F119, ADR-048 amendment D1, dispatch at
	// parity): lang-parity read it at least as good on every metric up to its
	// demonstrated level, L2, on libuv and curl (MERGE,
	// docs/bench/readings/lang/parity/c.json). It also emits macros and
	// unions; cextract.go was deleted (LB-F393), its MERGE kept in the parity
	// reading.
	cPort, err := extractor.NewTSExtractor("c")
	if err != nil {
		return nil, fmt.Errorf("tsextract c: %w", err)
	}
	r.exts[".c"] = cPort

	// C++. The tags dialect (internal/extractor/dialects/cpp/) replaced the
	// CGO cppextract.go in ingest (LB-F117, ADR-048 amendment D1, dispatch at
	// parity): once its cpp-macros pre-pass read decorator and try/catch
	// macros (O455), lang-parity read it at least as good on every metric up
	// to its demonstrated level on fmt, json and spdlog (MERGE at L3 when
	// switched, at L4 on wave lf1's final reading,
	// docs/bench/readings/lang/parity/cpp.json). The dialect makes a namespace
	// a container, so every namespaced symbol is renamed, and it adds macros,
	// aliases and unions: the switch bumps ExtractorEpoch
	// (dialects/cpp/PROVENANCE.md). cppextract.go was deleted (LB-F393), its
	// MERGE kept in the parity reading.
	cpp, err := extractor.NewTSExtractor("cpp")
	if err != nil {
		return nil, fmt.Errorf("tsextract cpp: %w", err)
	}
	r.exts[".cc"] = cpp
	r.exts[".cpp"] = cpp
	r.exts[".cxx"] = cpp
	r.exts[".hpp"] = cpp
	r.exts[".hh"] = cpp
	r.exts[".hxx"] = cpp

	// .h is polyglot: the header router sniffs C++ signals and picks the
	// extractor per file (docs/plans/cpp-toolchain.md CT-3), the C port for a
	// C header and the C++ dialect above for a C++ one; DispatchTable names
	// both (LB-F392).
	r.exts[".h"] = extractor.NewCHeaderRouter(cPort, cpp)

	// CMake (full-basename key for CMakeLists.txt, extension for modules;
	// docs/plans/cpp-toolchain.md CT-4/CT-5)
	cmake := extractor.NewCMakeExtractor()
	r.exts["CMakeLists.txt"] = cmake
	r.exts[".cmake"] = cmake

	// C#. The tags port (internal/extractor/dialects/csharp/) replaced the
	// CGO csharpextract.go in ingest (LB-F232, ADR-048 amendment D1, dispatch
	// at parity): lang-parity read it at least as good on every metric up to
	// its demonstrated level, L1, on Polly and Newtonsoft.Json once the Roslyn
	// dump dated a definition by its name (MERGE,
	// docs/bench/readings/lang/parity/csharp.json, O457), and ahead on every
	// metric it measured beyond but file_edge_precision. It adds a
	// CSharpProperty per property, signs every definition, and writes the
	// dialect's call text (a generic callee without its type arguments, no
	// nameof, a member call qualified by its receiver: LB-F189..LB-F191, O462);
	// csharpextract.go was deleted (LB-F393), its MERGE kept in the parity
	// reading.
	cs, err := extractor.NewTSExtractor("csharp")
	if err != nil {
		return nil, fmt.Errorf("tsextract csharp: %w", err)
	}
	r.exts[".cs"] = cs

	// Ruby — tree-sitter via wazero/WASM (ADR-021 §4), calibration-gated (XT-4).
	rb, err := extractor.NewTSExtractor("ruby")
	if err != nil {
		return nil, fmt.Errorf("tsextract ruby: %w", err)
	}
	r.exts[".rb"] = rb
	r.exts[".rake"] = rb // LB-Q-ruby: one extractor (one grammar module) for every Ruby spelling
	r.exts[".ru"] = rb
	r.exts["Rakefile"] = rb

	// Kotlin — tree-sitter via wazero/WASM (ADR-021 §4 new-language
	// breadth, wave P2 / O69 / O79): no CGO incumbent, so no calibration
	// gate — this closes the Kotlin extraction gap directly.
	kt, err := extractor.NewTSExtractor("kotlin")
	if err != nil {
		return nil, fmt.Errorf("tsextract kotlin: %w", err)
	}
	r.exts[".kt"] = kt
	r.exts[".kts"] = kt

	// HTML — tree-sitter via wazero/WASM (LB-Q-html, design
	// §13/language-breadth): new; no incumbent bespoke walker existed for
	// HTML (a fleet gap, not a port), so there is no calibration gate.
	html, err := extractor.NewTSExtractor("html")
	if err != nil {
		return nil, fmt.Errorf("tsextract html: %w", err)
	}
	r.goTemplate = extractor.NewGoTemplateExtractor(html)
	r.exts[".gotmpl"] = r.goTemplate
	r.exts[".gohtml"] = r.goTemplate
	r.exts[".html"] = html
	r.exts[".htm"] = html

	// CSS — tree-sitter via wazero/WASM (LB-Q-css, design
	// §13/language-breadth): new; no incumbent bespoke walker existed for
	// CSS (a fleet gap, not a port), so there is no calibration gate.
	css, err := extractor.NewTSExtractor("css")
	if err != nil {
		return nil, fmt.Errorf("tsextract css: %w", err)
	}
	r.exts[".css"] = css

	// Terraform HCL
	hcl := extractor.NewHCLExtractor()
	r.exts[".tf"] = hcl
	r.exts[".tfvars"] = hcl

	// YAML: everything but a workflow to K8s. A workflow is the github-actions
	// dialect's (below, LB-F306); the YAMLExtractor wrapper keeps the
	// incumbent ghaextract.go behind .github/workflows/ only for a caller that
	// reads a workflow through the extension (a bench's incumbent run).
	k8s := extractor.NewK8sExtractor()
	gha := extractor.NewGHAExtractor()
	yamlExt := extractor.NewYAMLExtractor(k8s, gha)
	r.exts[".yaml"] = yamlExt
	r.exts[".yml"] = yamlExt

	// CUE

	// Markdown
	// The native markdown dialect (LB-Q-markdown): headings, and the links
	// between Markdown files for the doc-xref pass. MDX reads the same way.
	md := extractor.NewMarkdownExtractor()
	r.exts[".md"] = md
	r.exts[".mdx"] = md

	// Templates
	r.exts[".templ"] = extractor.NewTemplExtractor()

	// go.mod and go.work (LB-Q-go-mod, language-breadth: the native go-mod
	// dialect, x/mod's parser; it retired gomodextract.go's require-only line
	// scanner). Matched by full basename (r.exts[base] runs before the
	// extension fallback); one extractor serves both, and it gives the
	// cross-file pass its DocResult (enrichDocXrefEdges).
	goModules := extractor.NewGoModulesExtractor()
	r.exts["go.mod"] = goModules
	r.exts["go.work"] = goModules

	// Helm (full-basename keys take precedence over .yaml k8s extractor)
	r.exts["Chart.yaml"] = extractor.NewHelmChartExtractor()
	r.exts["values.yaml"] = extractor.NewHelmValuesExtractor()
	r.exts[".tpl"] = extractor.NewHelmTemplateExtractor()

	// Dockerfile — tags for ingestion, plus sequential source facts in ExtractDoc.
	// Full-basename key takes precedence over extension dispatch.
	dockerfile, err := extractor.NewDockerfileExtractor()
	if err != nil {
		return nil, fmt.Errorf("tsextract dockerfile: %w", err)
	}
	r.exts["Dockerfile"] = dockerfile
	r.exts[".dockerfile"] = dockerfile

	// Docker Compose (full-basename keys take precedence over .yaml k8s
	// extractor). LB-Q-docker-compose (LB-F89): the doc-engine docker-compose
	// dialect serves the four basenames and, through classifyYAML's content
	// signal (a top-level services:) and toolExts below, every other compose
	// file, an override or an arbitrarily named fragment; it retires
	// composeextract.go at lang-parity and gives the doc-xref pass its
	// DocResult (a root entity per file; include, extends.file, image: and
	// build: references, LB-X-docker-image-ref).
	compose, err := extractor.NewDocDialectExtractor("docker-compose")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect docker-compose: %w", err)
	}
	composeDoor := &extractor.ComposeDocExtractor{DocExtractor: compose}
	r.exts["docker-compose.yml"] = composeDoor
	r.exts["docker-compose.yaml"] = composeDoor
	r.exts["compose.yml"] = composeDoor
	r.exts["compose.yaml"] = composeDoor

	// Kustomize (full-basename keys take precedence over .yaml k8s extractor
	// — ADR-021 §2 / TI-3: kustomization.yaml is valid k8s-shaped YAML but
	// (almost) never has metadata.name, so the generic k8s extractor
	// silently produced zero symbols for it). LB-Q-kustomize: the doc-engine
	// kustomize dialect serves both basenames (the kustomization, its
	// resources, patches, images and generators, and the resource, base,
	// component and patch files that resolve to another file of the
	// repository), retiring kustomizeextract.go; the ToolKind tag stays
	// ToolKustomize (toolKindForBasename).
	kustomize, err := extractor.NewKustomizeExtractor()
	if err != nil {
		return nil, fmt.Errorf("doc-dialect kustomize: %w", err)
	}
	r.exts["kustomization.yaml"] = kustomize
	r.exts["kustomization.yml"] = kustomize

	// ToolKind-keyed extractors (ADR-021 §2): dispatched via the pass-3
	// classifier (classifyYAML) for .yaml/.yml files whose basename is NOT
	// one of the special keys above and which are not under
	// .github/workflows/ (GHA keeps its existing, unchanged dispatch via
	// yamlExt). CRD and generic k8s manifests share the same extractor —
	// the classifier only tags CRDs distinctly for visibility.
	r.toolExts[ToolK8sManifest] = k8s
	r.toolExts[ToolK8sCRD] = k8s
	r.toolExts[ToolCompose] = composeDoor
	r.toolExts[ToolHelmTemplateYAML] = extractor.NewHelmTemplateYAMLExtractor()

	// OpenAPI / Swagger (LB-Q-openapi): the doc-engine openapi dialect, which
	// retired openapiextract.go (lang-parity: every L1 metric >= the incumbent's,
	// level L3). A YAML document reaches it through classifyYAML's top-level
	// openapi:/swagger: signal and a JSON one through resolveExtractor's sniff
	// (openAPIJSON); ReingestFile makes the same decision.
	openAPI, err := extractor.NewDocDialectExtractor("openapi")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect openapi: %w", err)
	}
	r.toolExts[ToolOpenAPI] = openAPI

	// GitLab CI (LB-Q-gitlab-ci, language-breadth: new — a doc-engine tool
	// format, no incumbent). Every pipeline file — the root .gitlab-ci.yml,
	// .gitlab/ci/**, *.gitlab-ci.yml — reaches it through classifyYAML's path
	// signal (the dialect manifest's own basenames and globs) and toolExts, the
	// way Helm templates and OpenAPI documents do; ReingestFile makes the same
	// path decision.
	gitlabCI, err := extractor.NewDocDialectExtractor("gitlab-ci")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect gitlab-ci: %w", err)
	}
	r.toolExts[ToolGitLabCI] = gitlabCI

	// CircleCI (LB-Q-circleci, language-breadth: new, a doc-engine tool format,
	// no incumbent). A .circleci/config.yml reaches it through classifyYAML's
	// path signal and toolExts, as GitLab CI does; ReingestFile makes the same
	// path decision.
	circleCI, err := extractor.NewDocDialectExtractor("circleci")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect circleci: %w", err)
	}
	r.toolExts[ToolCircleCI] = circleCI

	// AWS CloudFormation / SAM (LB-Q-cloudformation, language-breadth: new, a
	// doc-engine tool format, no incumbent). A template claims no name: a
	// .yaml or .yml reaches it through classifyYAML's content signal, last of
	// all the signals, and a .json through resolveExtractor's sniff before the
	// generic JSON extractor (a basename claim, package.json, still wins);
	// ReingestFile makes the same decision.
	cloudFormation, err := extractor.NewDocDialectExtractor("cloudformation")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect cloudformation: %w", err)
	}
	r.toolExts[ToolCloudFormation] = cloudFormation

	// GitHub Actions (LB-Q-github-actions, LB-F306): every workflow under
	// .github/workflows/ and every composite or reusable action metadata file
	// (action.yml, action.yaml, by basename) is the github-actions dialect's.
	// lang-parity read MERGE against ghaextract.go (docs/bench/readings/lang/
	// parity/github-actions.json); the incumbent stays the parity reference.
	// A remote action's pin node (LB-F311) is the dialect's own entity, a value
	// predicate over uses: (K20, LB-F338). ReingestFile makes the same decision.
	githubActions, err := extractor.NewGitHubActionsDocExtractor()
	if err != nil {
		return nil, fmt.Errorf("doc-dialect github-actions: %w", err)
	}
	r.toolExts[ToolGHA] = githubActions
	r.exts["action.yml"] = githubActions
	r.exts["action.yaml"] = githubActions

	// Azure and AWS app frameworks (wave iac, LB-F146..LB-F148): the
	// Serverless Framework's serverless.yml, a Pulumi project file and a CDK
	// app's cdk.json are claimed by name, as fast-path keys read before any
	// content signal (so ReingestFile makes the same decision); an ARM
	// template (by content) and a Pulumi stack file (by glob) reach theirs
	// through AppFrameworkDispatch (armdispatch.go). A Bicep file rides the
	// tags registry by its extension.
	for id, bases := range map[string][]string{
		"serverless":  {"serverless.yml", "serverless.yaml"},
		"pulumi-yaml": {"Pulumi.yaml", "Pulumi.yml"},
		"aws-cdk":     {"cdk.json"},
	} {
		x, err := extractor.NewDocDialectExtractor(id)
		if err != nil {
			return nil, fmt.Errorf("doc-dialect %s: %w", id, err)
		}
		for _, b := range bases {
			r.exts[b] = x
		}
	}

	// Ansible (LB-Q-ansible, language-breadth iac wave: new, a doc-engine tool
	// format, no incumbent). A playbook, role file, variable file or YAML
	// inventory reaches it through classifyYAML's last signal
	// (ansibleDetects); ReingestFile makes the same decision.
	ansible, err := extractor.NewDocDialectExtractor("ansible")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect ansible: %w", err)
	}
	r.toolExts[ToolAnsible] = ansible

	// Protocol Buffers
	r.exts[".proto"] = extractor.NewProtoExtractor()

	// GraphQL (.graphql, .gql) is not wired here: lang-parity read the graphql tags dialect
	// (internal/extractor/dialects/graphql/) MERGE against graphqlextract.go on octokit/graphql-schema
	// and gqlgen (docs/bench/readings/lang/parity/graphql.json; LB-Q-graphql), the incumbent was deleted,
	// and the manifest loop below claims both extensions.

	// TOML
	r.exts[".toml"] = extractor.NewTOMLExtractor()

	// SQL (.sql) is not wired here: lang-parity read the sql tags dialect
	// (internal/extractor/dialects/sql/) MERGE against the regex
	// sqlextract.go on pagila and sqitch (docs/bench/readings/lang/parity/
	// sql.json; wave lf4, O794), so the manifest loop below claims ".sql". It
	// adds a SQLColumn per column, an end line and a foreign key as a call; a
	// data dump whose tree passes the module cap faults where the regex read
	// its DDL (O796).

	// JSON
	r.exts[".json"] = extractor.NewJSONExtractor()

	// npm/pnpm/yarn package manifest (LB-Q-package-json, language-breadth:
	// new — a doc-engine tool format, no incumbent). resolveExtractor's
	// basename lookup (r.exts[base]) runs before the ".json" extension
	// fallback above, so this dialect — not the generic JSONExtractor —
	// governs every "package.json" file.
	pkgJSON, err := extractor.NewDocDialectExtractor("package-json")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect package-json: %w", err)
	}
	r.exts["package.json"] = pkgJSON

	// Composer manifest (LB-Q-composer, language-breadth: new — a doc-engine
	// tool format, no incumbent). composer.json is claimed by basename, ahead
	// of the generic JSON extractor; a non-nil dialect is required here, as for
	// package.json above.
	composer, err := extractor.NewDocDialectExtractor("composer")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect composer: %w", err)
	}
	r.exts["composer.json"] = composer

	// Python packaging (LB-Q-python-packaging, language-breadth: new — a
	// doc-engine tool format, no incumbent). resolveExtractor's basename
	// lookup (r.exts[base]) runs before the ".toml" extension fallback
	// above, so this dialect — not the generic TOMLExtractor — governs
	// every "pyproject.toml" file. requirements*.txt and setup.cfg from
	// the same queue entry are left unclassified (LB-Q-python-packaging-
	// rest): the doc engine decodes only YAML/JSON/TOML/XML (design §4).
	pyProject, err := extractor.NewDocDialectExtractor("python-packaging")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect python-packaging: %w", err)
	}
	r.exts["pyproject.toml"] = pyProject

	// Maven POM (LB-Q-maven, language-breadth: new — a doc-engine tool
	// format, no incumbent). No ".xml" extractor exists, so the basename
	// lookup (r.exts[base]) claims "pom.xml" alone: pom-shaded.xml,
	// settings.xml and every other XML file stay unclassified, as the
	// manifest's match says.
	maven, err := extractor.NewDocDialectExtractor("maven")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect maven: %w", err)
	}
	r.exts["pom.xml"] = maven

	// Cargo manifest (LB-Q-cargo, language-breadth: new — a doc-engine tool
	// format). The basename lookup (r.exts[base]) runs before the ".toml"
	// extension fallback (the generic TOMLExtractor), so it governs every
	// "Cargo.toml" file; every other TOML file (rust-toolchain.toml,
	// .cargo/config.toml, rustfmt.toml) stays with the generic extractor.
	cargo, err := extractor.NewDocDialectExtractor("cargo")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect cargo: %w", err)
	}
	r.exts["Cargo.toml"] = cargo

	// MSBuild (LB-Q-msbuild, language-breadth: new — a doc-engine tool format,
	// no incumbent). No extractor claims these extensions, so the extension
	// lookup (r.exts[ext]) governs every project, props and targets file;
	// .user sidecars, solutions and other XML stay unclassified, as the
	// manifest's match says.
	msbuild, err := extractor.NewDocDialectExtractor("msbuild")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect msbuild: %w", err)
	}
	for _, ext := range []string{".csproj", ".fsproj", ".vbproj", ".props", ".targets"} {
		r.exts[ext] = msbuild
	}
	unity, err := extractor.NewDocDialectExtractor("unity-asmdef")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect unity-asmdef: %w", err)
	}
	r.exts[".asmdef"], r.exts[".asmref"] = unity, unity

	// vcpkg manifests (LB-Q-vcpkg, language-breadth: new — a doc-engine tool
	// format, no incumbent beside the generic JSONExtractor). The basename
	// lookup (r.exts[base]) runs before the ".json" extension fallback, so it
	// governs every "vcpkg.json" and "vcpkg-configuration.json"; every other
	// JSON file stays with the generic extractor.
	vcpkg, err := extractor.NewDocDialectExtractor("vcpkg")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect vcpkg: %w", err)
	}
	r.exts["vcpkg.json"] = vcpkg
	r.exts["vcpkg-configuration.json"] = vcpkg

	// Conan (LB-Q-conan, language-breadth: new — a tags+doc tool format, no
	// incumbent beyond the python dialect's .py and the generic extractors'
	// .yml and .lock handling). The basename lookup (r.exts[base]) runs before
	// every extension fallback, so conanfile.py is a recipe (the tags engine on
	// the python grammar) and no longer a generic Python file, and conanfile.txt
	// (an INI decode), conan.lock and conandata.yml are documents; every other
	// .py, .txt, .lock and .yml is untouched. The recipe's classes and methods
	// are therefore not python symbols (dialects/conan/PROVENANCE.md).
	conan, err := extractor.NewTagsDocExtractor("conan")
	if err != nil {
		return nil, fmt.Errorf("tags+doc dialect conan: %w", err)
	}
	for _, base := range []string{"conanfile.py", "conanfile.txt", "conan.lock", "conandata.yml"} {
		r.exts[base] = conan
	}

	// Checkov custom policies (LB-Q-checkov-policies): claimed by checkovDispatch's
	// manifest globs ahead of the python and YAML dispatch, not by a r.exts key.
	if err := registerCheckov(r); err != nil {
		return nil, err
	}

	// Taskfile (LB-Q-taskfile, language-breadth: new, a doc-engine tool format,
	// no incumbent). A .yml or .yaml file with one of go-task's eight basenames
	// is unambiguous by name (resolveExtractor's basename lookup, before the
	// classifier that left these unclassified); an included Taskfile under
	// another name stays unclassified, as the manifest's match says.
	taskfile, err := extractor.NewDocDialectExtractor("taskfile")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect taskfile: %w", err)
	}
	for _, name := range []string{
		"Taskfile.yml", "Taskfile.yaml", "taskfile.yml", "taskfile.yaml",
		"Taskfile.dist.yml", "Taskfile.dist.yaml", "taskfile.dist.yml", "taskfile.dist.yaml",
	} {
		r.exts[name] = taskfile
	}

	// Git hook managers (LB-Q-git-hooks-config, language-breadth: new, a
	// doc-engine tool format, no incumbent). Each basename is unambiguous by
	// name (resolveExtractor's basename lookup, before the classifier that left
	// these unclassified); the doc spec reads each format by its basename.
	gitHooks, err := extractor.NewDocDialectExtractor("git-hooks-config")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect git-hooks-config: %w", err)
	}
	for _, name := range []string{
		"lefthook.yml", "lefthook.yaml", ".lefthook.yml", ".lefthook.yaml",
		"lefthook-local.yml", "lefthook-local.yaml", ".lefthook-local.yml", ".lefthook-local.yaml",
		".pre-commit-config.yaml", ".pre-commit-hooks.yaml",
	} {
		r.exts[name] = gitHooks
	}

	// Clang compilation database (LB-Q-compile-commands, language-breadth: new, a
	// doc-engine tool format, no incumbent). The basename lookup (r.exts[base])
	// runs before the ".json" extension fallback (the generic JSONExtractor), so
	// it governs every "compile_commands.json" at any depth: a translation unit
	// per entry, its include directories, macros and output as references. The
	// dialect's own decoder reads the flags as includeRoots (resolvestrategy.go)
	// does, so the file the include-path strategy reads is the file the index holds.
	compileCommands, err := extractor.NewDocDialectExtractor("compile-commands")
	if err != nil {
		return nil, fmt.Errorf("doc-dialect compile-commands: %w", err)
	}
	r.exts["compile_commands.json"] = compileCommands

	// Scala (.scala .sc) is not wired here: LB-Q-scala's tree-sitter dialect
	// (internal/extractor/dialects/scala/) read MERGE at lang-parity against
	// the CGO walker (docs/bench/readings/lang/parity/scala.json) and retired
	// it, so the manifest loop below claims both extensions like any other
	// tags-engine dialect.

	// PHP. The tags port (internal/extractor/dialects/php/) replaced the CGO
	// phpextract.go in ingest (LB-F183, ADR-048 amendment D1, dispatch at
	// parity): lang-parity read it at least as good on every metric up to its
	// demonstrated level, L1, on guzzle and monolog (MERGE,
	// docs/bench/readings/lang/parity/php.json), and ahead or level on every
	// metric it measured beyond. It adds a PhpNamespace symbol per namespaced
	// file, takes Package from the declared namespace, signs every definition
	// and extracts enum methods (dialects/php/PROVENANCE.md); phpextract.go
	// was deleted (LB-F393), its MERGE kept in the parity reading.
	php, err := extractor.NewTSExtractor("php")
	if err != nil {
		return nil, fmt.Errorf("tsextract php: %w", err)
	}
	r.exts[".php"] = php

	// Bash (.sh .bash) is not wired here: the tags dialect
	// (internal/extractor/dialects/bash/) replaced the CGO bashextract.go in
	// ingest (LB-F391, ADR-048 amendment D1, dispatch at parity): lang-parity
	// read it at least as good on every metric up to its demonstrated level,
	// L2, on bats-core and nvm (MERGE, docs/bench/readings/lang/parity/
	// bash.json; L2 against the tier-C tags oracle, D5), so the manifest loop
	// below claims both extensions. It adds a BashVariable per `export
	// NAME=value`, signs every function and records the commands a function
	// runs as its calls. A script with no extension is classified by the
	// manifest's shebangs (langclass.ClassifyDialect), never dispatched by key.

	// Lua (.lua) is not wired here: LB-Q-lua's tree-sitter dialect
	// (internal/extractor/dialects/lua/) met its target (L2, docs/bench/readings/
	// lang/lua.json) and retired the CGO walker, so the manifest loop below
	// claims ".lua" like any other tags-engine dialect.

	// Every other embedded tags-engine dialect (design §2.1: "fusion.New
	// registers every manifest's extensions and basenames"). The five
	// lines above wire javascript/typescript/python/ruby/kotlin by hand
	// (their own grammar/variant selection lives inside TSExtractor); a
	// dialect added later by the language-breadth queue — CSS onward —
	// had no such line and, before this, silently dispatched to no
	// extractor at all (extraction returned "no-extractor" for every one
	// of its files, in both real ingest and indexbench lang-oracle). This
	// registers each remaining tags-engine manifest's extensions,
	// basenames and variant extensions that no earlier line already
	// claimed; a key already claimed above is left untouched. A manifest
	// load error here leaves nothing registered — the same fail-open
	// convention as dialectgate.go's DialectRules — since
	// TestDialectManifests already fails the build on a bad manifest.
	if ds, dErr := extractor.LoadDialects(); dErr == nil {
		for _, d := range ds {
			if d.Engine != "tags" || refusedDialects[d.ID] {
				continue
			}
			keys := append([]string(nil), d.Match.Extensions...)
			keys = append(keys, d.Match.Basenames...)
			for _, v := range d.Variants {
				keys = append(keys, v.Extensions...)
			}
			var e extractor.Extractor
			for _, k := range keys {
				if _, claimed := r.exts[k]; claimed {
					continue
				}
				if e == nil {
					var nerr error
					e, nerr = extractor.NewTSExtractor(d.ID)
					if nerr != nil {
						return nil, fmt.Errorf("tsextract %s: %w", d.ID, nerr)
					}
				}
				r.exts[k] = e
			}
			// A dialect that claims an extension only through match.sniff
			// (MATLAB's .m, shared with Objective-C, LB-Q-matlab) has no
			// r.exts key: registering the extension would claim every file
			// with it. Ingest's classifier decides per file
			// (langclass.ClassifyDialect, sniffedExtractor).
			if d.Match.Sniff != nil {
				if e == nil {
					var nerr error
					e, nerr = extractor.NewTSExtractor(d.ID)
					if nerr != nil {
						return nil, fmt.Errorf("tsextract %s: %w", d.ID, nerr)
					}
				}
				r.sniffExts[d.ID] = e
				for _, x := range d.Match.Sniff.Extensions {
					r.sniffExt[strings.ToLower(x)] = true
				}
			}
			if err := registerTagsGlobs(r, d, e); err != nil {
				return nil, err
			}
		}
		registerProxyDialects(r, ds)
		registerHCLDialects(r, ds)
	}

	// The header router reads an Objective-C header (an @interface, @protocol or
	// @implementation, or an #import with no C++ signal) with the Objective-C
	// dialect the manifest loop registered (LB-Q-objective-c): one router, one
	// verdict (extractor.HeaderDialect).
	if h, ok := r.exts[".h"].(*extractor.CHeaderExtractor); ok {
		if objc := r.sniffExts["objective-c"]; objc != nil {
			h.WithObjC(objc)
		}
	}

	r.linkHostedParsers()
	return r, nil
}

// linkHostedParsers lets the component hosts (Vue, Svelte, Astro) read their
// hosted TypeScript, JavaScript and CSS ranges on the parsers the pipeline's
// own .ts, .js and .css extractors lease (extractor.LinkHostedParsers,
// LB-F550): one pooled module per grammar variant, not one per host as well.
func (r *Router) linkHostedParsers() {
	all := make([]extractor.Extractor, 0, len(r.exts)+len(r.sniffExts))
	for _, e := range r.exts {
		all = append(all, e)
	}
	for _, e := range r.sniffExts {
		all = append(all, e)
	}
	extractor.LinkHostedParsers(all)
}

// registerTagsGlobs wires a tags dialect that claims a file by a path glob
// alone (jenkinsfile's **/vars/*.groovy, LB-F373), which has no r.exts key
// for it: the glob's extension sends the file to the classifier
// (sniffedExtractor, langclass.ClassifyDialect), which claims it only when the
// glob matches, so a .groovy file elsewhere stays unclaimed (LB-Q-groovy-rest).
// e is the dialect's extractor when the loop already built one.
func registerTagsGlobs(r *Router, d extractor.Dialect, e extractor.Extractor) error {
	for _, g := range d.Match.Globs {
		x := filepath.Ext(g)
		if x == "" || strings.ContainsAny(x, "*?[") {
			continue
		}
		if e == nil {
			var nerr error
			e, nerr = extractor.NewTSExtractor(d.ID)
			if nerr != nil {
				return fmt.Errorf("tsextract %s: %w", d.ID, nerr)
			}
		}
		r.sniffExts[d.ID] = e
		r.sniffExt[strings.ToLower(x)] = true
	}
	return nil
}

// registerProxyDialects wires the native proxy dialects (LB-Q-nginx,
// LB-Q-haproxy, LB-Q-caddyfile; LB-F101): each manifest basename and
// extension (nginx.conf, haproxy.cfg, Caddyfile, .caddyfile) is a r.exts key,
// so ingest and ReingestFile find it on their fast path; every other file a
// manifest claims — by glob (sites-enabled/*, Caddyfile.*) or by content
// sniff (.conf, .cfg) — is dispatched by sniffedExtractor, which asks
// langclass.ClassifyDialect exactly as the ingest gate does, so a .conf no
// sniff claims (supervisord.conf, redis.conf) is never extracted and is
// counted ambiguous.
func registerProxyDialects(r *Router, ds []extractor.Dialect) {
	for _, d := range ds {
		e, ok := extractor.ProxyDialectExtractor(d.ID)
		if d.Engine != "native" || !ok {
			continue
		}
		for _, k := range append(append([]string(nil), d.Match.Basenames...), d.Match.Extensions...) {
			if _, claimed := r.exts[k]; !claimed {
				r.exts[k] = e
			}
		}
		r.sniffExts[d.ID] = e
		if sn := d.Match.Sniff; sn != nil {
			for _, x := range sn.Extensions {
				r.sniffExt[strings.ToLower(x)] = true
			}
		}
	}
}

// sniffedExtractor is the extractor of the dialect classification gave
// relPath to (design §5, LB-F9), for a file no r.exts key claims: a dialect
// that owns an extension only through match.sniff (MATLAB's .m, nginx's
// .conf, HAProxy's .cfg), and a native proxy dialect's file claimed by a
// manifest glob (sites-enabled/*, Caddyfile.*) or by an extension in another
// case (.Caddyfile); and a script with no extension, by the interpreter its
// shebang names (D4, O756, shebangdispatch.go): a shebang verdict is taken
// only for a file with no extension. ok is false when classification settles
// nothing — an ambiguous file never reaches an extractor (the ingest gate
// counts it before dispatch).
func (r *Router) sniffedExtractor(relPath string, content []byte) (extractor.Extractor, bool) {
	e, _, ok := r.sniffedRoute(relPath, content)
	return e, ok
}

// sniffedRoute is sniffedExtractor and the id of the dialect classification
// gave the file to.
func (r *Router) sniffedRoute(relPath string, content []byte) (extractor.Extractor, string, bool) {
	shebang := shebangCandidate(relPath, content)
	ext := strings.ToLower(filepath.Ext(relPath))
	// A case variant of a registered extension (main.Jenkinsfile beside the
	// manifest's .jenkinsfile, O1042) goes to the classifier, which matches
	// extensions case-insensitively; only a dialect sniffExts holds (a glob or
	// sniff dialect) is dispatched by it, so a .PY or a .TS stays unread.
	_, folded := r.exts[ext]
	if !shebang && !r.sniffExt[ext] && !folded && langclass.ClassifyDialect(proxyDialectRules(), relPath, nil).Dialect == "" {
		return nil, "", false
	}
	v := langclass.ClassifyDialect(DialectRules(), relPath, content)
	switch v.By {
	case langclass.ClassifiedBySniff, langclass.ClassifiedByGlob, langclass.ClassifiedByExtension, langclass.ClassifiedByBasename:
	case langclass.ClassifiedByShebang:
		if !shebang {
			return nil, "", false
		}
		e, ok := r.shebangExtractor(v.Dialect)
		return e, v.Dialect, ok
	default:
		return nil, "", false
	}
	e, ok := r.sniffExts[v.Dialect]
	return e, v.Dialect, ok
}

// refusedDialects are tags-engine dialects built and measured but refused by
// their plan row (docs/design/language-breadth.md §14.2): no file is routed to
// them, so their language stays disclosed as unsupported (the connector's
// generated table lists it; langbench.RefusedItems reads the same refusal from
// the plan for the tracker). swift: LB-Q-swift-rest — 36 of its 642
// calibration files (5.6%) parse with an error under the pinned grammar, over
// the 5% line. tcl: LB-Q-tcl-rest — 516 of its 827 calibration files (62.4%).
// vimscript: LB-Q-vimscript-rest — 3 of its 7 (42.9%). Dispatching one later
// is an ExtractorEpoch bump. Jinja2 is dispatched after its patched grammar
// passed the full 520-file oracle regrade and tenancy floor (LB-Q-jinja2-rest).
var refusedDialects = map[string]bool{"swift": true, "tcl": true, "vimscript": true}

// productOnlyDialects are the manifest dialects only the product's router
// reads: fathom's own formats, claimed through WithFormats (the fathomformat
// package) and never linked into the language library. A Reader without them
// reads these files as the generic reader of their extension does.
var productOnlyDialects = map[string]bool{
	"fathom-config": true, "fathom-plan-rows": true, "fathom-concerns": true, "fathom-layer-packs": true,
}

// ProductOnlyDialects is the sorted ids of the dialects only the product reads.
func ProductOnlyDialects() []string {
	out := make([]string, 0, len(productOnlyDialects))
	for id := range productOnlyDialects {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// DoorReadable reports whether a library Reader can read files of the manifest
// dialect id: false for a dialect whose plan row refused it and for one only
// the product reads. The language library lists no other dialect as readable.
func DoorReadable(id string) bool {
	return !refusedDialects[id] && !productOnlyDialects[id]
}

// RegisterExtractor registers an extractor for the given file extension
// (including leading dot, e.g. ".py"). It replaces any existing extractor for
// that extension.
func (r *Router) RegisterExtractor(ext string, e extractor.Extractor) {
	r.exts[ext] = e
	r.linkHostedParsers()
}

// ResolveExtractor is ingest's per-file dispatch: which extractor reads
// relPath, the ToolKind its observations carry, and whether a YAML file
// was left unclassified (never extracted, counted). Shared by extraction
// and ExtractForBench so the language-breadth harness measures exactly
// the dispatch ingest runs (LB-F23).
func (r *Router) ResolveExtractor(relPath string, content []byte, idx *SiblingIndex) (e extractor.Extractor, toolKind ToolKind, ok, unclassified bool) {
	e, toolKind, ok, unclassified, _ = r.resolveRoute(relPath, content, idx)
	return
}

// resolveRoute is ResolveExtractor and the id of the dialect the route settled
// on when only the route knows it: a file classification gave to a dialect by
// sniff, glob or shebang ("" for every other route, whose extractor, tool kind
// or nodes name the dialect). The language library's door reads it so a file
// read with nothing to emit still has a dialect.
func (r *Router) resolveRoute(relPath string, content []byte, idx *SiblingIndex) (e extractor.Extractor, toolKind ToolKind, ok, unclassified bool, routeDialect string) {
	base := filepath.Base(relPath)
	ext := filepath.Ext(relPath)
	if ke, kk, kok := r.checkovDispatch(relPath); kok {
		return ke, kk, true, false, "" // Checkov Python checks and YAML graph checks (LB-Q-checkov-policies): a manifest glob
	}
	if ce, ck, cok := r.cloudPolicyDispatch(relPath, content, idx); cok {
		// IAM policies, Azure Policy and Cloud Custodian files (LB-F138): the dialect's content sniff AND a decode check, never a file an earlier signal claims.
		return ce, ck, true, false, ""
	}
	if fe, fk, fok := r.formatDispatch(relPath, content); fok {
		return fe, fk, true, false, "" // .fathom/config.toml and docs/plans/*.md (LB-F219): a manifest glob, plans also by content
	}
	if ge, gk, gok := GatewayDispatch(relPath, content); gok {
		// Envoy, Kong and Traefik configuration (LB-F104): a manifest
		// basename or glob AND the doc spec's content sniff, never either alone.
		return ge, gk, true, false, ""
	}
	if pe, pk, pok := PolicyDispatch(relPath, content); pok {
		return pe, pk, true, false, "" // Kyverno and Gatekeeper files (LB-F134), before the Kubernetes verdict
	}
	if ce, ck, cok := CRDispatch(relPath, content, idx); cok {
		// Argo, Flux and Crossplane objects (LB-F149): every document of the
		// file is one dialect's, else the file stays Kubernetes.
		return ce, ck, true, false, ""
	}
	if te, tk, tok := r.TimoniDispatch(relPath, content, idx); tok {
		return te, tk, true, false, "" // Timoni modules, bundles and runtimes (LB-F216): the CUE extraction plus the Timoni entities
	}
	if ke, kk, kok := r.k8sEmbedDispatch(relPath, content, idx); kok {
		return ke, kk, true, false, "" // a manifest embedding a dashboard or an Alertmanager configuration (LB-F366, k8sembed.go)
	}
	switch {
	case ext == ".yaml" || ext == ".yml":
		switch {
		case strings.Contains(filepath.ToSlash(relPath), ".github/workflows/"):
			// A workflow is the github-actions dialect's (LB-F306).
			e, ok = r.toolExts[ToolGHA]
			toolKind = ToolGHA
		default:
			if hitE, hit := r.exts[base]; hit {
				// Already unambiguous by basename (Chart.yaml,
				// values.yaml, kustomization.*, compose.*,
				// docker-compose.*) — no content sniff needed.
				e, ok = hitE, true
				toolKind = toolKindForBasename(base)
			} else if ae, ak, aok := AppFrameworkDispatch(relPath, content); aok {
				e, ok, toolKind = ae, true, ak // a Pulumi stack file, by the pulumi-yaml glob (LB-F146)
			} else {
				kind := Classify(relPath, content, idx)
				toolKind = kind
				if kind == ToolUnclassified {
					if ae, ak, aok := AzurePipelineDispatch(relPath, content, idx); aok {
						return ae, ak, true, false, ""
					}
					if pe, pk, pok := r.packDispatch(relPath, content); pok {
						return pe, pk, true, false, "" // a pack dialect claims a YAML file no built-in classified
					}
					return nil, kind, false, true, ""
				}
				e, ok = r.toolExts[kind]
				if !ok {
					if le := lateYAMLExtractor(kind); le != nil {
						e, ok = le, true // a late YAML dialect (lateyamldispatch.go)
					}
				}
			}
		}
	case ext == ".cue":
		// Classify never changes which extractor runs for .cue files —
		// only the ToolKind tag recorded on the resulting observations.
		e, ok = r.exts[ext]
		toolKind = Classify(relPath, content, idx)
	default:
		if ge, gok := r.goTemplateDispatch(relPath, content, idx); gok {
			return ge, "", true, false, ""
		}
		// Unchanged fast path: try full basename first (e.g. "go.mod"),
		// then extension.
		e, ok = r.exts[base]
		if !ok && ext == ".json" && cloudFormationJSON(content) {
			// A CloudFormation template written as JSON (LB-Q-cloudformation):
			// its content, not its extension, says what it is.
			e, ok = r.toolExts[ToolCloudFormation]
			toolKind = ToolCloudFormation
		}
		if !ok && ext == ".json" && openAPIJSON(content) {
			// An OpenAPI or Swagger document written as JSON (LB-Q-openapi):
			// the same decision as a YAML one's top-level openapi:/swagger:.
			e, ok = r.toolExts[ToolOpenAPI]
			toolKind = ToolOpenAPI
		}
		if !ok && ext == ".json" && grafanaDashboardJSON(content) {
			// A Grafana dashboard (LB-F365): its content, never its name.
			if ge := lateYAMLExtractor(ToolGrafanaDashboard); ge != nil {
				e, ok, toolKind = ge, true, ToolGrafanaDashboard
			}
		}
		if !ok {
			e, toolKind, ok = AppFrameworkDispatch(relPath, content) // an ARM template or parameters file, by content (LB-F146)
		}
		if !ok {
			e, toolKind, ok = JSONSchemaDispatch(relPath, content) // a JSON Schema document, by its $schema or *.schema.json (LB-Q-json-schema)
		}
		if !ok && r.pack != nil {
			// With a pack layer the sniffed built-ins come before it: an
			// extensionless shebang script, nginx's sites-enabled/* and
			// Caddyfile.* are a built-in's whatever a pack glob matches, and r.owned
			// cannot see them (design §6, "after the specific built-ins").
			e, routeDialect, ok = r.sniffedRoute(relPath, content)
		}
		if !ok && !r.owned(strings.ToLower(ext)) {
			// The pack layer: after every specific built-in claim above, before the
			// extension's generic fallback, so a pack dialect can read a .json or .toml
			// file by basename, glob or sniff (design §6). A file whose extension a
			// built-in dialect owns is never the pack's, whatever its glob matches.
			e, toolKind, ok = r.packDispatch(relPath, content)
		}
		if !ok {
			e, ok = r.byExt(ext)
		}
		if !ok && r.pack == nil {
			e, routeDialect, ok = r.sniffedRoute(relPath, content)
		}
	}
	return e, toolKind, ok, false, routeDialect
}
