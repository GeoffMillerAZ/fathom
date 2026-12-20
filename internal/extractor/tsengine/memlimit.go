package tsengine

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// wasm32Pages is the bound of wasm32 linear memory, 4 GiB in 64 KiB pages.
// The runtime config gives every module this bound so that every grow,
// including one that would cross the limit from below, reaches the module's
// host allocator, which holds the limit (T177-R1, R2). wazero refuses a grow
// past the runtime's maximum before it asks any allocator, so with the
// runtime at the limit a refused grow could not be observed.
const wasm32Pages = 65536

// limitedMemory backs one grammar module's linear memory and holds the
// memory limit for it. A grow past the limit is refused, and the refusal is
// recorded for the engine call in progress (budgeted reads it). Its buffer
// never has a capacity over the limit, whatever maximum wazero passes
// (T177-R3 e).
type limitedMemory struct {
	limit   uint64 // bytes
	buf     []byte
	refused atomic.Bool
}

func newLimitedMemory(capBytes uint64) *limitedMemory {
	m := &limitedMemory{limit: uint64(MemoryLimit()) * 65536}
	m.buf = make([]byte, 0, min(capBytes, m.limit))
	return m
}

// Reallocate implements experimental.LinearMemory. It returns nil, which the
// guest reads as a failed memory.grow, for a size past the limit.
func (m *limitedMemory) Reallocate(size uint64) []byte {
	if size > m.limit {
		m.refused.Store(true)
		return nil
	}
	if size <= uint64(cap(m.buf)) {
		m.buf = m.buf[:size]
		return m.buf
	}
	grown := make([]byte, size, min(max(size, 2*uint64(cap(m.buf))), m.limit))
	copy(grown, m.buf)
	m.buf = grown
	return m.buf
}

// Free implements experimental.LinearMemory.
func (m *limitedMemory) Free() { m.buf = nil }

// beginCall clears the refusal record, so that it belongs to one engine call
// (T177-R3 d).
func (m *limitedMemory) beginCall() {
	if m != nil {
		m.refused.Store(false)
	}
}

// refusedGrow reports whether a grow was refused during the call in progress.
func (m *limitedMemory) refusedGrow() bool { return m != nil && m.refused.Load() }

// instantiate is the one constructor of a grammar module (T177-R3 a): it
// installs the module's host allocator, and a test fails if any other
// non-test file of this package instantiates a module. It fails closed: when
// the module's first allocation is refused or fails, it returns an error and
// no module (R3 c).
func instantiate(ctx context.Context, r wazero.Runtime, cm wazero.CompiledModule) (mod api.Module, mem *limitedMemory, err error) {
	alloc := experimental.MemoryAllocatorFunc(func(capBytes, _ uint64) experimental.LinearMemory {
		mem = newLimitedMemory(capBytes)
		return mem
	})
	defer func() {
		if rec := recover(); rec != nil {
			mod, mem, err = nil, nil, fmt.Errorf("tsengine: instantiate: the module's first memory allocation failed (%v)", rec)
		}
	}()
	mod, err = r.InstantiateModule(experimental.WithMemoryAllocator(ctx, alloc), cm, wazeroModuleConfig())
	if err != nil {
		return nil, nil, err
	}
	if mem == nil || mem.refusedGrow() {
		_ = mod.Close(ctx)
		return nil, nil, fmt.Errorf("tsengine: instantiate: the module's memory was not allocated within the %d-page limit", MemoryLimit())
	}
	return mod, mem, nil
}
