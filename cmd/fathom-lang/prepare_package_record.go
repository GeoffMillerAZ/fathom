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
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/internal/needrecord"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

func cmdPreparePackageRecord(ctx context.Context, args []string) error {
	flags := flag.NewFlagSet("prepare-package-record", flag.ContinueOnError)
	root := flags.String("root", ".", "consumer module root")
	provider := flags.String("provider", "", "exact in-tree local replacement target")
	goTool := flags.String("go", "", "absolute path of the Go binary")
	output := flags.String("out", "", "package record file outside the consumer root")
	deadline := flags.Duration("deadline", defaultNeedsDeadline, "preparation deadline")
	if err := flags.Parse(args); err != nil {
		return parseError(err)
	}
	if flags.NArg() != 0 || *provider == "" || *output == "" || !filepath.IsAbs(*goTool) || *deadline <= 0 {
		return usageError{errors.New("prepare-package-record requires -provider, an absolute -go path, -out, and a positive -deadline")}
	}
	ctx, stop := supervisedInterrupt(ctx)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *deadline)
	defer cancel()
	// A relative -root or -out reads under the working directory, so an error names its path from there.
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	return lang.PublicReadError(cwd, preparePackageRecord(ctx, *root, filepath.ToSlash(*provider), *goTool, *output))
}

