package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"hash"
	"io"
	"io/fs"
	"os"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/coverage"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

const libraryModule = "github.com/geoffmilleraz/fathom"

// provenance says which reader answered and which bytes it was given.
type provenance struct {
	ReaderIdentity lang.ReaderIdentity `json:"reader_identity"`
	// BinaryDigest is informational: it differs by platform, so the identity
	// digest does not cover it.
	BinaryDigest        string           `json:"binary_digest,omitempty"`
	BinaryDigestUnknown string           `json:"binary_digest_unknown,omitempty"`
	Trees               []provenanceTree `json:"trees"`
}

// provenanceTree is one tree a verb read. Inputs lists every regular file the
// tree digest covers. A tree with no digest has the reason in Unknown and no
// inputs list.
type provenanceTree struct {
	Name       string             `json:"name,omitempty"`
	TreeDigest string             `json:"tree_digest,omitempty"`
	Unknown    string             `json:"unknown,omitempty"`
	Inputs     *[]provenanceInput `json:"inputs,omitempty"`
	// InputCount stands for Inputs in a brief document.
	InputCount *int `json:"input_count,omitempty"`
}

type provenanceInput struct {
	Path string `json:"path,omitempty"`
	// PathUnknown says why Path is withheld.
	PathUnknown string `json:"path_unknown,omitempty"`
	Digest      string `json:"digest"`
}

// provenanceSource is a tree to name: its directory and the name the verb
// gives it.
// A source is a directory, or a tree held in memory. unknown says why there
// is no tree to read.
type provenanceSource struct {
	name, dir string
	fsys      fs.FS
	unknown   string
}

// pinProvenance lets a golden test fix the values that move with each commit.
var pinProvenance func(*provenance)

// provenanceRead brackets a command's input reads. Matching digests guard
// against observable drift, not a change and reversion between the checks.
type provenanceRead []struct {
	source provenanceSource
	before provenanceTree
}

func beginProvenance(ctx context.Context, sources ...provenanceSource) provenanceRead {
	reading := make(provenanceRead, len(sources))
	for i, source := range sources {
		reading[i].source = source
		reading[i].before = scanProvenanceTree(ctx, source, false)
	}
	return reading
}

// finish emits the identity under the verb's final parsed options. A tree
// must be readable at both ends before its inputs can be reported.
func (reading provenanceRead) finish(ctx context.Context, flags *flag.FlagSet) (*provenance, error) {
	return reading.finishWithOptions(ctx, flags, map[string]string{})
}

// finishWithOptions adds parsed inputs whose paths are host-specific.
func (reading provenanceRead) finishWithOptions(ctx context.Context, flags *flag.FlagSet, options map[string]string) (*provenance, error) {
	// Directories, the diff file, the rules file and the internal child flags name a host, not a reading. -sarif and
	// sbom -statement choose the output format only, as -brief does.
	options["verb"] = flags.Name()
	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })
	flags.VisitAll(func(f *flag.Flag) {
		if (!isTreeBound(f.Name) || set[f.Name]) && f.Name != "root" && f.Name != "result-cache" && f.Name != "rules" && f.Name != "sarif" && f.Name != "statement" && f.Name != "brief" && (f.Name != "crypto" || set[f.Name]) && f.Name != "supervised-child" && f.Name != "catalog" &&
			(flags.Name() != "review" && flags.Name() != "links" || f.Name != "base" && f.Name != "diff" && f.Name != "git") {
			options[f.Name] = f.Value.String()
		}
	})
	// A catalog is named by its bytes, not by where the host keeps it.
	if f := flags.Lookup("catalog"); f != nil && f.Value.String() != "" {
		data, err := os.ReadFile(f.Value.String())
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(data)
		options["catalog_sha256"] = hex.EncodeToString(sum[:])
	}
	identity, err := readerIdentity(options)
	if err != nil {
		return nil, err
	}
	out := &provenance{
		ReaderIdentity: identity,
		Trees:          []provenanceTree{},
	}
	out.BinaryDigest, out.BinaryDigestUnknown = binaryDigest()
	for _, check := range reading {
		tree := check.before
		if tree.Unknown == "" {
			tree = readProvenanceTree(ctx, check.source)
			if tree.Unknown == "" && tree.TreeDigest != check.before.TreeDigest {
				tree = provenanceTree{Name: check.source.name, Unknown: "tree-changed-during-read"}
			}
		}
		out.Trees = append(out.Trees, tree)
	}
	slices.SortFunc(out.Trees, func(a, b provenanceTree) int { return cmp.Compare(a.Name, b.Name) })
	if pinProvenance != nil {
		pinProvenance(out)
	}
	return out, nil
}

