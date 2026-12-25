package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
	"github.com/geoffmilleraz/fathom/pkg/lang/view"
)

var supervisedGoFile = lang.File{Path: "a.go", Src: []byte("package a\n\nfunc F() {}\n")}

// The pinned binary is the real command, so the hook in its main is what answers.
func TestSupervisedPinnedFathomLang(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "fathom-lang.exe")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	b, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	s, err := supervise.NewSupervised(supervise.Options{Binary: bin, Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(b))})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.Extract(t.Context(), supervisedGoFile)
	if err != nil || got.Incomplete || len(got.Symbols) != 1 {
		t.Fatalf("the pinned fathom-lang did not read: incomplete=%t symbols=%d, %v", got.Incomplete, len(got.Symbols), err)
	}
}

// A killed library read exports rows, and a nested document, that pass the published schemas with every Stop.
func TestSupervisedKilledRowsValidate(t *testing.T) {
	s, err := supervise.NewSupervised(supervise.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.Extract(t.Context(), supervisedGoFile); err != nil {
		t.Fatal(err)
	}
	// The supervisor may see the death first and start a new reader, which reads the
	// file. That is right too, so the kill is made again until a read meets it.
	var killed lang.Result
	for try := 0; try < 50 && !killed.Incomplete; try++ {
		child, err := os.FindProcess(s.Pid())
		if err != nil {
			t.Fatal(err)
		}
		if err := child.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Fatal(err)
		}
		if killed, err = s.Extract(t.Context(), supervisedGoFile); err != nil {
			t.Fatal(err)
		}
	}
	if !killed.Incomplete || killed.Stop != supervise.StopDied {
		t.Fatalf("incomplete=%t stop=%q: want a killed read", killed.Incomplete, killed.Stop)
	}
	rowsSchema, docSchema := validator(t, "rows"), validator(t, "extract")
	for _, stop := range []string{supervise.StopDied, supervise.StopDeadline, supervise.StopMemory} {
		killed.Stop = stop
		var rows bytes.Buffer
		for _, row := range view.Rows(supervisedGoFile.Path, "", killed) {
			b, err := row.MarshalJSON()
			if err != nil {
				t.Fatal(err)
			}
			rows.Write(append(b, '\n'))
		}
		if err := validateRows(rowsSchema, rows.String()); err != nil {
			t.Errorf("rows with stop %q: %v", stop, err)
		}
		var doc bytes.Buffer
		if err := writeJSON(&doc, struct {
			SchemaVersion int          `json:"schema_version"`
			Files         []fileResult `json:"files"`
		}{schemaVersion, []fileResult{{Path: supervisedGoFile.Path, Result: &killed}}}); err != nil {
			t.Fatal(err)
		}
		if err := docSchema(doc.Bytes()); err != nil {
			t.Errorf("document with stop %q: %v", stop, err)
		}
	}
}
