package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/iac"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

type factsReport struct {
	SchemaVersion       int                    `json:"schema_version"`
	Files               []factsFile            `json:"files"`
	Resources           []resourceResult       `json:"resources"`
	Coverage            []iac.ResourceCoverage `json:"coverage"`
	Inventory           []view.InventoryEntry  `json:"inventory"`
	Dependencies        []deps.FileDeps        `json:"dependencies"`
	Links               []view.Link            `json:"links"`
	DeclaredVersions    []view.DeclaredVersion `json:"declared_versions"`
	Suppressions        []factsSuppressions    `json:"suppressions"`
	DeferredLinks       int                    `json:"deferred_link_sites"`
	UnavailableSections []factState            `json:"unavailable_sections"`
	FilesRead           int                    `json:"files_read"`
	Skipped             []linkSkip             `json:"skipped"`
	Provenance          *provenance            `json:"provenance,omitempty"`
}

type factsFile struct {
	Path         string         `json:"path"`
	Dialect      string         `json:"dialect"`
	Error        string         `json:"error,omitempty"`
	Incomplete   bool           `json:"incomplete"`
	Skipped      string         `json:"skipped,omitempty"`
	Capabilities []factState    `json:"capabilities"`
	Facts        []lang.Fact    `json:"facts,omitempty"`
	Unresolved   []factsUnknown `json:"unresolved,omitempty"`
}

// factsSuppressions is one file with a suppression marker, or one that was not read for them.
type factsSuppressions struct {
	Path string `json:"path"`
	view.Suppressions
}

type factState struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
}

type factsUnknown struct {
	From   string `json:"from"`
	Edge   string `json:"edge"`
	Reason string `json:"reason"`
	Line   int    `json:"line"`
}

const factsUsage = `usage:
  fathom-lang facts [-root DIR] [-values]

Compose written facts, inventory, direct dependencies, link disclosures,
declared language and tool versions, inline suppressions and resources into one JSON policy input. -values includes resource fields the source
reader admits, and the declared IDL field types with their unread reasons. The document identifies unavailable sections.
`

func cmdFacts(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	flags := flag.NewFlagSet("facts", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	flags.SetOutput(io.Discard)
	root := flags.String("root", ".", "repository root")
	values := flags.Bool("values", false, "include resource values and declared IDL field types")
	child := flags.Bool("supervised-child", false, "read bounded resource inputs from the parent (internal)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err := fmt.Fprint(out, factsUsage)
			return err
		}
		return usageError{errors.New("invalid facts flags. See fathom-lang facts -h")}
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("facts takes no PATH")}
	}
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return err
	}
	cfg := resourcesConfig{deadline: iac.DefaultReadDeadline, values: *values}
	if *child {
		return serveFactsResources(ctx, cfg, memory, in, unredacted(out))
	}
	rootAbs, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	reading := beginProvenance(ctx, provenanceSource{dir: rootAbs})
	repo, err := openTreeRoot(rootAbs)
	if err != nil {
		return err
	}
	defer repo.Close()

	reader, err := lang.New()
	if err != nil {
		return err
	}
	matrix := reader.CapabilityMatrix()
	reader.Close()

	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	limits := treeLimits(ctx)
	files, skipped, count := readTreeFiles(ctx, repo, limits, memory)
	budget := linkByteBudget{remaining: limits.bytes, perFile: limits.fileBytes}
	for i, file := range files {
		if file.Err != "" || file.Result.Language != "bazel" && file.Result.Dialect != "rego" && (file.Result.Dialect != "generic-json" || file.Result.Skipped != "") {
			continue
		}
		if src, err := budget.readFile(repo, file.Path); err != nil {
			files[i].Result.Incomplete = true
		} else {
			discloseJSONManifest(&files[i].Result, src)
			discloseBazelFetches(file.Path, &files[i].Result, src)
			discloseRegoTypes(&files[i].Result, src)
		}
	}
	report, inputs := projectFacts(files, matrix, *values)
	report.FilesRead, report.Skipped = count, skipped
	if len(inputs) > 0 {
		dependencyReader, err := deps.New()
		if err != nil {
			return err
		}
		dependencies, stops := readFactsDependencies(ctx, dependencyReader, repo.FS(), inputs)
		report.Dependencies = dependencies
		report.Skipped = append(report.Skipped, stops...)
	}
	report.DeclaredVersions = view.ReadDeclaredVersions(versionFiles(repo, files, skipped, limits))
	report.Suppressions = factsSuppressionRows(ctx, repo, files, skipped, limits)
	var unread []string
	report.Resources, unread = factsResources(ctx, repo, files, cfg, limits, memory)
	report.Coverage = factsCoverage(files, skipped, report.Resources, unread)
	for _, row := range report.Resources {
		if row.Error != "" {
			report.Skipped = append(report.Skipped, linkSkip{Path: row.Path, Reason: "resource-read-incomplete"})
		}
	}
	slices.SortFunc(report.Skipped, func(a, b linkSkip) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Reason, b.Reason))
	})
	if report.Skipped == nil {
		report.Skipped = []linkSkip{}
	}
	report.Provenance, err = reading.finish(ctx, flags)
	if err != nil {
		return err
	}
	if err := writeDocument(out, "facts", report); err != nil {
		return err
	}
	return treeReadExit(ctx, report.Skipped, "facts tree read incomplete; see skipped paths")
}