// readerIdentity names this build's reader under options.
func readerIdentity(options map[string]string) (lang.ReaderIdentity, error) {
	reader, err := lang.New()
	if err != nil {
		return lang.ReaderIdentity{}, err
	}
	matrix := reader.CapabilityMatrix()
	reader.Close()
	var catalogDigest string
	if catalog, err := coverage.LoadFactCatalog(); err == nil {
		catalogDigest = catalog.Digest
	}
	return lang.ComputeReaderIdentity(lang.ReaderIdentityInput{
		LibraryVersion: buildVersion(), Matrix: matrix, CatalogDigest: catalogDigest, Options: options,
	}), nil
}

// buildVersion is libraryVersion, a variable so a test can name a release.
var buildVersion = libraryVersion

// libraryVersion is the module version the build records, or empty when the
// build names no released code: a local or modified checkout.
func libraryVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	module := &info.Main
	if module.Path != libraryModule {
		i := slices.IndexFunc(info.Deps, func(m *debug.Module) bool { return m.Path == libraryModule })
		if i < 0 || info.Deps[i].Replace != nil {
			return ""
		}
		module = info.Deps[i]
	}
	if module.Version == "(devel)" || strings.HasSuffix(module.Version, "+dirty") {
		return ""
	}
	return module.Version
}

func binaryDigest() (digest, unknown string) {
	name, err := os.Executable()
	if err != nil {
		return "", "executable-unknown"
	}
	file, err := os.Open(name)
	if err != nil {
		return "", "executable-unreadable"
	}
	defer file.Close()
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return "", "executable-unreadable"
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), ""
}

func readProvenanceTree(ctx context.Context, source provenanceSource) provenanceTree {
	return scanProvenanceTree(ctx, source, true)
}

func scanProvenanceTree(ctx context.Context, source provenanceSource, inputs bool) provenanceTree {
	out := provenanceTree{Name: source.name}
	fsys := source.fsys
	switch {
	case source.unknown != "":
		out.Unknown = source.unknown
		return out
	case fsys == nil:
		root, reason := openDeltaRoot(source.dir)
		if reason != "" {
			out.Unknown = reason
			return out
		}
		defer root.Close()
		fsys = root.FS()
	}
	var recorder *inputRecorder
	if inputs {
		recorder = &inputRecorder{FS: fsys, inputs: []provenanceInput{}}
		fsys = recorder
	}
	got := digestSide(ctx, fsys, view.DeltaRoot{}, treeLimits(ctx).bytes)
	if got.Digest == "" {
		out.Unknown = got.Unknown
		return out
	}
	out.TreeDigest = "sha256:" + got.Digest
	if recorder != nil {
		slices.SortFunc(recorder.inputs, func(a, b provenanceInput) int { return cmp.Compare(a.Path, b.Path) })
		out.Inputs = &recorder.inputs
	}
	return out
}

// inputRecorder records the content digest of each file read to its end, so
// the per-input digests come from the same read as the tree digest.
type inputRecorder struct {
	fs.FS
	inputs []provenanceInput
}

func (r *inputRecorder) Open(name string) (fs.File, error) {
	file, err := r.FS.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return file, nil
	}
	return &recordedFile{File: file, recorder: r, name: name, sum: sha256.New()}, nil
}

func (r *inputRecorder) ReadLink(name string) (string, error) { return fs.ReadLink(r.FS, name) }

func (r *inputRecorder) Lstat(name string) (fs.FileInfo, error) { return fs.Lstat(r.FS, name) }

type recordedFile struct {
	fs.File
	recorder *inputRecorder
	name     string
	sum      hash.Hash
}

func (f *recordedFile) Read(p []byte) (int, error) {
	n, err := f.File.Read(p)
	if f.sum == nil {
		return n, err
	}
	f.sum.Write(p[:n])
	if err == io.EOF {
		f.recorder.inputs = append(f.recorder.inputs,
			provenanceInput{Path: f.name, Digest: "sha256:" + hex.EncodeToString(f.sum.Sum(nil))})
		// A reader may ask again after the end.
		f.sum = nil
	}
	return n, err
}
