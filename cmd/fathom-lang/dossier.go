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
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/change"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/export"
)

const dossierUsage = `  fathom-lang dossier [-root DIR]
      (provisional) one JSON document of the facts, sbom, inventory, check and cycles reports of the tree, and its components.
      Each section counts every file as read, skipped with a reason or not applicable, and carries its coverage.
      A report that failed reads unknown.
      A credential-shaped path is counted as skipped, path-withheld, and not listed. Exit 0 when every read was complete, 1 when one was not, 2 on misuse.`

var _ = registerVerb(verbRecord{
	Name:  "dossier",
	Usage: dossierUsage,
	Run: func(ctx context.Context, args []string, _ io.Reader, out, _ io.Writer) error {
		return cmdDossier(ctx, args, out)
	},
	Schemas:     []string{"dossier"},
	Provisional: true,
})

// dossierEntries is the most tree entries the dossier's own listing takes.
const dossierEntries = 1 << 20

func cmdDossier(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("dossier", flag.ContinueOnError)
	bounds := treeBoundFlags(flags)
	flags.SetOutput(io.Discard)
	root := flags.String("root", ".", "repository root")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, err := fmt.Fprintf(out, "usage:\n%s\n", dossierUsage)
			return err
		}
		return usageError{errors.New("invalid dossier flags. See fathom-lang dossier -h")}
	}
	ctx, cacheErr := bounds(ctx)
	if cacheErr != nil {
		return cacheErr
	}
	if flags.NArg() != 0 {
		return usageError{errors.New("dossier takes no PATH")}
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
	files, err := dossierFiles(ctx, repo.FS())
	if err != nil {
		return err
	}
	for i := range files {
		files[i].Withheld = export.SafePath(files[i].Path) == ""
	}
	var regular []string
	for _, f := range files {
		if f.Skip == "" {
			regular = append(regular, f.Path)
		}
	}
	// A walk is not in byte order, and check reports in the order it is asked.
	slices.Sort(regular)

	incomplete := false
	var stopped []linkSkip
	// read runs one verb. A verb that exits 1 after its report still has one.
	read := func(name, schema string, run func(io.Writer) error) change.DossierInput {
		var report bytes.Buffer
		err := run(&report)
		incomplete = incomplete || err != nil
		for _, b := range treeBounds {
			// The verb's own error already names the limit that stopped it.
			if err != nil && strings.Contains(err.Error(), b.reason+" at -"+b.flag) {
				stopped = append(stopped, linkSkip{Reason: b.reason})
			}
		}
		in := change.DossierInput{Name: name, Schema: schema, Report: report.Bytes(),
			Skipped: map[string]string{}, NotApplicable: map[string]bool{}}
		switch {
		case !json.Valid(report.Bytes()):
			in.Unknown = "reader-failed"
		// An operating system error names the file by its place on this machine.
		case namesMachinePath(report.Bytes(), rootAbs):
			in.Unknown = "report-names-machine-path"
		}
		incomplete = incomplete || in.Unknown != ""
		return in
	}
	dir := []string{"-root", rootAbs}
	facts := read("facts", "facts", func(w io.Writer) error { return cmdFacts(ctx, dir, nil, w) })
	admitted, factsErr := dossierFacts(&facts, regular)
	sbom := read("sbom", "cyclonedx-1.6", func(w io.Writer) error { return cmdSBOM(ctx, dir, w) })
	inventory := read("inventory", "inventory", func(w io.Writer) error { return cmdInventory(ctx, dir, w) })
	check := read("check", "check", func(w io.Writer) error {
		if len(regular) == 0 {
			return nil
		}
		return cmdCheck(ctx, slices.Concat(dir, []string{"--"}, regular), nil, w)
	})
	cycles := read("cycles", "cycles", func(w io.Writer) error { return cmdCycles(ctx, dir, w) })
	components, partial, err := dossierComponents(ctx, repo, files)
	if err != nil {
		return err
	}
	incomplete = incomplete || partial
	for _, reason := range components.Skipped {
		stopped = append(stopped, linkSkip{Reason: reason})
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if factsErr != nil {
		return factsErr
	}
	if err := dossierInventory(&inventory, regular); err != nil {
		return err
	}
	if err := dossierSBOM(&sbom, regular, admitted); err != nil {
		return err
	}
	if err := dossierCheck(&check, regular); err != nil {
		return err
	}
	if err := dossierCycles(&cycles, regular, admitted); err != nil {
		return err
	}
	header, err := reading.finish(ctx, flags)
	if err != nil {
		return err
	}
	head, err := json.Marshal(header)
	if err != nil {
		return err
	}
	doc, err := change.ComposeDossier(head, files, []change.DossierInput{facts, sbom, inventory, check, cycles, components})
	if err != nil {
		return err
	}
	if err := writeIdentified(out, "dossier", doc); err != nil {
		return err
	}
	if incomplete {
		return errors.New("dossier read incomplete; see each section" + stoppedBy(ctx, stopped))
	}
	return nil
}

// namesMachinePath reports whether a string of the report holds root as a path:
// not inside a longer path, and followed by a separator or the end of the name.
func namesMachinePath(report []byte, root string) bool {
	// A root that is only a separator is the start of every absolute path.
	if len(root) <= 1 {
		return false
	}
	inName := func(r rune) bool {
		return r == '_' || r == '-' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r)
	}
	tokens := json.NewDecoder(bytes.NewReader(report))
	for {
		token, err := tokens.Token()
		if err != nil {
			return false
		}
		text, _ := token.(string)
		for at := 0; ; at++ {
			i := strings.Index(text[at:], root)
			if i < 0 {
				break
			}
			at += i
			before, _ := utf8.DecodeLastRuneInString(text[:at])
			after, _ := utf8.DecodeRuneInString(text[at+len(root):])
			starts := at == 0 || !inName(before) && before != '/' && before != filepath.Separator
			ends := at+len(root) == len(text) || after == '/' || after == filepath.Separator || !inName(after)
			if starts && ends {
				return true
			}
		}
	}
}