func readFactsDependencies(ctx context.Context, reader *deps.Reader, repo fs.FS, inputs []deps.Input) ([]deps.FileDeps, []linkSkip) {
	repo = view.WithoutByteOrderMarks(repo)
	files, err := reader.ReadFiles(ctx, repo, inputs)
	var stops []linkSkip
	if errors.Is(err, deps.ErrInput) {
		// ReadFile checks the same input admission before honoring cancellation.
		// Probe that admission without opening a source or performing resolution.
		admission, cancel := context.WithCancel(ctx)
		cancel()
		admitted := make([]deps.Input, 0, len(inputs))
		for _, input := range inputs {
			if _, err := reader.ReadFile(admission, repo, input, nil); errors.Is(err, deps.ErrInput) {
				stops = append(stops, linkSkip{Path: input.Path, Reason: "dependency-input-refused"})
				continue
			}
			admitted = append(admitted, input)
		}
		err = nil
		if len(admitted) != 0 {
			files, err = reader.ReadFiles(ctx, repo, admitted)
		}
	}
	if err != nil {
		stops = append(stops, linkSkip{Path: ".", Reason: "dependency-read-incomplete", Subtree: true})
	}
	return slices.DeleteFunc(files, func(file deps.FileDeps) bool { return file.Dialect == "" }), stops
}

func projectFacts(files []view.FileResult, matrix lang.CapabilityMatrix, values bool) (factsReport, []deps.Input) {
	byDialect := make(map[string]lang.DialectCapabilities, len(matrix.Dialects))
	for _, dialect := range matrix.Dialects {
		byDialect[dialect.ID] = dialect
	}
	report := factsReport{
		SchemaVersion: schemaVersion, Files: []factsFile{},
		UnavailableSections: []factState{{Name: "checks", State: "unmeasured", Reason: "syntax-check-view-not-published"}},
		Inventory:           view.Inventory(files), Links: []view.Link{}, Dependencies: []deps.FileDeps{},
	}
	for _, link := range view.TreeLinks(files) {
		if (link.Status == "unknown" || link.Status == "missing") && link.To == nil && len(link.Checks) == 0 {
			report.Links = append(report.Links, link)
		} else {
			report.DeferredLinks++
		}
	}
	var inputs []deps.Input
	for _, file := range files {
		if file.Err == "vcs-metadata" {
			continue
		}
		result := file.Result
		row := factsFile{
			Path: file.Path, Dialect: result.Dialect, Error: file.Err,
			Incomplete: result.Incomplete || file.Err != "" || result.Skipped != "", Skipped: result.Skipped, Capabilities: []factState{},
		}
		dialect := byDialect[result.Dialect]
		for _, cap := range dialect.Capabilities {
			row.Capabilities = append(row.Capabilities, factState{cap.Name, cap.State, cap.Reason})
		}
		// Dependency admission belongs to its reader. A bounded file can have
		// a deps dialect even when extract skipped it or could not decode it.
		if file.Err == "" || file.Err == "unreadable" && file.Path != "." {
			inputs = append(inputs, deps.Input{Path: file.Path})
		}
		for _, fact := range result.Facts {
			if admittedPolicyFact(result.Dialect, fact.Key) || values && idlValueFact(result.Dialect, fact.Key) {
				row.Facts = append(row.Facts, fact)
			}
		}
		for _, unknown := range result.Unresolved {
			if admittedPolicyFact(result.Dialect, unknown.Edge) || result.Dialect == "dockerfile" && unknown.Edge == "docker.from" ||
				result.Dialect == "dockerfile" && (unknown.Edge == "docker.add" || unknown.Edge == "docker.run") ||
				result.Dialect == "bazel" && unknown.Edge == "bazel.fetch" ||
				result.Dialect == "generic-json" && unknown.Edge == "k8s.env" {
				row.Unresolved = append(row.Unresolved, factsUnknown{unknown.From, unknown.Edge, unknown.Reason, unknown.Line})
			}
		}
		report.Files = append(report.Files, row)
	}
	return report, inputs
}

