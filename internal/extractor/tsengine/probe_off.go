//go:build !fathom_engineprobe

package tsengine

// The product build's twins of the engine probe (probe_hooks.go): no-ops.

func probeQueryRun(*Query) error    { return nil }
func probeQueryDone(*Query, *error) {}
func probeDiscard(*Parser)          {}
func probeCall(*Parser, string)     {}

func probeRootErrorFlag(flagged bool, _ error) bool { return flagged }
