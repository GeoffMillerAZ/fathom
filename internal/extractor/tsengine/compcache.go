package tsengine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// CompilationCacheMaxAge is how long a cached compiled module may go
// unwritten before `fathom gc` ages it out (ADR-047 decision 13). A grammar
// still in use is recompiled once and cached again.
const CompilationCacheMaxAge = 30 * 24 * time.Hour

var (
	cacheMu            sync.Mutex
	cacheDir           string // "" = no compilation cache (the default)
	runtimeMade        bool
	memoryLimitRaised  bool
	memoryLimitLowered bool
)

// memoryLimitPages is the limit MemoryLimit reports (T175-R4 a).
var memoryLimitPages = func() *atomic.Uint32 { v := new(atomic.Uint32); v.Store(MemoryLimitPages); return v }()

// wazeroVersion is the go.mod version of github.com/tetratelabs/wazero.
// A constant, not debug.ReadBuildInfo: test binaries carry no dependency
// list. TestWazeroVersionMatchesGoMod keeps it in step with go.mod.
const wazeroVersion = "v1.12.0"

// WazeroVersion is the linked wazero version: the cache directory's last
// element, so a wazero upgrade never reads another version's machine code
// and gc ages the old directory out whole.
func WazeroVersion() string { return wazeroVersion }

// CompilationCacheVersionDir is the one place wazero's compilation cache may
// live under root (LB-F26, design §8.3): <root>/<wazero version>/. root must be
// an absolute path the product chose at user scope (the daemon passes
// <home>/.fathom/cache/wazero); there is no way to name any other directory,
// so a repository's configuration cannot point the daemon at machine code it
// supplied.
func CompilationCacheVersionDir(root string) (string, error) {
	if root == "" || !filepath.IsAbs(root) {
		return "", fmt.Errorf("tsengine: compilation cache needs an absolute root, got %q", root)
	}
	v := WazeroVersion()
	if v == "" || strings.ContainsAny(v, `/\`) || v == "." || v == ".." {
		return "", fmt.Errorf("tsengine: wazero version %q unusable as a cache directory", v)
	}
	return filepath.Join(filepath.Clean(root), v), nil
}

// EnableCompilationCacheDir turns wazero's on-disk compilation cache on for
// this process, in dir. dir must be an absolute path whose last element is the
// linked wazero version (CompilationCacheVersionDir builds it), so a wazero
// upgrade never reads another version's machine code. Only the managed daemon
// calls it; every other process (the CLI, tests, an unmanaged serve-http)
// compiles in memory and writes nothing. It must run before the first parser
// is made: the process runtime is built once.
func EnableCompilationCacheDir(dir string) error {
	if dir == "" || !filepath.IsAbs(dir) {
		return fmt.Errorf("tsengine: compilation cache needs an absolute directory, got %q", dir)
	}
	dir = filepath.Clean(dir)
	if filepath.Base(dir) != WazeroVersion() {
		return fmt.Errorf("tsengine: compilation cache directory %q does not end in the wazero version %q", dir, WazeroVersion())
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if runtimeMade {
		return fmt.Errorf("tsengine: compilation cache enabled after the runtime was built; call it before the first parse (a daemon at start, a library consumer before its first Reader)")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("tsengine: compilation cache: %w", err)
	}
	cacheDir = dir
	return nil
}

// LowerMemoryLimitPages lowers the grammar module memory limit for this
// process to pages (64 KiB each). The limit is one value: the runtime
// config, budgeted and BudgetError.Reason all read it through
// MemoryLimit. It only lowers: a value of zero or above the limit in force
// is refused. Like EnableCompilationCacheDir it must run before the first
// parser is made, because the process runtime is built once; a later call is
// refused. No exported function or option of pkg/lang calls it, so no
// library caller can raise or move the limit (T175-R4).
func LowerMemoryLimitPages(pages uint32) error {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if runtimeMade {
		return fmt.Errorf("tsengine: memory limit lowered after the runtime was built; call it before the first parse")
	}
	if cur := memoryLimitPages.Load(); pages == 0 || pages > cur {
		return fmt.Errorf("tsengine: memory limit of %d pages refused: it may only be lowered, from %d pages", pages, cur)
	}
	if pages < memoryLimitPages.Load() {
		memoryLimitLowered = true
	}
	memoryLimitPages.Store(pages)
	return nil
}

// RaiseMemoryLimitPages opts this process into a larger per-module limit.
// It is available once, before the first runtime and before any lowering.
func RaiseMemoryLimitPages(pages uint32) error {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if pages <= MemoryLimitPages || pages > 4096 || runtimeMade || memoryLimitRaised || memoryLimitLowered || memoryLimitPages.Load() != MemoryLimitPages {
		return fmt.Errorf("tsengine: memory limit raise to %d pages refused", pages)
	}
	memoryLimitRaised = true
	memoryLimitPages.Store(pages)
	return nil
}

// MemoryLimit is the grammar module memory limit in force, in 64 KiB pages:
// MemoryLimitPages unless changed before runtime creation.
func MemoryLimit() uint32 { return memoryLimitPages.Load() }

// CompilationCacheDir is the cache directory in force, or "" when off.
func CompilationCacheDir() string {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	return cacheDir
}

// newRuntime builds a wazero runtime with the engine's configuration and
// the WASI shim, caching compiled code under dir when dir is not empty.
func newRuntime(ctx context.Context, dir string) (wazero.Runtime, wazero.CompilationCache, error) {
	cfg := wazero.NewRuntimeConfig()
	if compilerSupported() {
		cfg = wazero.NewRuntimeConfigCompiler()
	} else {
		cfg = wazero.NewRuntimeConfigInterpreter()
	}
	// Deliberately NO WithCloseOnContextDone: parse cancellation is
	// enforced inside the guest (fathom_parse_bounded, grammars/budget.c)
	// via tree-sitter's own progress callback, so wazero's loop-back-edge
	// termination checks — measured ~3x slower corpus-wide when tried —
	// are not needed. See DefaultParseTimeout's doc.
	cfg = cfg.WithMemoryLimitPages(wasm32Pages) // the limit is held per module by its allocator (memlimit.go)
	var cache wazero.CompilationCache
	if dir != "" {
		c, err := wazero.NewCompilationCacheWithDir(dir)
		if err != nil {
			return nil, nil, fmt.Errorf("tsengine: compilation cache %s: %w", dir, err)
		}
		cache = c
		cfg = cfg.WithCompilationCache(cache)
	}
	r := wazero.NewRuntimeWithConfig(ctx, cfg)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, r); err != nil {
		_ = r.Close(ctx)
		return nil, nil, fmt.Errorf("tsengine: instantiate WASI shim: %w", err)
	}
	return r, cache, nil
}

// PrunableCompilationCache lists what `fathom gc` ages out of the compilation
// cache under root (the directory holding one subdirectory per wazero version)
// at now (ADR-047 decision 13): every directory of
// another wazero version, and every entry of this version's directory not
// written for CompilationCacheMaxAge. Sorted.
func PrunableCompilationCache(root string, now time.Time) []string {
	vers, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	cur := WazeroVersion()
	var out []string
	for _, v := range vers {
		p := filepath.Join(root, v.Name())
		if v.Name() != cur {
			out = append(out, p)
			continue
		}
		if !v.IsDir() {
			continue
		}
		_ = filepath.WalkDir(p, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if info, ierr := d.Info(); ierr == nil && now.Sub(info.ModTime()) > CompilationCacheMaxAge {
				out = append(out, path)
			}
			return nil
		})
	}
	sort.Strings(out)
	return out
}
