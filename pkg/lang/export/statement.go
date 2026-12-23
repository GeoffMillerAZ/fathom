package export

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
)

// Statement types and the predicate type the SBOM writer produces.
const (
	statementType     = "https://in-toto.io/Statement/v1"
	statementPredType = "https://cyclonedx.org/bom"
)

// ErrNoSubject refuses a Statement with no subject: no input file was read.
var ErrNoSubject = errors.New("no-subject: no input file was read")

// SubjectWithheldError refuses a Statement because the credential check withheld the path of one or more
// subjects. It carries the count only, so the refusal never names a withheld path.
type SubjectWithheldError struct{ Count int }

func (e SubjectWithheldError) Error() string {
	return fmt.Sprintf("subject-withheld: the credential check withheld %d subject path(s)", e.Count)
}

// Subject is one input file: its path and the lowercase hex SHA-256 of its bytes.
type Subject struct {
	Path   string
	SHA256 string
}

// WriteStatement writes an in-toto v1 Statement whose subjects are the input files and whose predicate is the
// document in predicate, unchanged. The trailing newline of predicate is framing and is not kept. The output
// is unsigned and says nothing about who made it.
//
// It writes nothing when it refuses: no subject, a subject path the credential check withholds, or a digest
// that is not 64 lowercase hex digits.
func WriteStatement(w io.Writer, subjects []Subject, predicate []byte) error {
	if len(subjects) == 0 {
		return ErrNoSubject
	}
	withheld := 0
	for _, s := range subjects {
		if SafePath(s.Path) == "" {
			withheld++
		}
	}
	if withheld > 0 {
		return SubjectWithheldError{Count: withheld}
	}
	for _, s := range subjects {
		if !isLowerHex64(s.SHA256) {
			return errors.New("subject-digest-invalid: a subject digest is not 64 lowercase hex digits")
		}
	}
	sorted := slices.Clone(subjects)
	slices.SortFunc(sorted, func(a, b Subject) int {
		switch {
		case a.Path < b.Path:
			return -1
		case a.Path > b.Path:
			return 1
		}
		return 0
	})
	type digest struct {
		SHA256 string `json:"sha256"`
	}
	type wireSubject struct {
		Name   string `json:"name"`
		Digest digest `json:"digest"`
	}
	wire := make([]wireSubject, 0, len(sorted))
	for _, s := range sorted {
		wire = append(wire, wireSubject{Name: s.Path, Digest: digest{SHA256: s.SHA256}})
	}
	subjectJSON, err := json.Marshal(wire)
	if err != nil {
		return err
	}
	typeJSON, _ := json.Marshal(statementType)
	predTypeJSON, _ := json.Marshal(statementPredType)
	var buf bytes.Buffer
	buf.WriteString(`{"_type":`)
	buf.Write(typeJSON)
	buf.WriteString(`,"subject":`)
	buf.Write(subjectJSON)
	buf.WriteString(`,"predicateType":`)
	buf.Write(predTypeJSON)
	buf.WriteString(`,"predicate":`)
	buf.Write(bytes.TrimSuffix(predicate, []byte("\n")))
	buf.WriteString("}\n")
	_, err = w.Write(buf.Bytes())
	return err
}

func isLowerHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
