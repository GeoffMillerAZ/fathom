//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly

package main

import (
	"os"

	"github.com/geoffmilleraz/fathom/internal/needrecord"
)

func openNeedsPackageRecord(string) (*os.File, error) {
	return nil, needrecord.Fail(needrecord.OpenUnsupported, "no descriptor-confined file opener on this platform")
}
