// Command lx53b-cost times the whole read of each pool through the public
// reader, by the method of LX-53b N-B8: one process, one tree, one pool order.
//
// It reads a plan (JSON) on stdin: warm-up files, then pools in the order to
// time them. Every warm-up file is read once through Reader.Extract before the
// first pool and left out of the timing, so the first load of each grammar
// stays out of every pool. The grammar pool closes a module that sits unused
// for tsengine.PoolIdleClose of wall time, so before each pool the warm-up set
// is read again, outside the span, and that CPU is recorded apart from the
// pool's. Then the pool's source bytes are read and checked by digest, a
// garbage collection runs, the pooled module count is taken, and only then the
// span opens: the process CPU time (getrusage user+sys) and the wall time of
// Reader.Extract over every file of the pool. A span that would start with
// fewer pooled modules than the run has grammars refuses the run. Results are
// digested after the span closes.
//
// The source reads only lang and tsengine.PooledModules, present on every tree
// it times, so the runner (cost.py) copies it into a gitignored directory of
// any tree and builds it with that tree's module.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

type planFile struct {
	Path    string `json:"path"`
	Dialect string `json:"dialect"`
	SHA256  string `json:"sha256"`
}

type planPool struct {
	Pool  string     `json:"pool"`
	Root  string     `json:"root"`
	Files []planFile `json:"files"`
}

type warmFile struct {
	Root    string `json:"root"`
	Path    string `json:"path"`
	Dialect string `json:"dialect"`
	SHA256  string `json:"sha256"`
}

type plan struct {
	Warmup []warmFile `json:"warmup"`
	Pools  []planPool `json:"pools"`
}

type warmOut struct {
	Path          string `json:"path"`
	Dialect       string `json:"dialect"`
	ResultDialect string `json:"result_dialect"`
	CPUNs         int64  `json:"cpu_ns"`
	WallNs        int64  `json:"wall_ns"`
}

type poolOut struct {
	Pool            string         `json:"pool"`
	Position        int            `json:"position"`
	Files           int            `json:"files"`
	Bytes           int64          `json:"bytes"`
	Rewarm          int            `json:"rewarm"`
	RewarmCPUNs     int64          `json:"rewarm_cpu_ns"`
	ModulesAtSpan   int            `json:"modules_at_span"`
	CPUNs           int64          `json:"cpu_ns"`
	UserNs          int64          `json:"user_ns"`
	SysNs           int64          `json:"sys_ns"`
	WallNs          int64          `json:"wall_ns"`
	Errors          int            `json:"errors"`
	Incomplete      int            `json:"incomplete"`
	Skipped         map[string]int `json:"skipped"`
	DialectMismatch int            `json:"dialect_mismatch"`
	Symbols         int            `json:"symbols"`
	ResultSHA256    string         `json:"result_sha256"`
}

type output struct {
	GoVersion   string    `json:"go_version"`
	GOOS        string    `json:"goos"`
	GOARCH      string    `json:"goarch"`
	GOMAXPROCS  int       `json:"gomaxprocs"`
	NumCPU      int       `json:"num_cpu"`
	VCSRevision string    `json:"vcs_revision"`
	VCSModified string    `json:"vcs_modified"`
	Grammars    int       `json:"grammars"`
	Warmup      []warmOut `json:"warmup"`
	Pools       []poolOut `json:"pools"`
}

// cpu is the process CPU time so far, every thread, user and system.
func cpu() (user, sys int64, err error) {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0, 0, fmt.Errorf("getrusage: %w", err)
	}
	return ru.Utime.Nano(), ru.Stime.Nano(), nil
}

// source reads one file and checks it against its digest, outside any span.
func source(root, path, want string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	if got := hex.EncodeToString(sum[:]); got != want {
		return nil, fmt.Errorf("%s: sha256 %s, want %s", path, got, want)
	}
	return b, nil
}

func buildSetting(key string) string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, s := range info.Settings {
		if s.Key == key {
			return s.Value
		}
	}
	return ""
}

// warm reads every warm-up file once and returns what each read cost.
func warm(ctx context.Context, r *lang.Reader, files []warmFile, srcs [][]byte) ([]warmOut, error) {
	outs := make([]warmOut, 0, len(files))
	for i, w := range files {
		u0, s0, err := cpu()
		if err != nil {
			return nil, err
		}
		t0 := time.Now()
		res, err := r.Extract(ctx, lang.File{Path: w.Path, Src: srcs[i]})
		wall := time.Since(t0)
		u1, s1, cerr := cpu()
		if err != nil {
			return nil, fmt.Errorf("warm-up %s: %w", w.Path, err)
		}
		if cerr != nil {
			return nil, cerr
		}
		if res.Dialect != w.Dialect {
			return nil, fmt.Errorf("warm-up %s: read as %q, want %q", w.Path, res.Dialect, w.Dialect)
		}
		outs = append(outs, warmOut{Path: w.Path, Dialect: w.Dialect, ResultDialect: res.Dialect,
			CPUNs: (u1 - u0) + (s1 - s0), WallNs: wall.Nanoseconds()})
	}
	return outs, nil
}

