// Command lx-neighbors is LX-45's census (docs/plans/library-excellence.md,
// issue "Count before build"): per ring 1 language, over a native SCIP index
// of each development subject and the subject's source at the indexed SHA,
// it counts N_native (resolved call pairs with a callee definition in the
// index), N_same (a bare call whose callee is the one definition of that name
// in the caller's file) and N_imp (a callee outside the caller's file that is
// the one definition of the written name in the files, for Go the packages,
// the caller's file imports directly; import truth from the index), with the
// pairs neither rule takes and the sites outside the floor.
//
//	go run ./calibration/oracles/lx-neighbors -lang go \
//	  -subject name=<checkout>=<index.scip>=<sha> [-subject ...] > census.json
//
// Bench-only: it reads a SCIP file and the subject's files and never runs a
// tool, uses the network or uses git; the indexes are taken by the pinned
// producers' own recipes (calibration/oracles/scip-*/README.md). The output
// is the frozen census JSON: tool, version, index digest and subject SHA per
// subject, the counts, and the pooled counts with the floor applied.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"google.golang.org/protobuf/proto"

	scippb "github.com/geoffmilleraz/fathom/third_party/scip"
)

// Floor is the note's floor: N_same and N_imp each at least this share of
// N_native. SampleMin is B2's minimum per cell.
const (
	Floor     = 0.20
	SampleMin = 300
)

// Subject is one subject's census.
type Subject struct {
	Name        string `json:"name"`
	SHA         string `json:"sha"`
	Tool        string `json:"tool"`
	Version     string `json:"version"`
	IndexSHA256 string `json:"index_sha256"`
	Counts      Counts `json:"counts"`
}

// Verdict is the floor and sample check of one strategy over the pool.
type Verdict struct {
	N        int     `json:"n"`
	Share    float64 `json:"share_of_n_native"`
	Floor    bool    `json:"floor_holds"`
	Sample   bool    `json:"sample_minimum_holds"`
	Strategy string  `json:"strategy"`
}

// Reading is one language's census.
type Reading struct {
	Language string    `json:"language"`
	Subjects []Subject `json:"subjects"`
	Pooled   Counts    `json:"pooled"`
	Same     Verdict   `json:"same_file"`
	Imported Verdict   `json:"imported_file"`
}

type multi []string

func (m *multi) String() string     { return strings.Join(*m, ",") }
func (m *multi) Set(v string) error { *m = append(*m, v); return nil }

func main() {
	lang := flag.String("lang", "", "ring 1 language: go, python, typescript, javascript, rust")
	var subs multi
	flag.Var(&subs, "subject", "name=<checkout>=<index.scip>=<sha> (repeatable)")
	flag.Parse()
	r, err := run(*lang, subs)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lx-neighbors:", err)
		os.Exit(1)
	}
	if err := write(os.Stdout, r); err != nil {
		fmt.Fprintln(os.Stderr, "lx-neighbors:", err)
		os.Exit(1)
	}
}

func write(w io.Writer, r Reading) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func run(lang string, subs []string) (Reading, error) {
	l, ok := LangFor(lang)
	if !ok {
		return Reading{}, fmt.Errorf("unknown -lang %q", lang)
	}
	out := Reading{Language: lang}
	for _, s := range subs {
		parts := strings.SplitN(s, "=", 4)
		if len(parts) != 4 {
			return Reading{}, fmt.Errorf("-subject %q: want name=<checkout>=<index>=<sha>", s)
		}
		raw, err := os.ReadFile(parts[2])
		if err != nil {
			return Reading{}, err
		}
		sub, err := censusOf(raw, Source(parts[1]), l)
		if err != nil {
			return Reading{}, fmt.Errorf("%s: %w", parts[0], err)
		}
		sub.Name, sub.SHA = parts[0], parts[3]
		out.Subjects = append(out.Subjects, sub)
	}
	out.finish()
	return out, nil
}

func censusOf(raw []byte, src func(string) []byte, l Lang) (Subject, error) {
	idx := &scippb.Index{}
	if err := proto.Unmarshal(raw, idx); err != nil {
		return Subject{}, fmt.Errorf("decode index: %w", err)
	}
	sum := sha256.Sum256(raw)
	ti := idx.GetMetadata().GetToolInfo()
	return Subject{Tool: ti.GetName(), Version: ti.GetVersion(), IndexSHA256: hex.EncodeToString(sum[:]),
		Counts: Census(idx, src, l)}, nil
}

func (r *Reading) finish() {
	for _, s := range r.Subjects {
		r.Pooled = r.Pooled.add(s.Counts)
	}
	verdict := func(n int, strategy string) Verdict {
		v := Verdict{N: n, Strategy: strategy}
		if r.Pooled.NNative > 0 {
			v.Share = float64(n) / float64(r.Pooled.NNative)
		}
		v.Floor = r.Pooled.NNative > 0 && float64(n) >= Floor*float64(r.Pooled.NNative)
		v.Sample = n >= SampleMin
		return v
	}
	r.Same = verdict(r.Pooled.NSame, "same-file")
	imp := "imported-file"
	if l, _ := LangFor(r.Language); l.ByPackage {
		imp = "imported-package"
	}
	r.Imported = verdict(r.Pooled.NImp, imp)
}

// add sums two censuses field by field.
func (c Counts) add(o Counts) Counts {
	var a, b map[string]int
	ja, _ := json.Marshal(c)
	jb, _ := json.Marshal(o)
	_ = json.Unmarshal(ja, &a)
	_ = json.Unmarshal(jb, &b)
	for k, v := range b {
		a[k] += v
	}
	js, _ := json.Marshal(a)
	var out Counts
	_ = json.Unmarshal(js, &out)
	return out
}

// Source reads subject-relative paths under root, refusing any path that
// leaves it, a symlink included, and bounding each read.
func Source(root string) func(string) []byte {
	const maxRead = 8 << 20
	return func(rel string) []byte {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if r, err := filepath.Rel(root, p); err != nil || strings.HasPrefix(r, "..") {
			return nil
		}
		fi, err := os.Lstat(p)
		if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxRead {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		return b
	}
}