// dossierFiles lists what a tree holds that a commit can track. A submodule is
// an empty directory in an archive and a nested repository in a checkout.
func dossierFiles(ctx context.Context, repo fs.FS) ([]change.DossierFile, error) {
	var files []change.DossierFile
	visited := 0
	err := fs.WalkDir(repo, ".", func(name string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if visited++; visited > dossierEntries {
			return errors.New("dossier tree has too many entries")
		}
		switch {
		case err != nil:
			if name == "." {
				return errors.New("dossier root could not be listed")
			}
			files = append(files, change.DossierFile{Path: name, Skip: "unreadable"})
			return fs.SkipDir
		case name == ".":
		case slices.Contains([]string{".git", ".hg", ".svn", ".bzr"}, entry.Name()):
			if entry.IsDir() {
				return fs.SkipDir
			}
		case entry.IsDir():
			if _, err := fs.Lstat(repo, path.Join(name, ".git")); err == nil {
				files = append(files, change.DossierFile{Path: name, Skip: "submodule"})
				return fs.SkipDir
			}
			if children, err := fs.ReadDir(repo, name); err == nil && len(children) == 0 {
				files = append(files, change.DossierFile{Path: name, Skip: "empty-directory"})
			}
		case entry.Type()&fs.ModeSymlink != 0:
			files = append(files, change.DossierFile{Path: name, Skip: "symlink"})
		case !entry.Type().IsRegular():
			files = append(files, change.DossierFile{Path: name, Skip: "not-regular"})
		default:
			files = append(files, change.DossierFile{Path: name})
		}
		return nil
	})
	return files, err
}

// dossierReport decodes a section's report, and does nothing when it has none.
func dossierReport(in *change.DossierInput, into any) error {
	if in.Unknown != "" {
		return nil
	}
	return json.Unmarshal(in.Report, into)
}

// treeSkips marks each file a skip names, by itself or by its folder.
// Version control metadata is not tracked.
func treeSkips(in *change.DossierInput, files []string, skips []linkSkip) {
	exact, subtree := map[string]string{}, map[string]string{}
	for _, s := range skips {
		if s.Reason == "vcs-metadata" {
			continue
		}
		into := exact
		if s.Subtree {
			into = subtree
		}
		if _, ok := into[s.Path]; !ok {
			into[s.Path] = s.Reason
		}
	}
	for _, name := range files {
		reason := exact[name]
		for dir := name; reason == ""; dir = path.Dir(dir) {
			reason = subtree[dir]
			if dir == "." {
				break
			}
		}
		switch reason {
		case "":
		case lang.SkipUnclassified:
			in.NotApplicable[name] = true
		default:
			in.Skipped[name] = reason
		}
	}
}

func ground(in *change.DossierInput, codes ...coverage.Code) {
	in.Coverage = append(in.Coverage, coverage.Record{Scope: coverage.ScopeTree, State: coverage.Vouched, Grounds: codes})
}

