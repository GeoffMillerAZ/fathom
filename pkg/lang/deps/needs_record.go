package deps

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/needrecord"
	"golang.org/x/mod/modfile"
)

// NeedsPackageRecordInput carries bytes read by the caller, or its typed
// acquisition failure. A nil input leaves the record option absent.
type NeedsPackageRecordInput struct {
	Bytes   []byte
	Stopper string
}

// NeedsPackageRecordProof identifies the exact evidence bytes used.
type NeedsPackageRecordProof struct {
	SHA256        string `json:"sha256"`
	SchemaVersion int    `json:"schema_version"`
}

const NeedsRecordSeed = "package record"

func (n *needsRun) providerModule() string {
	for _, r := range n.replacements {
		if r.target == n.opt.Provider {
			return r.module
		}
	}
	return ""
}

// NeedsModuleProvider identifies the preparer's local replacement and checks
// that local replacement paths remain inside the copy. The pinned Go binary
// decides whether the manifest is supported. The offline reader still applies
// its own toolchain and replacement stoppers.
func NeedsModuleProvider(fsys fs.FS, provider string) (string, error) {
	clean, ok := needsCleanPath(provider)
	if !ok || provider == "" {
		return "", fmt.Errorf("%w: the provider must be a relative slash path", ErrNeedsInput)
	}
	r := newGoUnion(context.Background(), fsys)
	src, code := readSource(r.repo, "go.mod")
	if code != "" {
		return "", fmt.Errorf("%w: cannot read consumer go.mod: %s", ErrNeedsInput, code)
	}
	manifest, err := modfile.Parse("go.mod", src, goModWrittenVersion)
	if err != nil || manifest.Module == nil {
		return "", fmt.Errorf("%w: cannot parse consumer go.mod", ErrNeedsInput)
	}
	module := ""
	for _, replacement := range manifest.Replace {
		if replacement.New.Version != "" {
			continue
		}
		target := replacement.New.Path
		dir := "."
		if path.IsAbs(target) || strings.Contains(target, "\\") ||
			(len(target) > 1 && target[1] == ':') {
			return "", fmt.Errorf("%w: local replacement is not confined in the copy", ErrNeedsInput)
		}
		for step := range strings.SplitSeq(target, "/") {
			switch step {
			case "", ".":
				continue
			case "..":
				if dir == "." {
					return "", fmt.Errorf("%w: local replacement leaves the copy", ErrNeedsInput)
				}
				dir = path.Dir(dir)
			default:
				dir = path.Join(dir, step)
				info, err := r.Stat(dir)
				if err != nil || !info.IsDir() {
					return "", fmt.Errorf("%w: local replacement is unreadable in the copy", ErrNeedsInput)
				}
			}
		}
		if dir != clean || dir == "." || replacement.Old.Path == manifest.Module.Mod.Path {
			continue
		}
		if module != "" && module != replacement.Old.Path {
			return "", fmt.Errorf("%w: multiple replaced modules name the same provider", ErrNeedsInput)
		}
		module = replacement.Old.Path
	}
	if module == "" {
		return "", fmt.Errorf("%w: package record needs a local replacement module provider", ErrNeedsInput)
	}
	return module, nil
}

func (n *needsRun) recordFailure(err error) {
	n.stop(needrecord.Code(err), "", 0, "", err.Error())
}

func (n *needsRun) requirePackageRecord() {
	keys := slices.SortedFunc(maps.Keys(n.outside), func(a, b string) int {
		x, y := n.outside[a], n.outside[b]
		if x.File != y.File {
			return strings.Compare(x.File, y.File)
		}
		if x.Line != y.Line {
			return cmp.Compare(x.Line, y.Line)
		}
		return strings.Compare(a, b)
	})
	if len(keys) > 0 {
		first := n.outside[keys[0]]
		n.stop(needrecord.Required, first.File, first.Line, first.Module, "an outside package requires -package-record")
	}
}

