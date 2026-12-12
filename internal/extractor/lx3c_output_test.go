package extractor_test

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor"
	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// LX-3c N3c-B1, the output identity. The input is a stream of JSON lines (id,
// path, siblings, source), every read of the pools and every read case of the
// LX-3 frozen corpus, staged by the reading runner (FATHOM_LX3C_B1_INPUT). For
// each read the test writes one line to FATHOM_LX3C_B1_OUT:
//
//   - public: the Result of (*lang.Reader).Extract, as JSON;
//   - raw: for a read whose dialect is on the tags engine, what
//     (*extractor.TSExtractor).ExtractDoor returns with every part asked for
//     (the symbols, the DoorOut with its syntax report and fingerprints, and
//     the reason), as JSON.
//
// Each line holds the SHA-256 of both and the fields a difference is read by.
// The file names only symbols that exist on the base, so the same file is laid
// over a clean worktree of the base and run there with the same toolchain and
// environment; the two output files are then compared line by line.
//
// On the built tree under the engine-probe tag, lx3c_skipcount_engineprobe_test.go
// sets lx3cSkipCount, and the run also counts the skipped reads: a public read
// in which a root error flag read returned clear with no error, that is where
// (*tsErrorRun).run skipped the error query. The count goes to
// FATHOM_LX3C_B1_SKIPS by population (the id's first field), never into the
// output lines.
func TestLX3cB1Output(t *testing.T) {
	input, out := os.Getenv("FATHOM_LX3C_B1_INPUT"), os.Getenv("FATHOM_LX3C_B1_OUT")
	if input == "" || out == "" {
		t.Skip("set FATHOM_LX3C_B1_INPUT and FATHOM_LX3C_B1_OUT to run the LX-3c output identity")
	}
	in, err := os.Open(input)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	w, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	bw := bufio.NewWriter(w)
	defer bw.Flush()
	r, err := lang.New()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	tags := extractor.TagsDialects()
	doors := map[string]*extractor.TSExtractor{}
	defer func() {
		for _, e := range doors {
			e.Close()
		}
	}()
	digest := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(b)
		return hex.EncodeToString(sum[:])
	}
	var clears func() int
	skips, reads := map[string]int{}, map[string]int{}
	if lx3cSkipCount != nil {
		var restore func()
		clears, restore = lx3cSkipCount()
		defer restore()
	}
	type rawOut struct {
		Nodes any    `json:"nodes"`
		Out   any    `json:"out"`
		Why   string `json:"why"`
		Err   string `json:"err"`
	}
	type line struct {
		ID               string `json:"id"`
		Dialect          string `json:"dialect"`
		Skipped          string `json:"skipped,omitempty"`
		Incomplete       bool   `json:"incomplete,omitempty"`
		PublicErr        string `json:"public_err,omitempty"`
		PublicSHA        string `json:"public_sha256"`
		Raw              bool   `json:"raw"`
		RawWhy           string `json:"raw_why,omitempty"`
		RawSyntaxCount   int    `json:"raw_syntax_count"`
		RawSyntaxSHA     string `json:"raw_syntax_sha256,omitempty"`
		RawFingerprintSH string `json:"raw_fingerprints_sha256,omitempty"`
		RawSHA           string `json:"raw_sha256,omitempty"`
	}
	rows := bufio.NewScanner(in)
	rows.Buffer(make([]byte, 64<<10), 64<<20)
	n, raws := 0, 0
	for rows.Scan() {
		var f struct {
			ID       string   `json:"id"`
			Path     string   `json:"path"`
			Siblings []string `json:"siblings"`
			Source   []byte   `json:"source"`
		}
		if err := json.Unmarshal(rows.Bytes(), &f); err != nil {
			t.Fatal(err)
		}
		n++
		pop, _, _ := strings.Cut(f.ID, "\t")
		reads[pop]++
		if clears != nil {
			clears()
		}
		res, perr := r.Extract(context.Background(), lang.File{Path: f.Path, Src: f.Source, Siblings: f.Siblings})
		if clears != nil && clears() > 0 {
			skips[pop]++
		}
		l := line{ID: f.ID, Dialect: res.Dialect, Skipped: string(res.Skipped), Incomplete: res.Incomplete, PublicSHA: digest(res)}
		if perr != nil {
			l.PublicErr = perr.Error()
		}
		if slices.Contains(tags, res.Dialect) {
			e := doors[res.Dialect]
			if e == nil {
				if e, err = extractor.NewTSExtractor(res.Dialect); err != nil {
					t.Fatalf("%s: %v", f.ID, err)
				}
				doors[res.Dialect] = e
			}
			nodes, dout, why, derr := e.ExtractDoor("svc", f.Path, f.Source, extractor.DoorWant{CallLines: true, Fingerprints: true, DocSpans: true, Syntax: true})
			ro := rawOut{Nodes: nodes, Out: dout, Why: why}
			if derr != nil {
				ro.Err = derr.Error()
			}
			raws++
			l.Raw, l.RawWhy, l.RawSyntaxCount = true, why, dout.Syntax.Count
			l.RawSyntaxSHA, l.RawFingerprintSH, l.RawSHA = digest(dout.Syntax), digest(dout.Fingerprints), digest(ro)
		}
		b, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		bw.Write(append(b, '\n'))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d reads, %d raw door reads; %s", n, raws, runtime.Version())
	if clears != nil {
		t.Logf("skipped reads by population %v of reads %v", skips, reads)
		if path := os.Getenv("FATHOM_LX3C_B1_SKIPS"); path != "" {
			b, err := json.MarshalIndent(map[string]any{"skipped_reads": skips, "reads": reads, "go": runtime.Version()}, "", " ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// lx3cSkipCount is set only under the engine-probe tag, on the built tree. It
// installs a counter of clear root error flag reads and returns a function
// that reads and resets the count, and one that removes the counter.
var lx3cSkipCount func() (clears func() int, restore func())