// dossierFacts accounts for the facts section and returns the files the
// dependency reader admitted, nil when the report does not say.
func dossierFacts(in *change.DossierInput, files []string) (map[string]bool, error) {
	var report struct {
		Files []struct {
			Path       string `json:"path"`
			Incomplete bool   `json:"incomplete"`
		} `json:"files"`
		Dependencies []deps.FileDeps `json:"dependencies"`
		Skipped      []linkSkip      `json:"skipped"`
	}
	if err := dossierReport(in, &report); err != nil || in.Unknown != "" {
		return nil, err
	}
	treeSkips(in, files, report.Skipped)
	listed := map[string]bool{}
	for _, f := range report.Files {
		listed[f.Path] = true
		if f.Incomplete && in.Skipped[f.Path] == "" && !in.NotApplicable[f.Path] {
			ground(in, coverage.CodeIncomplete)
		}
	}
	for _, name := range files {
		if !listed[name] && in.Skipped[name] == "" {
			in.Skipped[name] = "not-listed"
		}
	}
	admitted := map[string]bool{}
	for _, f := range report.Dependencies {
		admitted[f.Path] = true
		for _, unknown := range f.Unknowns {
			ground(in, coverage.Code(unknown.Code))
		}
		if !f.Complete && len(f.Unknowns) == 0 {
			ground(in, coverage.CodeIncomplete)
		}
	}
	return admitted, nil
}

func dossierInventory(in *change.DossierInput, files []string) error {
	var report inventoryReport
	if err := dossierReport(in, &report); err != nil || in.Unknown != "" {
		return err
	}
	treeSkips(in, files, report.Skipped)
	return nil
}

// dossierSBOM reads the coverage stops of the bill. A stop with a dependency
// code is a file that was read in part.
func dossierSBOM(in *change.DossierInput, files []string, admitted map[string]bool) error {
	var bill struct {
		Metadata struct {
			Properties []sbomProperty `json:"properties"`
		} `json:"metadata"`
	}
	if err := dossierReport(in, &bill); err != nil || in.Unknown != "" {
		return err
	}
	var skips []linkSkip
	outside := map[string]bool{}
	for _, p := range bill.Metadata.Properties {
		if p.Name != "fathom:coverage-stop" {
			continue
		}
		var stop linkSkip
		if err := json.Unmarshal([]byte(p.Value), &stop); err != nil {
			return err
		}
		switch {
		case stop.Reason == "outside-inventory-dialects":
			outside[stop.Path] = true
		case dossierTreeReason(stop.Reason):
			skips = append(skips, stop)
		case strings.HasPrefix(stop.Reason, "input-capability"):
			ground(in, coverage.CodeUnmeasuredReader)
		default:
			ground(in, coverage.Code(stop.Reason))
		}
	}
	treeSkips(in, files, skips)
	for _, name := range files {
		if !outside[name] || admitted[name] || in.Skipped[name] != "" {
			continue
		}
		// Without the facts report, which source files were read is not known.
		if admitted == nil {
			in.Skipped[name] = "reader-scope-unknown"
		} else {
			in.NotApplicable[name] = true
		}
	}
	return nil
}

// dossierTreeReason reports whether a coverage stop says a file was not read.
func dossierTreeReason(reason string) bool {
	switch reason {
	case lang.SkipBinary, lang.SkipGenerated, lang.SkipOversize, lang.SkipNotLinked, lang.SkipBusy, lang.SkipDeadline,
		lang.SkipAmbiguous, lang.SkipUnclassified, "file-byte-limit", "byte-limit", "file-limit", "time-limit",
		"canceled", "inventory-limit", "unreadable", "not-regular", "read-incomplete", "dependency-input-refused",
		"dependency-read-incomplete":
		return true
	}
	return false
}

func dossierCheck(in *change.DossierInput, files []string) error {
	var report struct {
		Files []checkFile `json:"files"`
	}
	if len(files) == 0 {
		in.Unknown = "no-regular-file"
	}
	if err := dossierReport(in, &report); err != nil || in.Unknown != "" {
		return err
	}
	rows := map[string]checkFile{}
	for _, row := range report.Files {
		rows[row.Path] = row
	}
	for _, name := range files {
		row, ok := rows[name]
		switch {
		case !ok:
			in.Skipped[name] = "not-listed"
		case row.Error != "":
			in.Skipped[name] = "unreadable"
		case row.Dialect == "unclassified":
			in.NotApplicable[name] = true
		case row.CheckState == "unobserved":
			in.Skipped[name] = row.Reason
		case !row.Checked:
			in.Skipped[name] = "not-checked"
		case row.Incomplete:
			ground(in, coverage.CodeIncomplete)
		}
	}
	return nil
}

// dossierCycles accounts for the cycles section: the graph reads the files the
// dependency reader admits.
func dossierCycles(in *change.DossierInput, files []string, admitted map[string]bool) error {
	var report cyclesReport
	if err := dossierReport(in, &report); err != nil || in.Unknown != "" {
		return err
	}
	treeSkips(in, files, report.Skipped)
	if !report.Complete {
		ground(in, coverage.CodeIncomplete)
	}
	for _, name := range files {
		switch {
		case admitted[name] || in.Skipped[name] != "":
		case admitted == nil:
			in.Skipped[name] = "reader-scope-unknown"
		default:
			in.NotApplicable[name] = true
		}
	}
	return nil
}
