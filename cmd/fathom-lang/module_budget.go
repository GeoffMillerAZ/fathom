package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"runtime/debug"
	"strconv"
	"time"

	"github.com/geoffmilleraz/fathom/internal/extractor/tsengine"
	"github.com/geoffmilleraz/fathom/internal/readlimit"
	"github.com/geoffmilleraz/fathom/pkg/lang"
	"github.com/geoffmilleraz/fathom/pkg/lang/supervise"
)

// ADR-122. Only a supervised child may change its grammar allocator. The
// parent checks the budget before spawning and the child checks it again.
type moduleBudgetKey struct{}

const moduleBudgetParent = "FATHOM_LANG_BUDGET_PARENT"

const (
	grammarMiB     = 1 << 20
	stockModuleMiB = tsengine.MemoryLimitPages / 16
)

func moduleFlag(fs *flag.FlagSet) *string {
	return fs.String("module-memory", "64MiB", "grammar memory per module in a supervised child, 64 to 256 whole MiB (provisional)")
}

// Budget for the pool, a copying grow, two reservations per abandoned
// operation and headroom for the rest of the process. The watchdog remains
// authoritative. Reserve 125% of 3.65 times the module size, at least 1 GiB.
func moduleBudgetMiB(mib uint64, deadline, backstop time.Duration) (uint64, error) {
	if deadline <= 0 || deadline > lang.DefaultReadDeadline || backstop <= 0 || killMargin < 0 || killMargin > time.Duration(math.MaxInt64)-deadline {
		return 0, errors.New("-module-memory needs finite supervision bounds")
	}
	abandoned := uint64((deadline + killMargin) / backstop)
	reserve := max(uint64(1024), (mib*365*125+9999)/10000)
	base := (tsengine.MaxLiveModules+1)*mib + reserve
	if abandoned > (math.MaxUint64-base)/(2*mib) {
		return 0, errors.New("-module-memory budget overflow")
	}
	return base + 2*abandoned*mib, nil
}

func configureModule(ctx context.Context, fs *flag.FlagSet, size string, ceiling uint64, deadline time.Duration) (context.Context, error) {
	n, err := parseSize(size)
	if err != nil || n%grammarMiB != 0 || n < stockModuleMiB*grammarMiB || n > 256*grammarMiB {
		return ctx, usageError{errors.New("-module-memory needs 64 to 256 whole MiB")}
	}
	mib := n / grammarMiB
	if mib == stockModuleMiB {
		return ctx, nil
	}
	enabled := func(name string) bool {
		f := fs.Lookup(name)
		return f != nil && f.Value.String() == "true"
	}
	if processless(hostOS) || ctx.Value(inProcessKey{}) != nil || enabled("in-process") || supervise.OverlayTree(ctx) != nil {
		return ctx, usageError{errors.New("-module-memory above 64MiB requires a separate supervised process")}
	}
	var archive bool
	fs.Visit(func(f *flag.Flag) { archive = archive || f.Name == "archive" })
	if archive || enabled("archive-child") || enabled("segment") || enabled("yaml-keys") {
		return ctx, usageError{errors.New("-module-memory above 64MiB does not support archive or derived reads")}
	}
	if jobs, ok := ctx.Value(treeJobsKey{}).(int); ok && jobs > 1 {
		return ctx, usageError{errors.New("-module-memory above 64MiB requires -jobs 1")}
	}
	need, err := moduleBudgetMiB(mib, deadline, tsengine.EffectiveParseBackstop())
	if err != nil {
		return ctx, usageError{err}
	}
	if need > ceiling/grammarMiB {
		return ctx, usageError{fmt.Errorf("-module-memory %dMiB needs -max-memory of at least %dMiB", mib, need)}
	}
	if enabled("supervised-child") {
		// This is an invocation check, not authentication. Like the child
		// protocol itself it guards against starting a worker by hand.
		if parent := os.Getppid(); parent <= 1 || os.Getenv(moduleBudgetParent) != strconv.Itoa(parent) {
			return ctx, usageError{errors.New("-module-memory increase requires the supervising parent")}
		}
		if err := tsengine.RaiseMemoryLimitPages(uint32(mib * 16)); err != nil {
			return ctx, usageError{fmt.Errorf("-module-memory: %w", err)}
		}
		// Keep the collector at the settings used to size the reserve.
		debug.SetGCPercent(100)
		debug.SetMemoryLimit(math.MaxInt64)
		ctx = readlimit.WithChildRecycle(ctx, func() bool {
			return shouldRecycle(tsengine.MemoryLimit(), tsengine.BackstopCount)
		})
	}
	ctx = context.WithValue(ctx, treeJobsKey{}, 1)
	return context.WithValue(ctx, moduleBudgetKey{}, mib), nil
}

func childModuleArgs(ctx context.Context, args []string) []string {
	if mib, ok := ctx.Value(moduleBudgetKey{}).(uint64); ok {
		return append(args, "-module-memory", strconv.FormatUint(mib, 10)+"MiB")
	}
	return args
}

func shouldRecycle(limit uint32, backstops func() uint64) bool {
	return limit > tsengine.MemoryLimitPages && backstops() > 0
}
