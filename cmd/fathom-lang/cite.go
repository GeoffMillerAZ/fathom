package main

import (
	"context"
	"errors"
	"flag"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/claim"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

const citeUsage = `  fathom-lang cite [-root DIR] [-defines ADDRESS]... [-encloses ADDRESS:LINE]... [-imports PATH=TARGET]... [-occurs PATH:LINE=NAME]...

cite answers each claim with yes, no or unknown, a ground and the coverage record behind it. ADDRESS is PATH#KEY or
PATH#KEY~DISAMBIGUATOR. TARGET is a path in the tree or ECOSYSTEM:NAME, and only direct imports count. "no" needs
vouched coverage, which only imports and occurs can have. occurs says that NAME is written as an identifier on the
line, in Go and Python only, and never what it binds to. Exit 0 says that the claims were answered, not that they hold.
-claims FILE joins claims with all, any, not and forall over the files of a named set, and takes no other claim flag.
A set that was not read whole has one more member that is unknown.`

var _ = registerVerb(verbRecord{
	Name:        "cite",
	Usage:       citeUsage,
	Run:         cmdCite,
	Schemas:     []string{"cite", "claim-set"},
	Provisional: true,
})

type citeReport struct {
	SchemaVersion int           `json:"schema_version"`
	Claims        []claim.Cited `json:"claims"`
}

func cmdCite(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
	flags := flag.NewFlagSet("cite", flag.ContinueOnError)
	root := flags.String("root", ".", "directory the paths are relative to")
	document := flags.String("claims", "", "FILE: one document that joins claims")
	var claims []claim.Claim
	flags.Func("defines", "ADDRESS: its file declares the symbol", func(v string) error {
		claims = append(claims, claim.Claim{Kind: claim.Defines, Subject: v})
		return nil
	})
	flags.Func("encloses", "ADDRESS:LINE: the symbol's lines hold the line", func(v string) error {
		at := strings.LastIndexByte(v, ':')
		line, err := strconv.Atoi(v[at+1:])
		if at < 0 || err != nil {
			return errors.New("want ADDRESS:LINE")
		}
		claims = append(claims, claim.Claim{Kind: claim.Encloses, Subject: v[:at], Line: line})
		return nil
	})
	flags.Func("imports", "PATH=TARGET: the file imports the target", func(v string) error {
		path, target, ok := strings.Cut(v, "=")
		if !ok {
			return errors.New("want PATH=TARGET")
		}
		claims = append(claims, claim.Claim{Kind: claim.Imports, Subject: path, Target: target})
		return nil
	})
	flags.Func("occurs", "PATH:LINE=NAME: the line writes the identifier", func(v string) error {
		equals := strings.LastIndexByte(v, '=')
		at := strings.LastIndexByte(v[:max(equals, 0)], ':')
		if at < 0 {
			return errors.New("want PATH:LINE=NAME")
		}
		line, err := strconv.Atoi(v[at+1 : equals])
		if err != nil {
			return errors.New("want PATH:LINE=NAME")
		}
		claims = append(claims, claim.Claim{Kind: claim.Occurs, Subject: v[:at], Line: line, Name: v[equals+1:]})
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if *document != "" && flags.NArg() == 0 && len(claims) == 0 {
		return citeClaimSet(ctx, *root, *document, out)
	}
	if flags.NArg() != 0 || len(claims) == 0 || *document != "" {
		return usageError{errors.New("cite needs -claims alone, or at least one -defines, -encloses, -imports or -occurs, and takes no PATH")}
	}
	// With no files every claim is checked for its form before anything is read.
	if _, err := claim.CiteClaims(claims, nil); err != nil {
		return usageError{err}
	}
	files, err := readCited(ctx, *root, claims)
	if err != nil {
		return err
	}
	cited, err := claim.CiteClaims(claims, files)
	if err != nil {
		return err
	}
	return writeDocument(out, "cite", citeReport{SchemaVersion: schemaVersion, Claims: cited})
}

// readCited reads each file a claim is about once per family the claims cite. A file that was not read is left out.
func readCited(ctx context.Context, root string, claims []claim.Claim) ([]claim.File, error) {
	repo, err := openTreeRoot(root)
	if err != nil {
		return nil, err
	}
	defer repo.Close()
	ctx, stop := supervisedInterrupt(ctx)
	defer stop()
	symbols, imports, names := map[string]bool{}, map[string]bool{}, map[string][]string{}
	for _, c := range claims {
		path, err := c.Path()
		if err != nil {
			return nil, err
		}
		if c.Kind == claim.Occurs {
			names[path] = append(names[path], c.Name)
			continue
		}
		// The stat follows links and refuses one that leaves the root.
		if info, err := repo.Stat(filepath.FromSlash(path)); err != nil || !info.Mode().IsRegular() {
			continue
		}
		if c.Kind == claim.Imports {
			imports[path] = true
		} else {
			symbols[path] = true
		}
	}

	files := map[string]claim.File{}
	if len(symbols) > 0 {
		memory, err := parseSize(defaultMaxMemory)
		if err != nil {
			return nil, err
		}
		rootAbs, err := filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		read, _, err := extractSupervised(ctx, readConfig{deadline: lang.DefaultReadDeadline}, rootAbs, "", memory, nil, slices.Sorted(maps.Keys(symbols)))
		if err != nil {
			return nil, err
		}
		for i, path := range slices.Sorted(maps.Keys(symbols)) {
			f := claim.File{Path: path, Result: lang.Result{Skipped: string(coverage.CodeUnrecognized)}}
			if i < len(read) && read[i].Error == "" && read[i].Result != nil {
				f.Result = *read[i].Result
			}
			f.Coverage = []coverage.Record{claim.SymbolCoverage(f.Result)}
			files[path] = f
		}
	}
	if len(imports) > 0 {
		reader, err := deps.New()
		if err != nil {
			return nil, err
		}
		var inputs []deps.Input
		for _, path := range slices.Sorted(maps.Keys(imports)) {
			inputs = append(inputs, deps.Input{Path: path})
		}
		depCtx, cancel := context.WithTimeout(ctx, linksDeadline)
		read, _ := readFactsDependencies(depCtx, reader, repo.FS(), inputs)
		err = depCtx.Err()
		cancel()
		if err != nil {
			return nil, err
		}
		for _, fd := range read {
			f := files[fd.Path]
			f.Path = fd.Path
			f.Arcs, f.Coverage = importArcs(fd), append(f.Coverage, importCoverage(fd)...)
			files[fd.Path] = f
		}
	}
	if len(names) > 0 {
		rootAbs, err := filepath.Abs(root)
		if err != nil {
			return nil, err
		}
		for _, path := range slices.Sorted(maps.Keys(names)) {
			f := files[path]
			f.Path, f.Lexical = path, readLexical(ctx, repo, rootAbs, path, names[path])
			files[path] = f
		}
	}
	// Supervised reads can return a prefix without an error on cancellation.
	// Do not turn the missing suffix into ordinary unknown claims.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return slices.Collect(maps.Values(files)), nil
}

func importArcs(fd deps.FileDeps) []claim.Arc {
	var arcs []claim.Arc
	for _, e := range fd.Edges {
		if e.Kind != deps.KindImport {
			continue
		}
		arc := claim.Arc{To: e.To, Line: e.Line, Implied: e.Implied}
		if e.Resolution == deps.ResolvedUnknown {
			arc.To = ""
		}
		arcs = append(arcs, arc)
	}
	return arcs
}

func importCoverage(fd deps.FileDeps) []coverage.Record {
	return slices.DeleteFunc(deps.ProjectFileCoverage(fd), func(r coverage.Record) bool { return r.Family != claim.FamilyImports })
}
