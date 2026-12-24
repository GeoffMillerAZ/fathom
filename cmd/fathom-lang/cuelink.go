package main

import (
	"github.com/geoffmilleraz/fathom/internal/langlink"
	_ "github.com/geoffmilleraz/fathom/pkg/lang/cue" // registers the CUE family
)

// The command reads CUE in every verb that builds a Reader, so no call site
// asks for it.
func init() { langlink.LinkByDefault(langlink.CUE) }