// execute runs the plan. modules is the pooled module count taken just before
// each span (tsengine.PooledModules in the command).
func execute(p plan, modules func() int) (output, error) {
	out := output{
		GoVersion:   runtime.Version(),
		GOOS:        runtime.GOOS,
		GOARCH:      runtime.GOARCH,
		GOMAXPROCS:  runtime.GOMAXPROCS(0),
		NumCPU:      runtime.NumCPU(),
		VCSRevision: buildSetting("vcs.revision"),
		VCSModified: buildSetting("vcs.modified"),
		Grammars:    len(p.Warmup),
		Warmup:      []warmOut{},
		Pools:       []poolOut{},
	}
	if len(p.Pools) == 0 {
		return out, fmt.Errorf("plan: no pools")
	}
	ctx := context.Background()
	r, err := lang.New()
	if err != nil {
		return out, err
	}
	defer r.Close()

	warmSrcs := make([][]byte, len(p.Warmup))
	for i, w := range p.Warmup {
		if warmSrcs[i], err = source(w.Root, w.Path, w.SHA256); err != nil {
			return out, err
		}
	}
	// The warm-up: one fixed file per grammar, in no pool, outside every span.
	if out.Warmup, err = warm(ctx, r, p.Warmup, warmSrcs); err != nil {
		return out, err
	}

	for i, pool := range p.Pools {
		// The warm-up again, so no grammar module has sat idle past the pool's
		// idle close when the span opens. Its CPU is the pool's rewarm, never its figure.
		rewarm, err := warm(ctx, r, p.Warmup, warmSrcs)
		if err != nil {
			return out, err
		}
		var rewarmCPU int64
		for _, w := range rewarm {
			rewarmCPU += w.CPUNs
		}
		srcs := make([][]byte, len(pool.Files))
		var size int64
		for j, f := range pool.Files {
			if srcs[j], err = source(pool.Root, f.Path, f.SHA256); err != nil {
				return out, err
			}
			size += int64(len(srcs[j]))
		}
		results := make([]lang.Result, len(pool.Files))
		errs := make([]error, len(pool.Files))

		runtime.GC()
		live := modules()
		if live < out.Grammars {
			return out, fmt.Errorf("%s: %d pooled modules at the span, fewer than the run's %d grammars",
				pool.Pool, live, out.Grammars)
		}
		u0, s0, err := cpu()
		if err != nil {
			return out, err
		}
		t0 := time.Now()
		for j, f := range pool.Files {
			results[j], errs[j] = r.Extract(ctx, lang.File{Path: f.Path, Src: srcs[j]})
		}
		wall := time.Since(t0)
		u1, s1, err := cpu()
		if err != nil {
			return out, err
		}

		po := poolOut{Pool: pool.Pool, Position: i + 1, Files: len(pool.Files), Bytes: size,
			Rewarm: len(rewarm), RewarmCPUNs: rewarmCPU, ModulesAtSpan: live,
			CPUNs: (u1 - u0) + (s1 - s0), UserNs: u1 - u0, SysNs: s1 - s0, WallNs: wall.Nanoseconds(),
			Skipped: map[string]int{}}
		h := sha256.New()
		for j, f := range pool.Files {
			if errs[j] != nil {
				po.Errors++
				fmt.Fprintf(h, "%s\terror\t%s\n", f.Path, errs[j])
				continue
			}
			res := results[j]
			if res.Incomplete {
				po.Incomplete++
			}
			if res.Skipped != "" {
				po.Skipped[res.Skipped]++
			}
			if res.Dialect != f.Dialect {
				po.DialectMismatch++
			}
			po.Symbols += len(res.Symbols)
			b, err := json.Marshal(res)
			if err != nil {
				return out, err
			}
			fmt.Fprintf(h, "%s\t", f.Path)
			h.Write(b)
			h.Write([]byte{'\n'})
		}
		po.ResultSHA256 = hex.EncodeToString(h.Sum(nil))
		out.Pools = append(out.Pools, po)
	}
	return out, nil
}

func main() {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lx53b-cost:", err)
		os.Exit(1)
	}
	var p plan
	if err := json.Unmarshal(raw, &p); err != nil {
		fmt.Fprintln(os.Stderr, "lx53b-cost: plan:", err)
		os.Exit(1)
	}
	out, err := execute(p, tsengine.PooledModules)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lx53b-cost:", err)
		os.Exit(1)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	if err := enc.Encode(out); err != nil {
		fmt.Fprintln(os.Stderr, "lx53b-cost:", err)
		os.Exit(1)
	}
}
