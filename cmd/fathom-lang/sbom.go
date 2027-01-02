package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/export"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const sbomUsage = `usage:
  fathom-lang sbom [-root DIR] [-statement] [-crypto]

Emit CycloneDX 1.6 JSON for external inputs the inventory observes. Each
component carries written evidence. The composition names coverage stops.
Language packages that source files import are components with their import
sites. The list holds direct written imports and no transitive package.

With -crypto (provisional), each algorithm and key size that a call of the
covered Go and Python packages names is a cryptographic-asset component with
its call sites. An algorithm that was not read is counted, never a component.
It gives no strength or quantum-safety verdict.

With -statement, wrap the document in an unsigned in-toto v1 Statement whose
subjects are the files read, each with its SHA-256. A refusal prints nothing
and names its reason: no-subject, subject-withheld or subject-unknown.
`

// sbomProperty names the writer's property type for the provenance test, which builds one.
type sbomProperty = export.BOMProperty

func cmdSBOM(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("sbom", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	flags.SetOutput(io.Discard)
	root := flags.String("root", ".", "repository root")
	statement := flags.Bool("statement", false, "wrap the document in an in-toto Statement")
	crypto := flags.Bool("crypto", false, "add a component per cryptography algorithm and key size")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err := fmt.Fprint(out, sbomUsage)
			return err
		}
		return usageError{errors.New("invalid sbom flags. See fathom-lang sbom -h")}
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("sbom takes no PATH")}
	}
	reading := beginProvenance(ctx, provenanceSource{dir: *root})
	repo, err := openTreeRoot(*root)
	if err != nil {
		return err
	}
	defer repo.Close()
	memory, err := parseSize(defaultMaxMemory)
	if err != nil {
		return err
	}
	reader, err := lang.New()
	if err != nil {
		return err
	}
	states := map[string]string{}
	for _, dialect := range reader.CapabilityMatrix().Dialects {
		for _, capability := range dialect.Capabilities {
			if capability.Name == "inputs" {
				states[dialect.ID] = capability.State
			}
		}
	}
	reader.Close()

	ctx, cancel := context.WithTimeout(ctx, treeLimits(ctx).timeout())
	defer cancel()
	files, skipped, _ := readTreeFiles(ctx, repo, treeLimits(ctx), memory)
	imports, dependencyStops, skipped, err := sbomImports(ctx, repo.FS(), files, skipped)
	if err != nil {
		return err
	}
	input := sbomInput(view.Inventory(files), files, skipped, states)
	input.Imports = imports
	input.Stops = append(input.Stops, dependencyStops...)
	var cryptoSkips []view.TreeSkip
	if *crypto {
		if input.Crypto, cryptoSkips, err = sbomCrypto(ctx, repo.FS()); err != nil {
			return err
		}
	}
	header, err := reading.finish(ctx, flags)
	if err != nil {
		return err
	}
	// The subjects are read before the bill redacts the paths, so the writer sees each one and refuses it.
	var subjects []export.Subject
	if *statement {
		if subjects, err = statementSubjects(header.Trees); err != nil {
			return err
		}
	}
	// The bill withholds a credential-shaped path, so its input list does too.
	for _, tree := range header.Trees {
		if tree.Inputs != nil {
			for i := range *tree.Inputs {
				if in := &(*tree.Inputs)[i]; export.SafePath(in.Path) == "" {
					in.Path, in.PathUnknown = "", "credential-shaped-path"
				}
			}
		}
	}
	data, err := json.Marshal(header)
	if err != nil {
		return err
	}
	input.Provenance = string(data)
	if !*statement {
		if err := export.WriteCycloneDX(out, input); err != nil {
			return err
		}
		return sbomExit(ctx, skipped, cryptoSkips)
	}
	var doc bytes.Buffer
	if err := export.WriteCycloneDX(&doc, input); err != nil {
		return err
	}
	if err := export.WriteStatement(out, subjects, doc.Bytes()); err != nil {
		return err
	}
	return sbomExit(ctx, skipped, cryptoSkips)
}

// sbomExit fails when either read of the tree was incomplete.
func sbomExit(ctx context.Context, skipped []linkSkip, cryptoSkips []view.TreeSkip) error {
	const message = "sbom tree read incomplete; see metadata properties"
	if err := treeReadExit(ctx, skipped, message); err != nil {
		return err
	}
	for i, skip := range cryptoSkips {
		// The table has no row for the file's language. The metadata names it and the read is whole.
		if skip.Reason == view.SkipUnmeasuredDialect {
			continue
		}
		if err := treeReadExit(ctx, cryptoSkips[i:i+1], message); err != nil {
			return err
		}
	}
	return nil
}

// sbomCrypto reads the cryptography calls of the tree as the writer's plain rows.
func sbomCrypto(ctx context.Context, repo fs.FS) (*export.CryptoRead, []view.TreeSkip, error) {
	limits := treeLimits(ctx)
	got, err := view.ReadCallKeys(ctx, repo, "crypto", view.TreeOptions{
		MaxEntries: limits.entries, MaxFiles: limits.files, MaxBytes: limits.bytes,
		MaxFileBytes: limits.fileBytes, Timeout: limits.timeout(),
	})
	if err != nil {
		return nil, nil, err
	}
	read := &export.CryptoRead{Packages: got.Packages}
	for _, site := range got.Sites {
		read.Sites = append(read.Sites, export.CryptoSite{Path: site.Path, Line: int(site.Range.Line),
			Column: int(site.Range.Col), Class: site.Class, Algorithm: site.Algorithm, KeySize: site.KeySize})
	}
	for _, skip := range got.Skipped {
		if skip.Reason != "vcs-metadata" {
			read.Skipped = append(read.Skipped, export.CoverageStop{Path: skip.Path, Reason: skip.Reason, Subtree: skip.Subtree})
		}
	}
	return read, got.Skipped, nil
}

// statementSubjects lists every input file the header covers, with its digest. A tree with no input list leaves
// its files unknown, so the caller refuses the Statement rather than write it short.
func statementSubjects(trees []provenanceTree) ([]export.Subject, error) {
	var subjects []export.Subject
	for _, tree := range trees {
		if tree.Inputs == nil {
			return nil, errors.New("subject-unknown: a tree's input files are unknown")
		}
		for _, in := range *tree.Inputs {
			subjects = append(subjects, export.Subject{Path: in.Path, SHA256: strings.TrimPrefix(in.Digest, "sha256:")})
		}
	}
	return subjects, nil
}

// sbomInput converts the tree read into the writer's input. The verb decides which paths the read did not
// cover: the writer redacts and orders them.
func sbomInput(inventory []view.InventoryEntry, files []view.FileResult, skipped []linkSkip, states map[string]string) export.Input {
	stops := make(map[export.CoverageStop]bool)
	for _, skip := range skipped {
		if skip.Reason != "vcs-metadata" {
			stops[export.CoverageStop{Path: skip.Path, Reason: skip.Reason, Subtree: skip.Subtree}] = true
		}
	}
	for _, file := range files {
		switch {
		case file.Err != "":
			if file.Err != "vcs-metadata" {
				stops[export.CoverageStop{Path: file.Path, Reason: file.Err}] = true
			}
		case file.Result.Skipped != "":
			stops[export.CoverageStop{Path: file.Path, Reason: file.Result.Skipped}] = true
		case file.Result.Incomplete:
			stops[export.CoverageStop{Path: file.Path, Reason: "read-incomplete"}] = true
		default:
			switch file.Result.Dialect {
			case "dockerfile", "docker-compose", "kubernetes", "github-actions", "terraform", "helm":
				covered := states[file.Result.Dialect] == "proven"
				if file.Result.Dialect == "helm" {
					// LX-24 measured dependency declarations in Chart.yaml.
					// A template or values file shares the dialect only.
					covered = covered && path.Base(file.Path) == "Chart.yaml" &&
						slices.ContainsFunc(file.Result.Symbols, func(s lang.Symbol) bool { return s.Kind == "HelmChart" })
				}
				if !covered {
					stops[export.CoverageStop{Path: file.Path, Reason: "input-capability-unproven"}] = true
				}
			default:
				stops[export.CoverageStop{Path: file.Path, Reason: "outside-inventory-dialects"}] = true
			}
		}
	}
	in := export.Input{Inventory: make([]export.InventoryEntry, 0, len(inventory))}
	for _, item := range inventory {
		in.Inventory = append(in.Inventory, export.InventoryEntry{
			Kind: string(item.Kind), Reference: item.Reference, PinClass: item.PinClass,
			ValueClass: item.ValueClass, Registry: item.Registry, Repository: item.Repository,
			Constraint: item.Constraint,
			Source: export.InputSite{Path: item.Source.Path, Entity: item.Source.Entity,
				Fact: item.Source.Fact, Line: item.Source.Line},
		})
	}
	for stop := range stops {
		in.Stops = append(in.Stops, stop)
	}
	return in
}

// sbomImports reads the dependencies of files and returns their external imports, the coverage stops of the
// source files the reader did not finish, and skipped with the reader's own stops.
func sbomImports(ctx context.Context, repo fs.FS, files []view.FileResult, skipped []linkSkip) ([]export.Import, []export.CoverageStop, []linkSkip, error) {
	var inputs []deps.Input
	for _, file := range files {
		if file.Err == "" || file.Err == "unreadable" && file.Path != "." {
			inputs = append(inputs, deps.Input{Path: file.Path})
		}
	}
	imports := []export.Import{}
	if len(inputs) == 0 {
		return imports, nil, skipped, nil
	}
	reader, err := deps.New()
	if err != nil {
		return nil, nil, nil, err
	}
	dependencies, readStops := readFactsDependencies(ctx, reader, repo, inputs)
	var stops []export.CoverageStop
	for _, file := range dependencies {
		// The inventory owns the coverage of its own dialects, and they import no language package.
		switch file.Dialect {
		case "dockerfile", "docker-compose", "kubernetes", "github-actions", "terraform", "helm":
			continue
		}
		var codes []string
		for _, unknown := range file.Unknowns {
			codes = append(codes, string(unknown.Code))
		}
		if len(codes) == 0 && !file.Complete {
			codes = []string{"dependency-incomplete"}
		}
		slices.Sort(codes)
		for _, code := range slices.Compact(codes) {
			stops = append(stops, export.CoverageStop{Path: file.Path, Reason: code})
		}
		for _, edge := range file.Edges {
			if edge.Resolution == deps.ResolvedExternal && (edge.Kind == deps.KindImport || edge.Kind == deps.KindInclude) {
				imports = append(imports, export.Import{Path: file.Path, Line: edge.Line,
					URL: edge.PackageURL, Withheld: edge.PackageWithheld, Implied: edge.Implied})
			}
		}
	}
	return imports, stops, append(skipped, readStops...), nil
}