func canonicalDir(name string) (string, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func insideDirectory(name, root string) bool {
	rel, err := filepath.Rel(root, name)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func writableEntry(root *os.Root, file string) error {
	s, err := root.Lstat(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !s.Mode().IsRegular() {
		return errors.New("output is a symlink or another non-regular file")
	}
	return nil
}

func validateOutput(name, consumer string) (*os.Root, string, error) {
	// Split the written spelling before resolving the parent.
	abs := name
	if !filepath.IsAbs(abs) {
		cwd, err := os.Getwd()
		if err != nil {
			return nil, "", err
		}
		abs = cwd + string(os.PathSeparator) + name
	}
	dir, base := filepath.Split(abs)
	if base == "" || base == "." || base == ".." {
		return nil, "", errors.New("invalid output file name")
	}
	parent, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, "", err
	}
	if insideDirectory(filepath.Join(parent, base), consumer) {
		return nil, "", errors.New("package record output resolves inside the consumer root")
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		return nil, "", err
	}
	if err = writableEntry(root, base); err != nil {
		_ = root.Close()
		return nil, "", err
	}
	return root, base, nil
}

func preparePackageRecord(ctx context.Context, root, provider, tool, output string) error {
	consumer, err := canonicalDir(root)
	if err != nil {
		return err
	}
	destination, file, err := validateOutput(output, consumer)
	if err != nil {
		return err
	}
	defer destination.Close()
	source, err := os.OpenRoot(consumer)
	if err != nil {
		return err
	}
	defer source.Close()
	module, err := deps.NeedsModuleProvider(source.FS(), provider)
	if err != nil {
		return usageError{err}
	}
	parent, err := canonicalDir(os.TempDir())
	if err != nil {
		return err
	}
	if insideDirectory(parent, consumer) {
		return errors.New("temporary parent resolves inside consumer root")
	}
	arena, err := os.MkdirTemp(parent, "fathom-package-record-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(arena)
	copyPath := filepath.Join(arena, "consumer")
	if err := os.Mkdir(copyPath, 0700); err != nil {
		return err
	}
	if err := os.Mkdir(filepath.Join(arena, "go-tmp"), 0700); err != nil {
		return err
	}
	digest, err := copyPackageTree(ctx, source.FS(), copyPath)
	if err != nil {
		return err
	}
	before, err := readPreparationInputs(copyPath)
	if err != nil {
		return err
	}
	envBefore, err := packageGoEnv(ctx, copyPath, tool)
	if err != nil {
		return err
	}
	projection, err := needrecord.Project(envBefore, arena)
	if err != nil {
		return err
	}
	if err := checkPreparationEnv(envBefore, copyPath, consumer); err != nil {
		return err
	}
	vendorPath := filepath.Join(arena, "vendor")
	if _, err = runPackageGo(ctx, copyPath, tool, "mod", "vendor", "-o", vendorPath); err != nil {
		return err
	}
	after, err := readPreparationInputs(copyPath)
	if err != nil {
		return err
	}
	if before != after {
		return errors.New("go mod vendor changed the copied go.mod or go.sum")
	}
	envAfter, err := packageGoEnv(ctx, copyPath, tool)
	if err != nil {
		return err
	}
	if !samePreparationEnv(envBefore, envAfter, arena) {
		return errors.New("effective Go environment changed during preparation")
	}
	manifest, err := readBoundedPackageFile(filepath.Join(vendorPath, "modules.txt"))
	if err != nil {
		return err
	}
	if _, err := needrecord.Rows(manifest, module); err != nil {
		return err
	}
	afterRoot, err := needrecord.Digest(ctx, source.FS(), nil)
	if err != nil {
		return err
	}
	if afterRoot != digest {
		return errors.New("consumer inputs changed during preparation")
	}
	record := needrecord.Record{SchemaVersion: needrecord.Version, ProviderModule: module, ToolchainVersion: envBefore["GOVERSION"],
		GoEnv: projection, VendorMode: "strict", RootDigests: map[string]string{"consumer": digest}, Modules: manifest}
	encoded, err := json.Marshal(record)
	if err != nil {
		return err
	}
	encoded, err = identifyOutput("package-record", encoded)
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	if len(encoded) > needrecord.MaxBytes {
		return errors.New("package record exceeds 8 MiB")
	}
	if err = os.RemoveAll(arena); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return publishPackageRecord(destination, file, encoded)
}

func runPackageGo(ctx context.Context, dir, tool string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOTOOLCHAIN=local", "GOTMPDIR="+filepath.Join(filepath.Dir(dir), "go-tmp"))
	var diagnostic bytes.Buffer
	cmd.Stderr = &diagnostic
	b, err := cmd.Output()
	if err != nil {
		if diagnostic.Len() > 0 {
			return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(diagnostic.String()))
		}
		return nil, err
	}
	return b, nil
}

// The compiler flags reported by Go include a fresh go-build number on
// each metadata query. Normalize that generated prefix map only. Authored
// CGO flags and all other effective settings still compare exactly.
func samePreparationEnv(before, after map[string]string, arena string) bool {
	nonce := regexp.MustCompile(regexp.QuoteMeta(filepath.Join(arena, "go-tmp", "go-build")) + `[0-9]+(=[/\\]tmp[/\\]go-build)`)
	normalize := func(env map[string]string) map[string]string {
		out := maps.Clone(env)
		if value, ok := out["GOGCCFLAGS"]; ok {
			out["GOGCCFLAGS"] = nonce.ReplaceAllString(value, "@go-build${1}")
		}
		return out
	}
	return maps.Equal(normalize(before), normalize(after))
}

func packageGoEnv(ctx context.Context, dir, tool string) (map[string]string, error) {
	b, err := runPackageGo(ctx, dir, tool, "env", "-json")
	if err != nil {
		return nil, err
	}
	env := map[string]string{}
	if err = json.Unmarshal(b, &env); err != nil {
		return nil, errors.New("cannot parse the effective Go environment")
	}
	return env, nil
}

func checkPreparationEnv(env map[string]string, copyPath, caller string) error {
	expected, err := canonicalDir(filepath.Dir(env["GOMOD"]))
	if err != nil || filepath.Join(expected, filepath.Base(env["GOMOD"])) != filepath.Join(copyPath, "go.mod") {
		return errors.New("Go does not report the copied consumer go.mod")
	}
	for _, k := range []string{"GOCACHE", "GOMODCACHE", "GOPATH", "GOTMPDIR", "GOTELEMETRYDIR"} {
		for _, p := range filepath.SplitList(env[k]) {
			if !filepath.IsAbs(p) {
				continue
			}
			if resolved, err := filepath.EvalSymlinks(p); err == nil {
				p = resolved
			}
			if insideDirectory(p, caller) {
				return fmt.Errorf("Go setting %s names a writable path inside the consumer root", k)
			}
		}
	}
	return nil
}

func readPreparationInputs(root string) ([2]string, error) {
	var got [2]string
	for i, name := range []string{"go.mod", "go.sum"} {
		b, err := readBoundedPackageFile(filepath.Join(root, name))
		if i == 1 && errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return got, err
		}
		got[i] = needrecord.Hash(b)
	}
	return got, nil
}

func readBoundedPackageFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, needrecord.MaxBytes+1))
	if err == nil && len(b) > needrecord.MaxBytes {
		err = errors.New("package record input exceeds 8 MiB")
	}
	return b, err
}

