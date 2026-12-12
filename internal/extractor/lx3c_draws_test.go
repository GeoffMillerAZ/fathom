package extractor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash/fnv"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// LX-3c N3c-B2a, the draws in their count-only form. For every entry point
// of every grammar lock row the source is its clean fixture
// (tsengine/testdata/rooterror/<blob>/<entry point>.clean), and the inputs
// come from the rule the note fixes:
//
//   - the generator is math/rand/v2 PCG seeded with the 64-bit FNV-1a hash
//     of the entry point name and 0x4c5833634b32;
//   - each input is the source with one mutation, drawn as: the operation,
//     then the position, then the byte when the operation inserts;
//   - the operation is uniform over delete one byte, insert one byte, swap
//     two adjacent bytes, truncate (in that order); the position is uniform
//     over the positions the operation allows; truncate keeps the first k
//     bytes, k uniform in 0..len-1; an inserted byte is uniform over the 37
//     bytes of lx3cInsertBytes;
//   - an input equal to the source or to an earlier input is a duplicate: it
//     is not read and counts as a draw;
//   - drawing stops at 200 distinct inputs with tsErrorCount > 0 or after
//     5,000 draws.
//
// The digest of the ordered inputs is the SHA-256 of the lines
// "<hex SHA-256 of the input>\n", one per input read, in draw order. The
// test counts the inputs with tsErrorCount > 0 on the tree the entry
// point's parser gives, and holds the floors: every entry point reaches
// 20, at least 50 reach 200, and the eleven named entry points reach 200.
// With FATHOM_LX3C_B2A_FLAG set it also reads the root error flag of every
// input read and holds the bar: flag clear while tsErrorCount > 0, zero times
// over every input of every entry point. Without it the pass reads no flag.
// It also holds each fixture to the note's
// shape as ruling F185 reads it: the clean fixture at least 300 bytes and
// five lines, with no error, and the error fixture with at least one. Its
// leading bytes are held by TestRootErrorLayout in tsengine, which reads the
// root padding they give. The draws are slow
// under -race, so the test runs only with FATHOM_LX3C_B2A set (to a file
// that receives the per-entry-point summary, or to 1).
func TestLX3cB2aDraws(t *testing.T) {
	out := os.Getenv("FATHOM_LX3C_B2A")
	if out == "" {
		t.Skip("set FATHOM_LX3C_B2A to run the LX-3c draws")
	}
	lock, err := tsengine.LoadGrammarLock()
	if err != nil {
		t.Fatal(err)
	}
	type summary struct {
		Blob        string `json:"blob"`
		Draws       int    `json:"draws"`
		Duplicates  int    `json:"duplicates"`
		Inputs      int    `json:"inputs"`
		ErrorInputs int    `json:"error_inputs"`
		InputsSHA   string `json:"inputs_sha256"`
		Unsound     []int  `json:"flag_clear_count_positive_draws,omitempty"`
		SetZero     int    `json:"flag_set_count_zero,omitempty"`
		CleanSHA    string `json:"clean_sha256"`
		ErrorSHA    string `json:"error_sha256"`
	}
	readFlag := os.Getenv("FATHOM_LX3C_B2A_FLAG") != ""
	var mu sync.Mutex
	got := map[string]summary{}
	t.Run("entry", func(t *testing.T) {
		for _, row := range lock.Grammars {
			for _, entry := range row.EntryPoints {
				t.Run(entry, func(t *testing.T) {
					t.Parallel()
					clean := lx3cFixture(t, row.Blob, entry, "clean")
					broken := lx3cFixture(t, row.Blob, entry, "error")
					if lines := len(bytes.Split(bytes.TrimSuffix(clean, []byte("\n")), []byte("\n"))); len(clean) < 300 || lines < 5 {
						t.Fatalf("clean fixture: %d bytes and %d lines, want at least 300 and 5", len(clean), lines)
					}
					p, err := tsengine.NewParser(context.Background(), row.Blob, entry)
					if err != nil {
						t.Fatal(err)
					}
					defer p.Close()
					count := func(src []byte) (int, bool) {
						tree, err := p.Parse(src)
						if err != nil {
							t.Fatal(err)
						}
						defer tree.Close()
						flagged := true
						if readFlag {
							if flagged, err = tree.RootErrorFlag(); err != nil {
								t.Fatal(err)
							}
						}
						n, err := tsErrorCount(p, tree)
						if err != nil {
							t.Fatal(err)
						}
						return n, flagged
					}
					if n, _ := count(clean); n != 0 {
						t.Fatalf("clean fixture: tsErrorCount %d, want 0", n)
					}
					if n, _ := count(broken); n == 0 {
						t.Fatal("error fixture: tsErrorCount 0, want above 0")
					}
					var unsound []int
					setZero := 0
					d := lx3cDraw(entry, clean, func(draw int, in []byte) bool {
						n, flagged := count(in)
						if readFlag && !flagged && n > 0 {
							unsound = append(unsound, draw)
						}
						if readFlag && flagged && n == 0 {
							setZero++
						}
						return n > 0
					})
					cs, es := sha256.Sum256(clean), sha256.Sum256(broken)
					mu.Lock()
					got[entry] = summary{Blob: row.Blob, Draws: d.draws, Duplicates: d.duplicates, Inputs: d.inputs,
						ErrorInputs: d.errorInputs, InputsSHA: d.inputsSHA, CleanSHA: hex.EncodeToString(cs[:]), ErrorSHA: hex.EncodeToString(es[:]),
						Unsound: unsound, SetZero: setZero}
					mu.Unlock()
				})
			}
		}
	})
	if t.Failed() {
		return
	}
	named := map[string]bool{"typescript": true, "javascript": true, "csharp": true, "astro": true, "elixir": true,
		"html": true, "kotlin": true, "scss": true, "svelte": true, "vim": true}
	entries := make([]string, 0, len(got))
	for e := range got {
		entries = append(entries, e)
	}
	sort.Strings(entries)
	reached, unsound, setZero := 0, 0, 0
	for _, e := range entries {
		s := got[e]
		unsound += len(s.Unsound)
		setZero += s.SetZero
		if len(s.Unsound) > 0 {
			t.Errorf("N3c-B2a: %s: flag clear while tsErrorCount > 0 at draws %v", e, s.Unsound[:min(10, len(s.Unsound))])
		}
		t.Logf("%s (%s): %d error inputs of %d read, %d draws, %d duplicates, inputs %s", e, s.Blob, s.ErrorInputs, s.Inputs, s.Draws, s.Duplicates, s.InputsSHA)
		if s.ErrorInputs >= 200 {
			reached++
		}
		if s.ErrorInputs < 20 {
			t.Errorf("%s: %d error inputs, floor 20", e, s.ErrorInputs)
		}
		if named[s.Blob] && s.ErrorInputs < 200 {
			t.Errorf("%s: %d error inputs, a named entry point's floor is 200", e, s.ErrorInputs)
		}
	}
	t.Logf("%d of %d entry points reach 200 (floor 50); %s", reached, len(entries), runtime.Version())
	if readFlag {
		t.Logf("flag read on every input: flag clear while tsErrorCount > 0: %d; flag set with tsErrorCount 0: %d", unsound, setZero)
	}
	if reached < 50 {
		t.Errorf("%d entry points reach 200, floor 50", reached)
	}
	if out != "1" {
		b, err := json.MarshalIndent(map[string]any{"go": runtime.Version(), "entry_points": got}, "", " ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, append(b, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// lx3cInsertBytes are the bytes an insert draws from, ascending: the 32 ASCII
// punctuation characters, space, tab, newline, 'a' and '0'.
var lx3cInsertBytes = func() []byte {
	var b []byte
	for c := byte(0); c < 0x80; c++ {
		punct := c >= '!' && c <= '~' && !(c >= '0' && c <= '9') && !(c >= 'A' && c <= 'Z') && !(c >= 'a' && c <= 'z')
		if punct || c == ' ' || c == '\t' || c == '\n' || c == 'a' || c == '0' {
			b = append(b, c)
		}
	}
	return b
}()

type lx3cDrawResult struct {
	draws, duplicates, inputs, errorInputs int
	inputsSHA                              string
}

// lx3cDraw runs the B2a rule over src for entry; flagged reports whether an
// input, read at the given draw number, has tsErrorCount > 0.
func lx3cDraw(entry string, src []byte, flagged func(draw int, in []byte) bool) lx3cDrawResult {
	h := fnv.New64a()
	h.Write([]byte(entry))
	rng := rand.New(rand.NewPCG(h.Sum64(), 0x4c5833634b32))
	seen := map[string]bool{string(src): true}
	ordered := sha256.New()
	var r lx3cDrawResult
	for r.draws < 5000 && r.errorInputs < 200 {
		r.draws++
		var in []byte
		switch rng.IntN(4) {
		case 0: // delete one byte
			i := rng.IntN(len(src))
			in = append(append(in, src[:i]...), src[i+1:]...)
		case 1: // insert one byte
			i := rng.IntN(len(src) + 1)
			b := lx3cInsertBytes[rng.IntN(len(lx3cInsertBytes))]
			in = append(append(append(in, src[:i]...), b), src[i:]...)
		case 2: // swap two adjacent bytes
			i := rng.IntN(len(src) - 1)
			in = bytes.Clone(src)
			in[i], in[i+1] = in[i+1], in[i]
		case 3: // truncate to the first k bytes
			in = bytes.Clone(src[:rng.IntN(len(src))])
		}
		if seen[string(in)] {
			r.duplicates++
			continue
		}
		seen[string(in)] = true
		r.inputs++
		sum := sha256.Sum256(in)
		ordered.Write([]byte(hex.EncodeToString(sum[:]) + "\n"))
		if flagged(r.draws, in) {
			r.errorInputs++
		}
	}
	r.inputsSHA = hex.EncodeToString(ordered.Sum(nil))
	return r
}

func lx3cFixture(t *testing.T, blob, entry, kind string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("tsengine", "testdata", "rooterror", blob, entry+"."+kind))
	if err != nil {
		t.Fatalf("no %s fixture for %s/%s: %v", kind, blob, entry, err)
	}
	return b
}

func TestLX3cInsertBytes(t *testing.T) {
	want := []byte("\t\n !\"#$%&'()*+,-./0:;<=>?@[\\]^_`a{|}~")
	if !bytes.Equal(lx3cInsertBytes, want) || len(want) != 37 {
		t.Fatalf("insert bytes %q (%d), want %q", lx3cInsertBytes, len(lx3cInsertBytes), want)
	}
}
