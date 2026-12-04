package view_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/geoffmilleraz/fathom/internal/langrowtest"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

// TestDepRowsCorpusReading is the HLP-15 measurement. It is opt-in like TestRowsCorpusReading and shares its
// loader (corpusSubjects, corpusFiles): it skips unless FATHOM_LP8_CORPUS names the manifest. For every selected
// file it reads the file with the dependency reader (deps.Reader.ReadFiles, dialect inferred from the path),
// exports the batch as dependency rows, rebuilds the nested document from the rows alone and requires the rebuilt
// bytes to equal the nested bytes. It prints the row counts per kind and the lossless result as one deterministic
// JSON aggregate and its SHA-256. No path from the manifest reaches the output.
//
// A path the dependency reader refuses as input (a name outside its path alphabet) is read alone, skipped and
// counted in invalid_path_files: the reader returns one error for a whole batch, so the batch is split.
//
//	FATHOM_LP8_CORPUS=<manifest.json> go test -race -count=1 -run TestDepRowsCorpusReading -v ./pkg/lang/view
func TestDepRowsCorpusReading(t *testing.T) {
	subjects := corpusSubjects(t)
	reader, err := deps.New()
	if err != nil {
		t.Fatal(err)
	}
	type counts struct {
		Files      int `json:"files"`
		File       int `json:"file_rows"`
		Edge       int `json:"edge_rows"`
		Unknown    int `json:"unknown_rows"`
		Complete   int `json:"complete_files"`
		Incomplete int `json:"incomplete_files"`
		InvalidIn  int `json:"invalid_path_files"`
		Lossless   int `json:"lossless_files"`
		Lossy      int `json:"lossy_files"`
	}
	type subjectRow struct {
		Subject  string `json:"subject"`
		Commit   string `json:"commit"`
		Selected int    `json:"selected_files"`
		counts
	}
	var total counts
	var perSubject []subjectRow
	perDialect := map[string]*counts{}
	for _, s := range subjects {
		sr := subjectRow{Subject: s.Subject, Commit: s.Commit}
		dc := perDialect[s.Dialect]
		if dc == nil {
			dc = &counts{}
			perDialect[s.Dialect] = dc
		}
		paths := corpusFiles(t, s)
		sr.Selected = len(paths)
		repo := os.DirFS(s.Path)
		inputs := make([]deps.Input, len(paths))
		for i, p := range paths {
			inputs[i] = deps.Input{Path: p}
		}
		files, err := reader.ReadFiles(t.Context(), repo, inputs)
		if errors.Is(err, deps.ErrInput) {
			files = files[:0]
			for _, in := range inputs {
				one, err := reader.ReadFiles(t.Context(), repo, []deps.Input{in})
				if errors.Is(err, deps.ErrInput) {
					sr.InvalidIn++
					continue
				}
				files = append(files, one...)
			}
		} else if err != nil {
			t.Fatalf("%s: %v", s.Subject, err)
		}
		for _, f := range files {
			rows := append([]deps.Row{deps.Header(1)}, deps.Rows(f)...)
			var b bytes.Buffer
			if err := view.WriteLines(&b, rows); err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
			rebuilt, rerr := langrowtest.DepsRebuild(lines)
			nested, nerr := langrowtest.DepsNested(1, []deps.FileDeps{f})
			if rerr == nil && nerr == nil && bytes.Equal(rebuilt, nested) {
				sr.Lossless++
			} else {
				sr.Lossy++
			}
			sr.Files++
			sr.File++
			sr.Edge += len(f.Edges)
			sr.Unknown += len(f.Unknowns)
			if f.Complete {
				sr.Complete++
			} else {
				sr.Incomplete++
			}
		}
		for _, c := range []*counts{&total, dc} {
			c.Files += sr.Files
			c.File += sr.File
			c.Edge += sr.Edge
			c.Unknown += sr.Unknown
			c.Complete += sr.Complete
			c.Incomplete += sr.Incomplete
			c.InvalidIn += sr.InvalidIn
			c.Lossless += sr.Lossless
			c.Lossy += sr.Lossy
		}
		perSubject = append(perSubject, sr)
	}
	agg := struct {
		Total       counts             `json:"total"`
		Dialects    map[string]*counts `json:"dialects"`
		Subjects    []subjectRow       `json:"subjects"`
		AllLossless bool               `json:"every_file_lossless"`
	}{total, perDialect, perSubject, total.Lossy == 0 && total.Files > 0}
	out, err := json.MarshalIndent(agg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	out = append(out, '\n')
	sum := sha256.Sum256(out)
	fmt.Printf("%s", out)
	fmt.Printf("aggregate sha256: %s\n", hex.EncodeToString(sum[:]))
	if !agg.AllLossless {
		t.Errorf("%d measured files were not lossless", total.Lossy)
	}
}
