package main

import (
	"errors"
	"io"
	"os"

	"github.com/geoffmilleraz/fathom/internal/needrecord"
	"github.com/geoffmilleraz/fathom/pkg/lang/deps"
)

type needsInputKind byte

const (
	declaredInput needsInputKind = iota
	packageRecordInput
)

// Both caller-named files enter through this seam. Source-root acquisition
// is separate and a supervised child never receives either file name.
var openNeedsInput = func(kind needsInputKind, name string) (*os.File, error) {
	if kind == declaredInput {
		return os.Open(name)
	}
	return openNeedsPackageRecord(name)
}

func readNeedsPackageRecord(name string) *deps.NeedsPackageRecordInput {
	r := new(deps.NeedsPackageRecordInput)
	f, err := openNeedsInput(packageRecordInput, name)
	if err != nil {
		var kind *needrecord.Error
		r.Stopper = needrecord.Unreadable
		if errors.As(err, &kind) {
			r.Stopper = kind.Code
		}
		return r
	}
	defer f.Close()
	s, err := f.Stat()
	switch {
	case err != nil:
		r.Stopper = needrecord.Unreadable
	case !s.Mode().IsRegular():
		r.Stopper = needrecord.NotRegular
	case s.Size() > needrecord.MaxBytes:
		r.Stopper = needrecord.TooBig
	default:
		r.Bytes, err = io.ReadAll(io.LimitReader(f, needrecord.MaxBytes+1))
		if err != nil {
			r.Stopper = needrecord.Unreadable
			r.Bytes = nil
		} else if len(r.Bytes) > needrecord.MaxBytes {
			r.Stopper = needrecord.TooBig
			r.Bytes = nil
		}
	}
	return r
}
