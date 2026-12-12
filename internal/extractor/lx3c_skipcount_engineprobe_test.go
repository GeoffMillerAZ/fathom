//go:build fathom_engineprobe

package extractor_test

import (
	"sync/atomic"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
)

// LX-3c N3c-B1: the skipped reads are counted on the built tree only, under
// the engine-probe tag, through the hook of N3c-D2.3. (*tsErrorRun).run is the
// only product caller of RootErrorFlag, so a flag read that returns clear with
// no error is a read that skipped the error query.
func init() {
	lx3cSkipCount = func() (func() int, func()) {
		var n atomic.Int64
		restore := tsengine.SetRootErrorFlagHook(func(flagged bool, err error) bool {
			if !flagged && err == nil {
				n.Add(1)
			}
			return flagged
		})
		return func() int { return int(n.Swap(0)) }, restore
	}
}