func copyPackageTree(ctx context.Context, from fs.FS, to string) (string, error) {
	items := map[string]needrecord.EntryInfo{}
	var directories []needrecord.EntryInfo
	digest, err := needrecord.Digest(ctx, from, func(entry needrecord.EntryInfo, source io.Reader) error {
		if !filepath.IsLocal(filepath.FromSlash(entry.Path)) {
			return errors.New("unconfined copied entry")
		}
		items[entry.Path] = entry
		target := filepath.Join(to, filepath.FromSlash(entry.Path))
		switch entry.Kind {
		case 'd':
			directories = append(directories, entry)
			return os.Mkdir(target, 0700)
		case 'l':
			return nil
		}
		dst, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(dst, source)
		return errors.Join(copyErr, dst.Chmod(entry.Mode), dst.Close())
	})
	if err != nil {
		return "", err
	}
	for _, name := range slices.Sorted(maps.Keys(items)) {
		entry := items[name]
		if entry.Kind != 'l' {
			continue
		}
		if !confinedPackageLink(items, entry) {
			return "", fmt.Errorf("unconfined copied symlink: %s", entry.Path)
		}
		if err := os.Symlink(entry.Link, filepath.Join(to, filepath.FromSlash(entry.Path))); err != nil {
			return "", err
		}
	}
	for i := len(directories) - 1; i >= 0; i-- {
		d := directories[i]
		if err := os.Chmod(filepath.Join(to, filepath.FromSlash(d.Path)), d.Mode); err != nil {
			return "", err
		}
	}
	return digest, nil
}

func confinedPackageLink(items map[string]needrecord.EntryInfo, entry needrecord.EntryInfo) bool {
	var stack []string
	if parent := path.Dir(entry.Path); parent != "." {
		stack = strings.Split(parent, "/")
	}
	pending := strings.Split(entry.Link, "/")
	if strings.HasPrefix(entry.Link, "/") || strings.Contains(entry.Link, "\\") {
		return false
	}
	for steps := 0; len(pending) > 0; steps++ {
		if steps > 4096 {
			return false
		}
		step := pending[0]
		pending = pending[1:]
		switch step {
		case "", ".":
			continue
		case "..":
			if len(stack) == 0 {
				return false
			}
			stack = stack[:len(stack)-1]
		case ".git", ".hg", ".svn", ".bzr":
			return false
		default:
			stack = append(stack, step)
			if next := items[strings.Join(stack, "/")]; next.Kind == 'l' {
				if strings.HasPrefix(next.Link, "/") || strings.Contains(next.Link, "\\") {
					return false
				}
				stack = stack[:len(stack)-1]
				pending = append(strings.Split(next.Link, "/"), pending...)
			}
		}
	}
	return true
}

func publishPackageRecord(parent *os.Root, file string, data []byte) error {
	name := ".package-record-" + needrecord.Hash(data)[:24]
	tmp, err := parent.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer parent.Remove(name)
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return err
	}
	if err := writableEntry(parent, file); err != nil {
		return err
	}
	return parent.Rename(name, file)
}