// idlValueFact admits, under -values only, the declared type of an IDL field
// and the reason a type's fields may be short.
func idlValueFact(dialect, key string) bool {
	return (dialect == "protobuf" || dialect == "openapi") &&
		(key == "idl.unread" || strings.HasPrefix(key, "idl.fieldtype."))
}

// These are the scalar facts admitted into the policy document. Inventory and
// resources keep the classification and withholding of their source views.
func admittedPolicyFact(dialect, key string) bool {
	switch key {
	case "image.registry", "image.repository", "image.tag", "image.digest", "image.pin_class", "image.value_class":
		return true
	case "gha.uses.reference", "gha.uses.pin_class", "gha.workflow.permissions", "gha.job.permissions", "gha.script.expression",
		"gha.workflow.trigger", "gha.checkout.persist", "gha.checkout.ref":
		return dialect == "github-actions"
	}
	for _, prefix := range []string{"gha.workflow.env", "gha.job.env", "gha.step."} {
		if strings.HasPrefix(key, prefix) {
			return dialect == "github-actions"
		}
	}
	if strings.HasPrefix(key, "docker.add.") || strings.HasPrefix(key, "docker.download.") {
		return dialect == "dockerfile"
	}
	if strings.HasPrefix(key, "rego.type.") {
		return dialect == "rego"
	}
	if strings.HasPrefix(key, "bazel.fetch.") {
		return dialect == "bazel"
	}
	if strings.HasPrefix(key, "k8s.env.") || strings.HasPrefix(key, "k8s.envfrom.") {
		return dialect == "kubernetes"
	}
	if key == "compose.env" || key == "compose.envfile" ||
		strings.HasPrefix(key, "compose.env.") || strings.HasPrefix(key, "compose.envfile.") {
		return dialect == "docker-compose"
	}
	return dialect == "github-actions" && strings.HasSuffix(key, ".grant") &&
		(strings.HasPrefix(key, "gha.workflow.permissions.") || strings.HasPrefix(key, "gha.job.permissions."))
}

type factsResource struct {
	Set          *iac.ResourceSet `json:"set,omitempty"`
	Inapplicable bool             `json:"inapplicable,omitempty"`
}

// The facts report carries each resource error as text. Keep these messages in
// sync with the grounds used by resourceErrorGround.
const (
	factsResourceDeadline = "resource tree read reached its deadline"
	factsResourceCanceled = "resource tree read was canceled"
	factsResourceLimit    = "resource input exceeds its byte limit"
	factsResourceUnread   = "resource input could not be read"
)

// factsResources returns a row per file a resource reader takes, and the paths that hold a manifest none takes.
func factsResources(ctx context.Context, repo *os.Root, files []view.FileResult, cfg resourcesConfig, limits linkLimits, memory uint64) ([]resourceResult, []string) {
	sup := supervisor[*factsResource]{
		deadline: cfg.deadline, memory: memory,
		task: task[*factsResource]{
			childArgs: func(string, uint64) []string {
				args := []string{"facts", "-supervised-child"}
				if cfg.values {
					args = append(args, "-values")
				}
				return args
			},
			killed: func(path, reason string) entry[*factsResource] {
				failure := killedResources(path, reason)
				return entry[*factsResource]{Path: failure.Path, Error: failure.Error}
			},
			abandoned: func(fr entry[*factsResource]) bool {
				return resourcesAbandoned(resourceResult{Error: fr.Error})
			},
		},
	}
	defer sup.kill()
	out := []resourceResult{}
	var unread []string
	budget := linkByteBudget{remaining: limits.bytes, perFile: limits.fileBytes}
	for _, file := range files {
		if file.Err != "" || !maybeResourcePath(file.Path) {
			continue
		}
		switch file.Result.Skipped {
		case lang.SkipBinary, lang.SkipGenerated:
			continue
		}
		if err := ctx.Err(); err != nil {
			reason := factsResourceCanceled
			if errors.Is(err, context.DeadlineExceeded) {
				reason = factsResourceDeadline
			}
			out = append(out, resourceResult{Path: file.Path, Error: reason})
			continue
		}
		src, err := budget.readFile(repo, file.Path)
		if err != nil {
			reason := factsResourceUnread
			if errors.Is(err, errLinksByteLimit) || errors.Is(err, errPathFilterSize) {
				reason = factsResourceLimit
			}
			out = append(out, resourceResult{Path: file.Path, Error: reason})
			continue
		}
		request, _ := json.Marshal(linkSource{Path: file.Path, Src: src})
		row, err := sup.readInput(ctx, string(request), file.Path)
		switch {
		case err != nil:
			out = append(out, resourceResult{Path: file.Path, Error: "resource reader could not finish"})
		case row.Error != "":
			out = append(out, resourceResult{Path: file.Path, Error: row.Error})
		case row.Result == nil:
			out = append(out, resourceResult{Path: file.Path, Error: "resource reader returned no observation"})
		case !row.Result.Inapplicable:
			out = append(out, resourceResult{Path: file.Path, Result: row.Result.Set})
		case mayHoldJSONManifest(file.Path, file.Result.Dialect, src):
			unread = append(unread, file.Path)
		}
	}
	return out, unread
}

