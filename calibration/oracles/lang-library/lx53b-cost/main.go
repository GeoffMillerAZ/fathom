// Command lx53b-cost times the whole read of each pool through the public
// reader, by the method of LX-53b N-B8: one process, one tree, one pool order.
//
// It reads a plan (JSON) on stdin: warm-up files, then pools in the order to
// time them. Every warm-up file is read once through Reader.Extract before the
// first pool and left out of the timing, so the first load of each grammar
// stays out of every pool. For each pool it reads the source bytes and checks
// their digests, runs a garbage collection, and only then opens the span: the
// process CPU time (getrusage user+sys) and the wall time of Reader.Extract
// over every file of the pool. Results are digested after the span closes.
//
// The source is self-contained against the public pkg/lang surface, so the
// runner (cost.py) copies it into a gitignored directory of any tree and
// builds it with that tree's module.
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
	Warmup      []warmOut `json:"warmup"`
	Pools       []poolOut `json:"pools"`
}

// cpu is the process CPU time so far, every thread, user and system.
func cpu() (user, sys int64) {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		fail(fmt.Errorf("getrusage: %w", err))
	}
	return ru.Utime.Nano(), ru.Stime.Nano()
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "lx53b-cost:", err)
	os.Exit(1)
}

// source reads one file and checks it against its digest, outside any span.
func source(root, path, want string) []byte {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		fail(err)
	}
	sum := sha256.Sum256(b)
	if got := hex.EncodeToString(sum[:]); got != want {
		fail(fmt.Errorf("%s: sha256 %s, want %s", path, got, want))
	}
	return b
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

func main() {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		fail(err)
	}
	var p plan
	if err := json.Unmarshal(raw, &p); err != nil {
		fail(fmt.Errorf("plan: %w", err))
	}
	if len(p.Pools) == 0 {
		fail(fmt.Errorf("plan: no pools"))
	}
	ctx := context.Background()
	r, err := lang.New()
	if err != nil {
		fail(err)
	}
	defer r.Close()
	out := output{
		GoVersion:   runtime.Version(),
		GOOS:        runtime.GOOS,
		GOARCH:      runtime.GOARCH,
		GOMAXPROCS:  runtime.GOMAXPROCS(0),
		NumCPU:      runtime.NumCPU(),
		VCSRevision: buildSetting("vcs.revision"),
		VCSModified: buildSetting("vcs.modified"),
		Warmup:      []warmOut{},
		Pools:       []poolOut{},
	}

	// The warm-up: one fixed file per grammar, in no pool, outside every span.
	for _, w := range p.Warmup {
		src := source(w.Root, w.Path, w.SHA256)
		u0, s0 := cpu()
		t0 := time.Now()
		res, err := r.Extract(ctx, lang.File{Path: w.Path, Src: src})
		wall := time.Since(t0)
		u1, s1 := cpu()
		if err != nil {
			fail(fmt.Errorf("warm-up %s: %w", w.Path, err))
		}
		if res.Dialect != w.Dialect {
			fail(fmt.Errorf("warm-up %s: read as %q, want %q", w.Path, res.Dialect, w.Dialect))
		}
		out.Warmup = append(out.Warmup, warmOut{Path: w.Path, Dialect: w.Dialect, ResultDialect: res.Dialect,
			CPUNs: (u1 - u0) + (s1 - s0), WallNs: wall.Nanoseconds()})
	}

	for i, pool := range p.Pools {
		srcs := make([][]byte, len(pool.Files))
		var size int64
		for j, f := range pool.Files {
			srcs[j] = source(pool.Root, f.Path, f.SHA256)
			size += int64(len(srcs[j]))
		}
		results := make([]lang.Result, len(pool.Files))
		errs := make([]error, len(pool.Files))

		runtime.GC()
		u0, s0 := cpu()
		t0 := time.Now()
		for j, f := range pool.Files {
			results[j], errs[j] = r.Extract(ctx, lang.File{Path: f.Path, Src: srcs[j]})
		}
		wall := time.Since(t0)
		u1, s1 := cpu()

		po := poolOut{Pool: pool.Pool, Position: i + 1, Files: len(pool.Files), Bytes: size,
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
				fail(err)
			}
			fmt.Fprintf(h, "%s\t", f.Path)
			h.Write(b)
			h.Write([]byte{'\n'})
		}
		po.ResultSHA256 = hex.EncodeToString(h.Sum(nil))
		out.Pools = append(out.Pools, po)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	if err := enc.Encode(out); err != nil {
		fail(err)
	}
}