func (n *needsRun) applyPackageRecord() *NeedsPackageRecordProof {
	module := n.providerModule()
	opt := n.opt.PackageRecord
	if module == "" {
		if opt != nil {
			n.stop(needrecord.Inapplicable, "", 0, "", "a same-module directory does not use a package record")
		}
		return nil
	}
	if opt == nil {
		n.requirePackageRecord()
		return nil
	}
	if opt.Stopper != "" {
		code := opt.Stopper
		switch code {
		case needrecord.Unreadable, needrecord.Symlink, needrecord.NotRegular, needrecord.OpenUnsupported, needrecord.TooBig:
		default:
			code = needrecord.Unreadable
		}
		n.stop(code, "", 0, "", "cannot acquire -package-record")
		return nil
	}
	record, err := needrecord.Decode(opt.Bytes)
	if err != nil {
		n.recordFailure(err)
		return nil
	}
	if record.ProviderModule != module {
		n.stop(needrecord.Provider, "", 0, record.ProviderModule, "record names a different provider")
		return nil
	}
	root, err := needrecord.Digest(n.ctx, n.fsys, nil)
	if err != nil {
		n.recordFailure(err)
		return nil
	}
	if root != record.RootDigests["consumer"] {
		n.stop(needrecord.Stale, "", 0, "", "consumer digest differs")
		return nil
	}
	rows, err := needrecord.Rows(record.Modules, module)
	if err != nil {
		n.recordFailure(err)
		return nil
	}
	encoded := make(map[string]int, len(rows))
	for _, row := range rows {
		dir := path.Join(n.opt.Provider, row.Dir)
		if !n.provider(dir) || n.nestedModule(dir) != "" {
			n.stop(needrecord.Outside, "modules.txt", row.Line, row.Dir, "record row is outside the provider module")
			return nil
		}
		info, err := n.r.Stat(dir)
		if err != nil || !info.IsDir() {
			code := needrecord.Outside
			if errors.Is(err, fs.ErrNotExist) {
				code = needrecord.MissingDir
			}
			n.stop(code, "modules.txt", row.Line, row.Dir, "record row does not name a confined package directory")
			return nil
		}
		encoded[dir] = row.Line
	}
	for _, dir := range slices.Sorted(maps.Keys(encoded)) {
		if !n.needed[dir] {
			n.reach(NeedsStep{File: "modules.txt", Line: encoded[dir], Kind: NeedsRecordSeed}, dir, nil)
		}
	}
	for len(n.queue) > 0 {
		if err := n.ctx.Err(); err != nil {
			n.limitReached("deadline")
			n.stop(NeedsU7Limit, "", 0, "", "deadline")
			return nil
		}
		it := n.queue[0]
		n.queue = n.queue[1:]
		n.expand(it.dir, it.chain, it.pass)
	}
	n.checkRecordReaches(encoded)
	next, err := needrecord.Digest(n.ctx, n.fsys, nil)
	if err != nil {
		n.recordFailure(err)
		return nil
	}
	if next != root {
		n.stop(needrecord.Stale, "", 0, "", "consumer inputs changed during reading")
		return nil
	}
	return &NeedsPackageRecordProof{SHA256: needrecord.Hash(opt.Bytes), SchemaVersion: record.SchemaVersion}
}

func (n *needsRun) checkRecordReaches(encoded map[string]int) {
	kinds := map[string]bool{}
	for _, e := range n.rep.Reaches {
		if e.Kind == NeedsImport || e.Kind == NeedsTool {
			kinds[e.To] = true
		}
	}
	for _, e := range n.rep.Reaches {
		if _, ok := encoded[e.To]; ok {
			continue
		}
		var code string
		switch e.Kind {
		case NeedsImport, NeedsTool:
			code = needrecord.Disagreement
		case NeedsEntry:
			code = needrecord.Entry
		case NeedsLinkname:
			code = needrecord.Linkname
		default:
			// Embeds and other file reaches are carried by directory
			// expansion. They do not represent package rows.
			continue
		}
		if kinds[e.To] && code != needrecord.Disagreement {
			continue
		}
		n.stop(code, e.From, e.Line, e.To, "provider directory absent from the package record")
	}
}