// versionFiles loads the bytes of the files that can declare a version.
func versionFiles(repo *os.Root, files []view.FileResult, skipped []linkSkip, limits linkLimits) []view.VersionFile {
	// A tree read that listed no file returns its skips only beside the files.
	if len(files) == 0 {
		for _, skip := range skipped {
			files = append(files, view.FileResult{Path: skip.Path, Err: skip.Reason})
		}
	}
	budget := linkByteBudget{remaining: limits.bytes, perFile: limits.fileBytes}
	out := make([]view.VersionFile, 0, len(files))
	for _, file := range files {
		row := view.VersionFile{Path: file.Path, Dialect: file.Result.Dialect, Err: file.Err}
		switch file.Result.Skipped {
		case lang.SkipOversize, lang.SkipNotLinked, lang.SkipBusy, lang.SkipDeadline:
			row.Err = file.Result.Skipped
		}
		// Version control metadata is never part of the tree being read.
		if row.Err == "vcs-metadata" {
			continue
		}
		if row.Err == "" && view.DeclaresVersions(row.Path, row.Dialect) {
			src, err := budget.readFile(repo, row.Path)
			if err != nil {
				row.Err = "unread"
			}
			row.Src = src
		}
		out = append(out, row)
	}
	return out
}

// factsSuppressionRows reads the suppression markers of every file of a language that has them.
func factsSuppressionRows(ctx context.Context, repo *os.Root, files []view.FileResult, skipped []linkSkip, limits linkLimits) []factsSuppressions {
	// A tree read that listed no file returns its skips only beside the files.
	if len(files) == 0 {
		for _, skip := range skipped {
			files = append(files, view.FileResult{Path: skip.Path, Err: skip.Reason})
		}
	}
	budget := linkByteBudget{remaining: limits.bytes, perFile: limits.fileBytes}
	out := []factsSuppressions{}
	for _, file := range files {
		dialect := view.SuppressionDialect(file.Path)
		// A path with no extension that was not read may be a directory that holds any language.
		unlisted := file.Err != "" && file.Err != "vcs-metadata" && (path.Ext(file.Path) == "" || file.Path == ".")
		if file.Err == "vcs-metadata" || dialect == "" && !unlisted {
			continue
		}
		read := view.Suppressions{Reason: cmp.Or(file.Err, file.Result.Skipped), Items: []view.Suppression{}}
		if read.Reason == "" && ctx.Err() != nil {
			read.Reason = lang.SkipDeadline
		}
		if read.Reason == "" {
			src, err := budget.readFile(repo, file.Path)
			if err != nil {
				read.Reason = "unread"
			} else {
				read = view.ReadSuppressions(ctx, file.Path, src, lang.Result{Dialect: dialect})
			}
		}
		if read.Reason != "" || len(read.Items) != 0 {
			out = append(out, factsSuppressions{file.Path, read})
		}
	}
	return out
}

func maybeResourcePath(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".tf", ".tofu", ".json", ".yaml", ".yml", ".template":
		return true
	default:
		return false
	}
}

func serveFactsResources(ctx context.Context, cfg resourcesConfig, memory uint64, in io.Reader, out io.Writer) error {
	return serveChild(ctx, memory, in, out, func(childHeader) (func(context.Context, string) (entry[*factsResource], error), func(), error) {
		read := func(ctx context.Context, request string) (entry[*factsResource], error) {
			var src linkSource
			if err := json.Unmarshal([]byte(request), &src); err != nil || !fs.ValidPath(src.Path) ||
				len(src.Src) > lang.DefaultMaxFileBytes {
				return entry[*factsResource]{}, errors.New("invalid supervised resource input")
			}
			if beforeRead != nil {
				beforeRead(src.Path)
			}
			row := entry[*factsResource]{Path: src.Path, Result: &factsResource{}}
			set, err := iac.ReadFile(ctx, src.Path, src.Src, cfg.options()...)
			var unsupported *iac.NoReaderError
			switch {
			case errors.As(err, &unsupported):
				row.Result.Inapplicable = true
			case ctx.Err() != nil:
				return entry[*factsResource]{}, ctx.Err()
			case err != nil:
				row.Error = err.Error()
			default:
				row.Result.Set = set
			}
			return row, nil
		}
		return read, func() {}, nil
	})
}
