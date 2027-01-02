# The responsible tenant — engineering design

Status: accepted 2026-09-26 (ADR-047). Vision: `docs/vision/36-responsible-tenant.md`.
Plan: `docs/plans/responsible-tenant.md` (RT-1..). Incident: INC-23. Invariants I47–I53.
Grounded in the read-only audit of `4200482a` (82 hazards; the hazard ids below are that
audit's) and the heap profiles `heap-0518`, `heap-2118`, `heap-2315`. Revised 2026-09-26
after a design review (ADR-047's amendment): wave A now removes the known causes, class
assignments follow today's costs, the swap-fraction triggers are gone, the exit rung halts
an ingest before it exits, and the diagnostics socket and Linux readers are deferred.

The design has five parts that must all exist; each is useless alone:

| Part | Owns | Package(s) |
|---|---|---|
| A. Budget, ladder, breaker (the seatbelt) | resident memory, relaunches, host pressure, exit | `internal/tenancy` |
| B. Admission and cancellation | concurrency, abandoned work, overload signal | `internal/tenancy` (gate), `internal/mcp` (dispatch) |
| C. Request cost ∝ answer (the brakes) | whole-tree and whole-table reads, caches | `internal/corpus`, `internal/memo`, `internal/store`, `internal/lint/tenancy` |
| D. Ingest off the request path | refresh, streaming, typed pass, extractor leak | `internal/refresh`, `internal/fusion` |
| E. Hygiene and visibility | launchd, kill switch, scratch daemons, tests, hooks, disk, surfaces | `cmd/fathom`, `internal/hookguard`, `internal/testisolate` |

Contents: §1 config, §2 tenancy, §3 admission, §4 the request-path rule, §5 memo, §6 derived
facts, §7 refresh and streaming ingest, §8 launchd and lifecycle, §9 kill switch, §10
scratch daemons and tests, §11 hooks, §12 disk, §13 visibility, §14 console, §15 proof and
the stress harness, §16 rollout, §17 invariants and records.

---

## 1. Configuration: `[tenancy]` (user scope only)

Budgets are machine contracts (P13, law 13: user scope sets defaults, a cloned repository
must not raise a laptop's ceiling). They are read from `~/.fathom/config.toml` and env
only; a `[tenancy]` table in a repository's `.fathom/config.toml` is ignored and doctor
names it (`tenancy_scope`). CUE: `#Tenancy` in `schema/config/schema.cue` with valid and
invalid testdata pairs (`schema/AGENTS.md`).

```toml
# ~/.fathom/config.toml
[tenancy]
budget          = "auto"      # phys_footprint; auto = clamp(RAM/8, 1GiB, 4GiB)
shed_at         = 0.75        # × budget
refuse_at       = 1.00        # × budget
exit_at         = 2.00        # × budget, capped at RAM/4; exit needs 2 consecutive samples
exit_enabled    = true        # managed daemons; false keeps shed/refuse only (disclosed); an ingest is halted before any exit (§2.1)
gc_hint         = "exit"      # SetMemoryLimit target: "exit" | "budget" | "off" | an IEC size
admission       = "observe"   # default until RT-96: "observe" (decide, log, meter, never refuse) | "enforce" | "off"
gomaxprocs      = "auto"      # max(2, NumCPU/2)
child_parallelism = 2         # GOFLAGS=-p for go list / typed pass
notify          = true        # one local notification on a breaker stop or safe-mode entry, ≤ 1/hour

[tenancy.host]
shed_on_pressure   = "warn"      # macOS kern.memorystatus_vm_pressure_level 2
refuse_on_pressure = "critical"  # level 4
refuse_on_swap_growth = "2GiB"   # swap used grew this much in swap_growth_window while fathom ≥ shed mark
swap_growth_window    = "5m"
min_swap_volume_free  = "5GiB"   # /System/Volumes/VM on macOS
min_store_volume_free = "2GiB"   # below it: store_distress
# No swap-used FRACTION trigger: macOS grows swap files on demand, so used/total is
# routinely 80% at normal pressure (this machine, 2026-09-26: 4.9 of 6.1 GB, level 1).

[tenancy.breaker]
safe_after = 3      # counted exits in safe_window → safe mode
safe_window = "30m"
stop_after = 5      # counted exits in stop_window → disabled.json + exit 0
stop_window = "60m"
warmup = "120s"

[tenancy.unmanaged]
idle_exit = "20m"
ttl = "8h"
budget = "512MiB"

[tenancy.caches]
fraction = 0.25     # of budget; one global byte budget across all memo groups
shed_trim = 0.50    # at shed, LRU-evict down to this fraction of the cache budget
idle_drop = "30m"
```

Precedence: flags > env > user config > defaults (the `memoryLimitFromEnvOrConfig` order).
Env: `FATHOM_TENANCY_BUDGET`, `FATHOM_TENANCY_ADMISSION`, `FATHOM_TENANCY_EXIT` (`off`). `FATHOM_TENANCY_ADMISSION=off`
is the escape hatch; it prints a loud startup line and doctor WARNs on every run.

**Migration from `[daemon].memory_limit` / `FATHOM_MEMORY_LIMIT`.** If only the old key is
set, it keeps its meaning (the GC hint) and doctor notes it is superseded by
`[tenancy].gc_hint`; the budget stays `auto`. If both are set, `[tenancy]` wins and doctor
names the conflict. The `memorylimit.go` comment ("catches a runaway before it fills
swap") and `docs/configuration.md`'s paragraph are corrected: the hint is not protection.

Other additive keys: `[connector] respect_gitignore = true`, `extra_ignore = []`,
`include = []` (§4.2); `[references] scan_bytes = "64MiB"`, `scan_wall = "5s"` (§4.5);
`[ingest] inflight_bytes = "64MiB"` (§7.2); `[console] conserve_max_files = 500` (§14).

---

## 2. `internal/tenancy`: budget, sampler, ladder, breaker

Pure Go, no store import, deterministic (injected clock and sampler; sorted outputs;
`internal/AGENTS.md`). It holds the policy; `cmd/fathom` wires the OS readers in.

```go
type Budget struct {
    Budget, Shed, Refuse, Exit, GCHint, Caches int64 // bytes
    Slots  map[Class]int
    PerCall map[Class]int64 // byte ceiling per ticket
    Deadline map[Class]time.Duration
}
func ResolveBudget(cfg Config, host HostFacts) (Budget, []Note) // notes name every derivation

type Sample struct {
    At time.Time
    Late time.Duration       // how late this sample ran against its 2 s tick
    Footprint int64          // phys_footprint (darwin), RSS (linux); -1 = Unknown
    Children int64           // summed phys_footprint of the child-process tree (go list, git, rg)
    DiskWritten int64        // cumulative bytes written (rusage ri_diskio_byteswritten)
    GoTotalMinusReleased int64 // /memory/classes/total − /memory/classes/heap/released
    HeapLive int64           // /gc/heap/live:bytes
    GCCPUFraction float64    // Δ/cpu/classes/gc/total ÷ Δ/cpu/classes/total
    Pressure PressureLevel   // Normal | Warn | Critical | Unknown
    SwapUsed int64           // growth over a window is a trigger; the used/total fraction never is
    VolumeFree map[string]int64 // store dir, TMPDIR, swap volume
    InFlight map[Class]int; Oldest InFlightEntry
}
type Sampler interface { Sample(ctx context.Context) (Sample, error) }

type Level uint8 // Normal, Shed, Refuse, Exit
type Ladder struct{ /* hysteresis state */ }
func (l *Ladder) Step(s Sample, b Budget) (Level, Transition) // pure
```

Host readers (`hostdarwin.go`, `hostother.go`): macOS
`unix.SysctlUint32("kern.memorystatus_vm_pressure_level")` (1/2/4), `vm.swapusage`
(`xsw_usage`), `hw.memsize`, `unix.Statfs`; the existing cgo `processPhysFootprintBytes`
(`rss_darwin.go`) for the footprint, and `proc_pid_rusage` over the child pids for
`Children` and `DiskWritten`. Elsewhere (Linux included) `hostother.go` reads RSS from
`/proc/self/status` and reports pressure and swap `Unknown`; PSI, cgroup budgets and a
systemd unit wait for a Linux adopter (RT-D8, ADR-047's own revisit trigger). Sampling
costs one syscall set and one `metrics.Read` into preallocated buffers — no stop-the-world
`ReadMemStats` and no allocation in the sampler (`TestLadder_LateSampleEscalatesAndSamplerZeroAlloc`).

**Unknown readings.** An `Unknown` pressure or swap reading is disclosed in `/statusz`,
`resources` and doctor and is never a rung trigger, so a sysctl failure or an unsupported
platform does not park the daemon in `shed`. An `Unknown` footprint disables the ladder,
disclosed as `ladder: off (footprint unknown)`; admission still applies in its configured
mode and the producer governor then follows admission alone.

**Children.** `go list -export`, `git` and `rg` run as children and their memory is not in
the daemon's `phys_footprint`. `Footprint + Children` is what the ladder compares with the
shed and refuse marks (P23: declare what you take); the exit rung compares the daemon's own
footprint and kills the child tree before it exits. Both numbers are in `resources`, the
ring and `/metrics` (`fathom_children_footprint_bytes`).

Cadence: every 2 s (the measured runaway was ~7.5 GB/min, so ~250 MB resolution). The
sampler records its own lateness: a sample more than 3× late (≥ 6 s, the GC limiter or swap
stalled it) counts as a second consecutive over-mark sample, so a stalled sampler escalates
instead of waiting. Sampling alone cannot bound an I/O-bound stampede (a 32-way
`os.ReadFile` burst grows by GB per second), which is why the producers check the level
themselves (§2.1).

### 2.1 The ladder

| Level | Enter when (any) | Actions (each logged, counted, shown in `/statusz`) |
|---|---|---|
| `normal` | below all marks | admission per slots |
| `shed` | footprint + children ≥ `shed_at`; pressure ≥ warn | `memo.Trim(Shed)`: LRU eviction down to `shed_trim` (50%) of the cache budget, one rebuild flight process-wide while shed (before wave C's `memo`: drop the console and fleet memos, keep the graph and symbol caches); pause background work (auto-refresh via `ensure()` in wave B, the refresh queue from wave D, console jobs, feeders); auto-refresh answers stale with `refresh: deferred (shed)`; start the flight recorder; `debug.FreeOSMemory()` once on entry (then at most 1 per 30 s, after each heavy ticket release) |
| `refuse` | footprint + children ≥ `refuse_at`; pressure critical; swap used grew > 2 GiB in 5 min while fathom ≥ the shed mark; swap-volume free < 5 GiB | also: `memo.Drop(Refuse)` (every cache); `tree`, `fleet`, `ingest` return 503 for everyone; `index` wait drops to 0 for hooks and 1 s for agents; **every** in-flight `tree`/`fleet` ticket is cancelled, youngest first (`outcome: abandoned-by-governor`); tree, fleet and ingest producers halt (below); adoption suspended; decision port closed; one diag capture (§13.4) |
| `exit` | own footprint ≥ exit mark for 2 consecutive samples (a > 3× late sample counts as the second); or pressure critical for 60 s with footprint > budget | first, if an ingest or typed pass is in flight: every producer halts, the ingest is aborted (its watermark does not move, RT-109), its children are killed, its service is **quarantined**, `debug.FreeOSMemory()`, and the next sample decides; if still over (or nothing was in flight): kill the child tree, diag capture (heap only, ≤ 1 s), `exit` lifecycle row `{reason: over_budget, footprint, top in-flight, diag}`, `os.Exit(70)` at once — no drain |

Step-down: 60 s below 0.6 × the current rung's threshold. Entry needs 2 consecutive
samples except `exit`'s own rule. The swap-used fraction alone never moves the ladder
(`TestLadder_SwapFractionAloneNeverSheds`); RT-M13 pre-registers that the daemon spends
≤ 2% of a week in shed or above, else the host triggers are retuned.

**RT-M1 counts the tenant's refusals, not the host's (amended 2026-10-11, forward-only).**
Each refuse window records the trigger it was entered on. RT-M1's refuse clause (≤ 15
min/day) counts only the refuse minutes entered while fathom's own footprint (self +
children) is past its shed mark. Refuse minutes entered on a host trigger (swap-volume free
< 5 GiB, host memory pressure critical) while fathom is under its shed mark are reported per
day as host-starved minutes, against a separate availability bar of ≤ 60 min/day. Every
other RT-M1 clause is unchanged. Why: RT-M1 gates whether fathom may add tables and
background work, a question about fathom's own consumption; refusing work while the host is
starved is the behaviour this ladder asks for, so counting it as a tenant failure measured
the host, not the tenant. Pre-registered before its first window, 2026-10-12 00:00Z ..
2026-10-19 00:00Z, read from the product's day log (which already records the trigger); the
`fathom resources --days` verdict code follows. The 2026-10-04..2026-10-11 window FAILed as
written (27 host-floor refuse minutes on 2026-10-09) and is not re-read.

**Host pressure is proportional (amended 2026-10-19; ADR-047's added Revisit fired).** From
2026-10-12 to 2026-10-18 the daemon spent 30% of the week in shed, almost all of it entered
at pressure `warn` while fathom held about 70 MB to 3.4 GB under a 3 GiB shed mark
(`docs/bench/readings/tenancy/rt-m1-2026-10-19.md`). Trimming a small cache and deferring
refresh gave the host nothing back, and the trim evicted the call graph each later call
rebuilt for 8 s. Pressure at or above `shed_on_pressure` now counts as a shed trigger only
while footprint + children is at or above `[tenancy.host] allowance` × budget (default 0.45,
0.6 × `shed_at`; 0 restores the old rule): the swap-growth trigger's precondition applied to
`warn`. A rung entered on pressure steps down when pressure clears or combined stays under
0.6 × the allowance for 60 s. A refresh that grows fathom past the allowance while the host
is at `warn` re-enters shed within two samples. Pressure `critical` and the swap-volume floor
are unchanged, and their refuse minutes still count on RT-M1's host-starved bar. There is no
hold flag: a level that pauses work is shed and is counted as shed. RT-M13 reads from
`fathom resources --days` (RT-189).

Amended 2026-10-26, after RT-M1's second FAIL on the floor (`docs/bench/readings/tenancy/rt-m1-2026-10-26.md`), as
the plan pre-registered: the swap-volume floor refuses only while host pressure is at or above `[tenancy.host]
floor_on_pressure` (default `warn`; `normal` restores the rule above, `critical` narrows it further). Its minutes
still count on RT-M1's host-starved bar, and pressure `critical` is unchanged. Of the window's 39 floor entries, 9
were at normal pressure, which is RT-M13's failing criterion; the other 30 were at `warn` and still refuse.

**The producer governor.** The ladder publishes its level in one atomic. Every byte
producer reads it before each unit of work — `LocalConnector.Fetch` and `Sources` before
each file, `corpus` reads and scans before each file, store row decoding every 1,000 rows,
the ingest fetch workers before each file — and returns `ErrOverBudget` when
`tenancy.ProducerAllows(class)` says no: tree, fleet and ingest producers at `refuse`, every
producer at the exit mark. A runaway loop therefore halts within one file or 1,000 rows of
the rung, independent of sampling latency, and its caller returns a named partial (§3.4).
This is what bounds memory in waves A–B, before per-call `Charge` exists in most producers.

**Quarantine.** A service whose ingest was halted at the exit mark, or was in flight when
the daemon exited `over_budget`, is written to the lifecycle ledger as
`quarantine{service, footprint, reason}`. `ensure()`, the refresh queue and warm-up never
re-queue it; `/statusz`, `resources` and the primer name it (`quarantined: app-kit exceeded
budget during ingest — fathom ingest app-kit to retry`); an explicit `ingest` clears it.
Without this, `ingest_state = in_progress` would re-ingest the same service at every start,
exit again, and walk the breaker to a fleet-wide stop.

**Store distress** is a separate flag, not a rung: store-volume free < 2 GiB, or any
`SQLITE_FULL`/`SQLITE_IOERR` from the store. Ingest and writes are refused with the named
reason; a read that fails returns a named error, never zero. This fixes
`fleetAdapter.SymbolsFor` returning nil on any error and `list_services` then reporting
`symbol_count 0` (I38; hazard disk-writes-and-disk-full-invisible-rendered-as-zero).

### 2.2 GC hint and runtime

`applyMemoryLimit` takes `Budget.GCHint` (default the exit mark) instead of a fixed 3 GiB.
A limit at the budget would make the band between the refuse and exit marks a GC-thrash
band (the Go GC guide warns against a limit near the live heap; the limiter may take up to
half of GOMAXPROCS while in-flight work finishes). The ladder does the bounding; the hint
only keeps the heap from outrunning the exit mark. RT-M7 reads the GC CPU fraction below
the refuse mark and inside refuse windows (the fraction is in every refuse diag capture) and
moves the hint to `off` if it thrashes.
`GOMAXPROCS = max(2, NumCPU/2)` for managed daemons unless `GOMAXPROCS` is in the env.
The typed-pass sampler (`samplePeakHeapInuse`) moves to `runtime/metrics` and its log line
is relabelled `process heap during pass` with the concurrent in-flight tickets beside it;
the pass's own cost is attributed with pprof labels set by `refresh` (hazard
typed-pass-peak-misattributes-process-heap).

### 2.3 Lifecycle ledger and breaker

`~/.fathom/daemon/<id>/lifecycle.jsonl` (`<id>` = the launchd label when managed, else
`addr-<port>-<pid>`, or the value of `serve-http --lifecycle-id <id>` — used by the stress
harness so an unmanaged daemon keeps one ledger across its simulated relaunches), append-only, rotated at 1 MiB keeping one generation, rows carry
`schema_version` and `fathom_version` (I32's pattern):

| Row | Fields |
|---|---|
| `start` | pid, binary_commit, managed, plist_schema, mode |
| `exit` | pid, code, reason (`over_budget`, `drain`, `adopt`, `stop`, `unclean`, `parent_exit`, `idle`, `ttl`, `unlinked`, `port_held`, `start_failed`), uptime, last sample, top in-flight, diag path |
| `adopt` | old and new binary commit |
| `mode` | from, to, reason |
| `breaker` | trip reason |
| `stop` | by, reason, until |
| `store_wait` | errno, label (`tcc-wedge` / `volume-not-mounted`) |
| `quarantine` | service, footprint, reason; cleared by an explicit `ingest` |
| `deploy` | pid being replaced, new binary hash; written by `task deploy` before its kickstart |

At start, a `start` without a following `exit` means the predecessor died unclean
(SIGKILL, jetsam, force-quit); the new process writes a synthesized `exit{reason:
unclean, last_sample}` from the ring. Best effort, bounded to 20 files: it scans
`/Library/Logs/DiagnosticReports/JetsamEvent-*` and `fathom_*.diag` since that start for
its pid and adds `jetsam: largestProcess` or `resource: disk writes`.

`func EvaluateBreaker(rows []LifecycleRow, now time.Time, cfg BreakerConfig) BreakerVerdict`
— pure, evaluated at startup **after the kill-switch check and before config, store or
bind**. Counted exits: `over_budget`, `unclean`, `port_held` (foreign holder), `start_failed`
with a non-zero code (a store that opens and is wrong, a module that does not mount, a bind
error that is not a held port: launchd relaunches it every throttle interval), panics. A
process is in safe mode from its `start{mode: safe}` until a `mode` row steps it to normal;
only an over-budget exit while still in safe mode stops the daemon on its own.
Not counted: `adopt`, `stop`, `store_wait`, `drain` (SIGTERM), and an `unclean` death of a
pid named by a `deploy` row written in the preceding 60 s (a `launchctl kickstart -k` whose
SIGTERM did not reach a drained exit). Without the last rule, three agent deploys in 30
minutes would put the daemon in safe mode and five would stop it
(`TestDeployKickstartNotCountedByBreaker`).

| Condition | Result |
|---|---|
| ≥ 3 counted exits in 30 min | start in **safe mode** |
| ≥ 5 counted exits in 60 min, or a safe-mode process exited over budget | write `disabled.json{reason: breaker, detail, since, addr}`, notify once, exit 0 — launchd stays down |

Safe mode: auto-refresh off (stale served with disclosure); console feeders and jobs off;
`tree`/`fleet` refused with `fathom safe mode since 21:07: 3 over-budget exits in 30 min
— run fathom resources`; `point`/`index` served; decision port closed. After 30 min at
`normal` it steps to normal mode under the warm-up rules.

**Warm-up** for `warmup` (120 s) after any start: heavy classes get 1 slot each and
`ensure()` runs no inline ingest (wave B); from wave D the refresh queue drains one service
per 30 s in demand order. This absorbs the cold-cache stampede the empty `seen` map causes
today.

`disabled.json` and `paused.json` govern only the managed daemon (and hooks addressing its
URL). Every writer (`daemon stop`, `pause`, this breaker) records the managed daemon's
listen URL as `addr`; a hook compares its own URL with `addr`, and with
`http://127.0.0.1:7575` only when a hand-made file has none — so a managed daemon on another
port is silenced only when the writer names it. An unmanaged daemon never reads them, so a breaker stop does not block a proof agent's
scratch daemon, and a scratch daemon's ledger never trips the managed one.

---

## 3. Admission, deadlines, cancellation

### 3.1 Cost classes

`toolDescriptor` (`internal/mcp/dispatch.go`) gains `cost CostClass` (and optionally
`costFor(params) CostClass` for argument-dependent tools). `mcp.Register`-style
registration panics at init without one; `TestEveryToolDeclaresCostClass` enumerates the
registry, and `docs/mcp-tools.md` gains a cost column held by `TestMcpToolsDocMatchesRegistry`
(I11).

| Class | Slots (4 GiB budget) | Per-call byte ceiling | Server deadline | Queue wait hook / console / agent / cli | Tools, by today's cost (a tool moves down only in the commit that rewrites it) |
|---|---|---|---|---|---|
| `point` | 16 × budget/GiB = 64 | 8 MiB | 10 s | 100 ms / 2 s / 5 s / 30 s | `capabilities`, `server_stats`, `staleness_report`, `read_source`, `memory_search`, `history`; later `list_services` (RT-144, then RT-79), `obligations` (RT-81 + RT-143 + RT-83), `find_symbol` (RT-85) |
| `index` | `max(2, min(NumCPU−2, budget/512 MiB))` = 8 | 64 MiB | 30 s | 100 ms / 2 s / 5 s / 30 s | `find_symbol`, `find_callers` (until RT-85), `find_callees`, `query_symbols`, `pack_context`, `repo_map`, `verify_plan`, `test_impact`, `rename_impact`, `reachable`, `dead_code`, `community`, `localize`; later `symbol_context` (RT-84 + RT-75), `blast_radius` (§6) |
| `tree` | `max(1, budget/2 GiB)` = 2 | budget/16 = 256 MiB | 60 s | refuse / 2 s / 5 s / 30 s | `symbol_context` (until RT-84 + RT-75), `obligations` (until its wave-A rewrites carry a cost assertion), `search`, `secret_scan`, `cloc`, `spec_coverage`, `traceability`, `safe_delete_check`, `review_change`, `list_sources`, `discoveries`, `references` (one service) |
| `fleet` | 1 | budget/8 = 512 MiB | 120 s | refuse / refuse / 20 s / 30 s | `list_services` (until RT-144 lands with its cost assertion), `references` with `services: ["*"]`, `fleet_drift`, `cross_repo_blast_radius`, `review_diff`, `dep_drift` |
| `ingest` | 1 machine-wide | streamed (§7) | detached | never inline: enqueue | `ingest`, `onboard_service`, auto-refresh, post-commit, typed and CUE passes, `compile_layer` |
| `egress` | 2 | 8 MiB | port timeout | refuse at refuse/safe | decision-port calls (`/route`, obligations re-rank when enabled) |

**A class reflects the tool's current cost.** The first class assignment (wave B) comes
from the audit's measured costs, committed as `internal/mcp/testdata/toolcost.json`; a tool
moves to a cheaper class only in the commit that rewrites it, and that commit carries the
tool's cost assertion (its RT-93 row, or before RT-93 exists an allocation assertion in the
rewrite's own test). `TestCostClassMatchesMeasuredCost` fails when a declared class is
cheaper than the committed measured cost. Assigning by post-rewrite cost would put
`list_services` (~271k rows, ~250 MB a call before RT-144) in 64 `point` slots, and a cold
relaunch storm would exit on ordinary traffic.

**Envelope at 4 GiB:** 64×8 + 8×64 + 2×256 + 1×512 MiB = 2 GiB = 0.5 × budget. On a 1 GiB
budget: 16×8 + 2×64 + 1×64 + 1×128 = 448 MiB. Slot counts and ceilings are derived by
`ResolveBudget`; they are not separately configurable (fewer knobs; RT-M2 retunes the
formula, not a table). **The envelope holds only after wave C**: until the rewrites land and
`Charge` is called by `corpus`, row decoding and rg, the per-call ceilings enforce little.
In wave A the cause fixes and the `Sources` slot bound the known paths; in wave B the
ladder and the producer governor bound memory whatever the cause.

Argument-dependent classes: `references` without `services` is `tree` on the caller's own
service (when an identity resolves, §4.5); with `["*"]`, or an explicit list naming more
than one service (the same per-service work), it is `fleet`.

### 3.2 The gate

```go
type Origin uint8 // Hook, Console, ConsoleInProcess, Agent, CLI, Test
type Request struct {
    Tool, Service string; Class CostClass; Origin Origin
    Deadline time.Time // min(X-Fathom-Deadline, class max)
    Caller CallerID     // pid, ppid, session hash, test flag
}
type Ticket interface {
    Context() context.Context // cancelled on deadline, client gone, or refuse-rung cancellation
    Charge(n int64) error     // ErrOverBudget at the per-call ceiling
    Release(Outcome)          // ok | partial | refused | abandoned | error
}
func (g *Gate) Admit(ctx context.Context, r Request) (Ticket, *Refusal)
type Refusal struct{ Reason, Class, Level string; RetryAfter time.Duration; InFlight []string }
```

Slots are per-class channels with per-origin wait queues; waiters `select` on the slot and
`ctx.Done()`. A request whose remaining client deadline is below the class's observed p50
is refused at once (`reason: cannot finish before your deadline`) — this alone would have
prevented the 19-minute `list_services` runs behind 2-second hooks. `mode=observe` runs
the whole decision, logs and counts every would-refuse, and admits.

`Charge` is called by the byte producers: `corpus` reads and scans, store row decoding
(column bytes), ripgrep output, log readers (wave C; in wave B only the producer governor,
§2.1, stops them). On `ErrOverBudget` the producer stops and
returns what it has with `budget: {partial: true, elided: N, bytes_read, reason}`, rendered
with `readcoverage.RenderCount` as a lower bound.

### 3.3 Where admission happens

- `handleToolsCallWithCtx` admits before invoking the handler (a `tree`/`fleet` refusal
  costs nothing).
- `batch`: capped at 16 calls; the batch holds no ticket; each sub-call is admitted in its
  own class with the parent's deadline; the batch stops at `ctx.Done()`.
- In-process console calls (`inProcessServicesFn`, in-process `fetchServices`, the plans
  worker, conserve, the project index, the model rebuild) go through the same wrapper with
  `origin=console-inprocess`: excluded from agent-traffic counts (as `IsConsoleRead` does),
  included in every resource instrument (hazard in-process-registry-bypasses-instruments).
- Console-origin requests never trigger auto-refresh.

### 3.4 Refusal wire format

Before dispatch: HTTP 503, `Retry-After: <s>`, JSON-RPC error `{code: -32050, message:
"fathom busy", data: {reason, class, level, retry_after_ms, in_flight}}`. The reason is a
sentence: `tree-class slots full (2/2): search, obligations`. Store unavailable (§8.4):
503 `{reason: "store unavailable: operation not permitted", retry_after_ms: 30000}`. Test
caller at the managed daemon: 409 `{reason: "test binary reached the operator daemon"}`.
`-32050`, the 503 envelope and the 409 join the compatibility surface.

Consumers: hooks → silence + breaker (§11, I9); session and subagent primers → the existing
daemon-down line with the reason; agent MCP calls → the named error or a `budget.partial`
result, never an empty result that looks complete; `fathom verify` via the daemon → exit 2
(operational, fail-open per I8); console → the last good projection with truth state
`stale: fathom shedding`; explicit `ingest` → queued/refused with the level, never a second
parallel ingest.

### 3.5 Context and the HTTP server

- `/rpc` ctx derives from `r.Context()` with the class deadline (`servehttp.go`'s
  `context.Background()` for every RPC is deleted). Only `refresh` jobs, `memo` flights
  marked `Keep`, and `ensure()`'s inline ingest run detached.
- **`ensure()` before the refresh queue exists** (waves A–C). Today it calls
  `IngestService(ctx, …)` with the request ctx after setting `seen[service] = head`, and the
  watermark is recorded before extraction. Once the ctx follows the client, a 2 s hook
  disconnect would cancel an inline ingest midway under a watermark that claims HEAD, never
  retried. So, before RT-58 switches the ctx (it `needs:` these): the inline ingest runs
  under `context.WithoutCancel(ctx)` holding one process-wide ingest ticket (wave A,
  RT-149); `seen` is set only after a successful ingest (wave A, RT-151); the watermark
  advances only at the final commit (RT-109, moved to wave B); and `ensure()` is skipped at
  `shed` and above, in safe mode, during warm-up and for a quarantined service (wave B,
  RT-150). Wave D's queue then replaces the inline ingest entirely (RT-99).
- `http.Server{ReadHeaderTimeout: 5s, IdleTimeout: 120s, MaxHeaderBytes: 64 KiB}` replaces
  bare `http.Serve`; per-route write deadlines via `http.ResponseController`: 150 s for
  `/rpc` (the fleet ceiling + margin), none for `/events` SSE.
- Every TCP route requires a loopback `Host` (`127.0.0.1:port`, `localhost:port`,
  `[::1]:port`) and a same-origin `Origin` when present — `requireLocalMutation`'s logic
  generalized — closing DNS rebinding to `/rpc` and the console.
- Every `<-done` wait (the console memos, the hotfix's `unsupportedCall`) honours ctx.
- Store queries use `QueryContext`; a cancelled request stops iterating rows.
- `exec.Command` in request and hook paths becomes `exec.CommandContext` with a timeout.

---

## 4. The request-path rule: cost follows the answer

**Rule (I48).** A request path reads only the files it was asked about, never loads a whole
table to answer a point question, and its cost at 10× fleet scale is at most 1.5× its cost
at 1×. Whole-repository facts come from ingest (§6); whole-tree scans exist only as
budgeted, early-stopping, lower-bound-reporting `corpus.Scan` calls in `tree`/`fleet`
tools.

### 4.1 `internal/corpus`

Sits beside `internal/connector` (I20 unchanged: it imports neither `query` nor `mcp`).

```go
type FileStat struct{ Path string; Size, MtimeNS int64; Ino uint64; Mode fs.FileMode }
type Excluded struct{ Path, Reason string; Size int64 } // oversize | binary | ignored | unreadable

type Reader interface {
    Paths(ctx context.Context) ([]FileStat, Coverage, error)       // from file_stats (§6), not a walk
    ReadFileCapped(ctx context.Context, path string, cap int64) ([]byte, *Excluded, error)
    Scan(ctx context.Context, paths []string, b Budget, fn func(path string, content []byte) (stop bool)) (Coverage, error)
}
type Budget struct{ Bytes int64; Files int; Wall time.Duration; Hits int }
type Coverage struct{ Scanned, Total int; Excluded []Excluded; Stopped string } // "", bytes, time, hits, ctx
func IngestScan(ctx context.Context, root string, fn func(FileStat, []byte) error) error // only internal/fusion, internal/refresh
```

- `ReadFileCapped` stats first; above the cap (default `fusion.MaxExtractSize` = 2 MiB) it
  returns `Excluded{oversize}` without reading. A binary sniff reads the first 8 KiB.
- `Scan` streams one file at a time, releases each buffer, charges the ticket, and stops
  early; callers render `Coverage` as a lower bound.
- Every byte read is charged to the request's meter → `fathom_bytes_read_total{tool}`.

### 4.2 Discovery

- **Wave A (no schema, no git):** the existing walk keeps `skipDir` and adds a default
  ignore list (`.cache`, `target`, `dist`, `build`, `.tools`, `__pycache__`, `.venv`,
  `.gradle`, `.next`, `.turbo`, `coverage`); `[connector] include` re-includes one. App-kit's
  `.cache/` (19,659 fingerprinted files, ~2.3 GiB) and `compute/.tools`/`target/` drop out.
  With RT-69 (stat before read, 2 MiB cap, ctx checked in `Fetch` and `Sources`) this takes
  most of app-kit's 5.3 GiB pass-2 content out before streaming ingest exists.
- **Git worktree (wave C):** `git ls-files -co --exclude-standard -z` through
  `internal/gitro` (read-only git), with `.fathomignore` and `~/.fathom/ignore` layered on
  top — and `skipDir`/`IsSkippedDir` and the default ignore list **still applied to every
  path it returns**. `ls-files` lists committed files, so without that a committed `vendor/`
  (Go) or `testdata/` (fathom's own `internal/connector/testdata/fauxtown`) would enter the
  corpus and change symbol counts, the opposite of the intent. The fixture carries a
  committed `vendor/` and `testdata/`. The default flips only after RT-M11: `ingest
  --dry-run --stats` over every registered service with and without it, and no service
  loses more than 1% of its observations outside gitignored directories.
- **Non-git corpora (ADR-017):** the walk with `skipDir` plus the default list.
- `[connector] include` re-includes a gitignored directory an adopter genuinely indexes;
  `respect_gitignore = false` per service is the kill-criterion fallback.
- Discovery honours ctx every 256 entries; `LocalConnector.Fetch` stats before reading and
  honours ctx.
- Every exclusion is counted and named (`excluded: N gitignored, M oversize, K binary`),
  I25/I38. `fathom ingest --dry-run --stats` (stat only) measures the before/after delta.

### 4.3 Obligations (72% of request allocation)

Wave A lands the schema-free forms, because obligations is the cause that survived the
hotfix (heap-2118: 4.95 GB in use under `ObligationsLayerCoverage` → `Sources`): RT-81 (the
fallback reads only the edited file), RT-143 (layer coverage from the hotfix's
`SourcePaths` — names only — memoized per `(service, watermark, layer digest)` and
single-flighted) and RT-83 (the `loadUnion` memo). Wave C's RT-82 swaps `SourcePaths` for
`file_stats`.

- Layer coverage needs corpus **paths** plus globs: from `file_stats` via SQL, memoized per
  `(service, watermark, layerDigest)` in a `memo` group.
- `semantic.LoadLayerIn`'s `loadUnion` is memoized per `(root, digest of .fathom/layers +
  embedded pack version)` — no new CUE context twice per call.
- `RawFallbackObligations` reads only the edited file (`ReadFileCapped`, 2 MiB); an oversize
  file gets rules-only output and a disclosure; ranking features come from `file_stats` and
  `observations WHERE source_ref = ?` (index `idx_observations_service_source` exists).
- `ObligationsIndexStale` compares the stored stat with a live `os.Stat` and hashes only
  when they differ, under the cap.
- Class becomes `point`. Targets: ≤ 2 MiB allocation per call; p50 ≤ 60 ms (49 ms before
  2026-09-16, 577 ms after). I35's payload ceiling unchanged; an unreadable or oversize
  corpus file makes coverage a named lower bound (I38).

### 4.4 `list_services`, identity and "is X indexed"

- Wave A (RT-144): symbol counts from `SELECT service_id, count(*) FROM observations GROUP
  BY service_id` and languages from `SELECT DISTINCT source_ref` streamed into an extension
  set (no row retained), cached per watermark and single-flighted; unsupported languages stay
  on the hotfix's names-only walk (RT-1). No `service_summary` table is needed, and the
  133.8 GB/62 min symbol load is gone.
- Wave C (RT-79): served from `service_summary` + `service_meta` (§6): one select of ~21 rows.
- `IsIndexed(service)` (wave A; a `service_meta` row with `indexed_at > 0` and a non-zero
  symbol count from the watermark-cached aggregate, so an empty-tree ingest or a purge still
  reads "not indexed" and `fathom verify` keeps its exit-2 fail-open, I8/I9) replaces
  `daemonServiceIndexed` (`verify.go`), the stop-hook and edit-hook claim checks,
  `plans.go`, and `console_plansdata.go`'s probe — yes/no questions that pay the full
  answer today.
- `GET /identity`: names, roots and the indexed flag, cached per store watermark, for
  hooks (§11.3).

### 4.5 Navigation, references, search

- Cross-service callers: one query over `observation_calls` (`WHERE callee_key IN (…)`);
  `crossServiceCallees` resolves each key once through the snapshot's name index.
- `FindSymbol`/`FindCallers` point lookups become `WHERE service_id = ? AND symbol = ?`
  (new index `observations(service_id, symbol)`); the `ORDER BY ingested_at` in
  `queryObservationsRaw` is dropped (sorted in Go on the small result) — no temp B-tree,
  no `SQLITE_FULL` on reads.
- `references`: default scope is the caller's own service when the caller's identity
  resolves (`X-Fathom-Caller` from hooks and the CLI, which know their cwd); `services:
  ["*"]` is `fleet` class (**Breaking**). Agents connect straight to `/rpc/agent` over HTTP
  (`claude mcp add --transport http`) and send no cwd or caller header, so for them no
  identity resolves: a call with no `services` and no identity returns a named `-32602`
  (`references: name the services to search — indexed: fathom, app-kit, …; or pass
  services: ["*"] for the fleet`), never a silent fleet scan and never an empty result
  (`TestReferences_NoIdentityNamesChoices`; migration note in `docs/upgrades/`). Candidates by SQL name lookup; text
  occurrences via `corpus.Scan` with `[references] scan_bytes = 64 MiB, scan_wall = 5 s`,
  early stop at `max`, binaries skipped, `bufio.Scanner` lines (no `strings.Split` of whole
  files); typed edges per service as needed. Partial: `≥ N occurrences (scanned 812/2,236
  files: budget bytes)`.
- `search`: ripgrep via `CommandContext` with `--max-columns=512 --max-columns-preview
  --max-filesize=2M --max-count=<limit> -C min(context,5)`, stdout through a byte-capped
  reader (1 MiB) that kills rg at the cap; `root` must lie inside a registered service root;
  the Go fallback uses `corpus.Scan` (200 hits, not 20,000).
- `serviceref` (routes, HTTP client calls) is extracted at ingest (§6), never per call.
- The remaining whole-tree call sites (audit hazard other-tools-whole-tree-sources:
  `implementations.go`, `safe_delete.go`, `review_tool.go`, `extra_tools.go` spec_coverage
  / traceability / dep_drift / traverse, `discoveries_tool.go`, `source_tools.go`,
  `verify_plan_tool.go` `buildSpecMatrix`, console project index, `report_evidence.go`)
  move per site to `Paths`, `ReadFileCapped`, or `Scan`.
- Producers budget themselves; `budgetedResult` gets a size check before any copy and loses
  the marshal → unmarshal → per-key unmarshal cascade (hazard budget-after-build).

### 4.6 Type-level removal

**Wave A backstop.** Until the type-level removal lands, `(*Client).Sources` takes one of two
process-wide slots (`acquireSourcesSlot`); a caller whose ctx is marked hook-origin never
waits for a slot and gets a named skip (`coverage skipped: whole-tree read in progress`).
This bounds the remaining request-path whole-tree readers (`console_project_index.go`,
`report_evidence.go`, `review.go`, `extra_tools.go`, `discoveries_tool.go`, …) to two at a
time before each is rewritten.

`Sources` is deleted from `mcp.QueryInterface` and `autoRefreshBackend`;
`client.(*Client).Sources` is renamed `SourcesForIngest` (deprecated for external callers —
`pkg/client` is on the compatibility surface, CHANGELOG entry). Query code gets
`Corpus(service) corpus.Reader`. Code that tries to read a whole tree in a handler does not
compile.

**Status (wave C).** Built: `Sources` is gone from `mcp.QueryInterface` and
`autoRefreshBackend` (RT-71); `internal/mcp` handlers stream `ScanSources` under a budget or
read named files (`ReadSourceFiles`). Not yet built: the `SourcesForIngest` rename and the
`Corpus` reader. `(*Client).Sources` keeps its name and still serves `cmd/fathom` readers —
CLI verbs (`report`, `review`, `verify`'s gone evidence, `refactor-plan`, `gen-status-cue`),
the console's project index, the evidence report and `CompileLayer` — each still bounded by
the RT-146 slot. The rename and the "does not compile" guarantee for `cmd/fathom` land with
the lint's `sources` rule (RT-91, RT-137), which makes each remaining handler reader either
move to `ScanSources` or carry an allowlist reason.

### 4.7 `internal/lint/tenancy` — the rule enforced in the gate

A Go test (`TestTenancyRules`, run by `go test ./...` inside `task validate`; no vet tool,
no new gate step) that parses every non-test `.go` file under `cmd/`, `internal/`, `pkg/`
with `go/parser` and resolves imports per file. Outside an allowlist of packages
(`internal/fusion`, `internal/refresh`, `internal/corpus`, the `cmd/fathom` ingest verbs),
it forbids:

Every rule is syntactic — decidable from one file's AST and its imports, with no call-graph
or data-flow analysis — so it is neither noisy nor silently ineffective:

| Rule id | Pattern |
|---|---|
| `whole-read` | a call to `os.ReadFile`, `io.ReadAll`, `filepath.WalkDir`, `filepath.Walk` or `os.ReadDir` in a handler package (`internal/mcp`, `cmd/fathom` outside the ingest verbs) |
| `sources` | a reference to `SourcesForIngest`, `ListAllSymbols` or `callgraph.Build` in a handler package (`callgraph.Build` is allowed only in the `graphstore` group) |
| `exec-noctx` | `exec.Command` (require `CommandContext`) |
| `bg-ctx` | `context.Background()`/`TODO()` in `internal/mcp`, `cmd/fathom/console_*.go`, `servehttp.go` |
| `bare-go` | a `go` statement outside `console.Jobs`, `refresh`, `memo`, `tenancy`, `readlimit` (the read deadline's one goroutine, ADR-092) |
| `pkg-map` | a package-level `map` var in `cmd/fathom` or `internal/mcp` (each needs an allowlist entry naming why it is not a cache, or it moves into `memo`) |
| `raw-serve` | `http.Serve`, `http.ListenAndServe` |
| `test-live-url` | a `:7575` literal in a `_test.go` file |
| `test-env` | in a `_test.go` file, an `exec.Cmd`'s `Env` assigned from a literal or slice that does not start from `os.Environ()` (it would drop `FATHOM_HTTP`/`FATHOM_TEST`) |

Not linted, because a parser cannot decide them: "a cache written from a handler" (replaced
by `pkg-map`), "a whole read on a service root" (replaced by the package-scoped
`whole-read`), and marshal/unmarshal of the same bytes (RT-90's test covers the one known
cascade).

Escape hatch: `//fathom:tenancy-allow <rule> <reason>` on the line. Every use is listed in
`internal/lint/tenancy/allow.txt`; `TestTenancyAllowlistOnlyShrinks` fails when the count rises
above the committed number. Wave C seeds it with today's violations and later waves burn it
down; RT-137 closes it at zero or with each remaining entry justified.

*As built (RT-91, RT-92, RT-137, 2026-09-27).* `internal/lint/tenancy` (`CheckTenancyRules`,
run by `TestTenancyRules` and named as the `tenancy-lint` dependency of `task validate`). Four
refinements, each still decidable from one file:
- *Handler files.* `cmd/fathom` is one package holding the console, `serve-http`, some ninety
  one-shot CLI verbs and the hooks. `whole-read` and `sources` apply to `internal/mcp` and to the
  `cmd/fathom` files that serve HTTP: `console_*.go`, `servehttp*.go`, and any other file that
  names `http.ResponseWriter` or `http.Handler`. A CLI verb or a hook is a process that exits
  after one answer, bounded by the hook deadline (§11.1), and the request-path rule does not
  govern it. The rule as first drafted flagged 195 sites, 170 of them in CLI verbs.
- *Bounded reads.* `io.ReadAll(io.LimitReader(…))` and `io.ReadAll(http.MaxBytesReader(…))` read
  up to a stated ceiling, so they are not whole reads.
- *`test-env`* fires on an `Env` assigned a `[]string` literal, `nil`, or an `append` that does not
  start from `os.Environ()`, and on an `exec.Cmd{Env: …}` literal. A variable is undecidable
  and passes. Map and struct literals are not environments.
- *Excuses.* An excuse sits on the finding's line or in the run of excuse lines directly above
  it (one per rule when a site trips two). An excuse naming no reason, or a rule that does not
  exist, is itself a finding (`allow-noreason`). `internal/lint/tenancy/allow.txt` is generated
  (`FATHOM_TENANCY_ALLOW_UPDATE=1 go test ./internal/lint/tenancy`), one
  `rule<TAB>path<TAB>reason` line per excused site with no line numbers, and the test fails when
  it drifts from the tree. `allowlistCeiling` is the committed count: the test fails above it,
  and below it until the ceiling is lowered in the same change.

The seed on 2026-09-27 was 172 excuses: 60 `exec-noctx` (CLI verbs and benches with no request
context), 35 `pkg-map` (34 read-only lookup tables and the console plan-cache registry, which
is I51's open item), 30 `bare-go`, 25 `bg-ctx` (daemon lifetime contexts and shared flights),
16 `whole-read` (directory listings and small operator files), 4 `sources` (the two snapshot
loaders, a pass-through, and the Learn page's try-it) and the lint's own two fixtures. The same
change fixed what had a context to pass: `review_diff`'s and `verify_plan`'s git calls now use
`CommandContext`, and `read_source`, the integrity plane's worktree read and `search`'s
enclosing-symbol read now go through `corpus.ReadFileCapped`. The 160 `:7575` literals in tests
now name another port, or the managed default symbolically (`hookguard.DefaultManagedURL`).

### 4.8 Cost tests (`internal/mcp/costtest`)

Fixture: the `fauxtown` golden corpus generated at 1× and 10× (same shape, 10× files,
symbols and bytes), plus a 12 MiB file and a binary blob. For each registered tool, one cold
and one warm call at both scales, `GOMAXPROCS=1`, nothing else in flight. Measured:
`bytes_read` from the corpus meter; allocations as a `runtime/metrics
/gc/heap/allocs:bytes` delta.

- `point`: warm allocations ≤ 8 MiB, bytes read ≤ 2 MiB (one capped file).
- `index`: ≤ 64 MiB. `tree`: ≤ 256 MiB and a named partial beyond. `fleet`: ≤ 512 MiB.
- `point`/`index`: allocations at 10× ≤ 1.5 × allocations at 1× (I48 made executable).
- `TestEveryToolHasCostRow` fails when a tool lacks a row.

Stampede tests: 32 concurrent cold callers per memo group and per class → builds == 1,
bytes read == one walk; cancel all callers mid-build → the flight is cancelled and
`runtime.NumGoroutine` returns to baseline within 1 s. They generalize the hotfix's red
test and count bytes, not Discover calls (the DG-18 test's mistake).

*As built (RT-93, RT-94, RT-95, 2026-09-27).* `internal/mcp/costtest`. The fleet is
generated. Each of fauxtown's six services is copied once per replica with 200 generated
functions added to each Go service, and the queried service (`ledger-service`) also carries a
12 MiB text file and a 64 KiB binary. "10×" is ten times the services. The service a
point or index call names stays the same size, because I48 is about the *fleet* growing
around an answer. A fleet that is ten times deeper in one service is a different question,
and `index` answers it by design. The ingest fleet uses `LocalConnector` over a `MemoryStore`.
Each tool is measured behind an observe-mode gate. A fresh client (new store identity, so every
memo key is cold) makes one call, then repeats it warm. `testdata/costrows.json` holds one row
per registered tool, and a row whose call cannot answer on the fixture names why in
`expect_error`. Refinements:
- *Bytes read.* Only `point` states its own byte ceiling (2 MiB). The other classes hold bytes
  read to their allocation ceiling. `ingest` has neither: I50's one slot and in-flight window
  bound it. A binary file reads at most the 8 KiB sniff, not zero.
- *Scale ratio.* A 1× measurement under 256 KiB (`ScaleFloor`) is taken as 256 KiB. Below
  that, map growth and a longer envelope are noise. A whole-fleet load of the generated fleet
  is several MiB at 10×, far above the floor.
- *Stampede.* "One build per key" is checked against what one cold caller starts in each memo
  group. "One walk's bytes" means 32 cold callers read what one cold caller reads, plus 32 ×
  a warm call's reads. Each case is a tool that builds through memo: `find_callers`,
  `obligations`, `symbol_context` and `cross_repo_blast_radius`. The cancel case holds the
  snapshot build open with a gated backend.

The first measurement found one violation. Concurrent cold `obligations` callers each read
the edited file (and the layer guides) before the first caller stored what it derived, because
the client's own memo was not single-flighted (I51's open item). The read-and-remember steps
now run in one flight per key (`Client.flightDerive`), which re-checks the memo inside the
flight.

---

## 5. `internal/memo`: one byte-budgeted, single-flighted registry

```go
type Group[K comparable, V any] struct{ /* … */ }
func NewGroup[K comparable, V any](name string, opts Options) *Group[K, V] // registers globally
type Options struct{ MaxEntries int; WatermarkScoped bool; Priority int }
func (g *Group[K, V]) Get(ctx context.Context, key K, build func(context.Context) (V, int64, error)) (V, error)
func (g *Group[K, V]) GetStale(ctx context.Context, key K, build …) (V, Freshness, error) // stale-while-revalidate
func Trim(reason DropReason, fraction float64) // Shed: LRU-evict to fraction × cache budget
func Drop(reason DropReason)                   // Refuse, Idle, Watermark(service)
func Stats() []GroupStats                      // entries, bytes, hits, misses, flights, cancelled, evictions by reason
```

- Single flight; waiters `select` on `done` and `ctx.Done()`. The build runs under a flight
  context cancelled when the last waiter leaves, unless it is past half its expected cost
  and marked `Keep`.
- Size is the builder's estimate; one global LRU across groups under `caches.fraction ×
  budget` (1 GiB here). Entries for a service are evicted eagerly on
  `refresh.WatermarkBumped(service)`. Empty watermarks are never keys (I21 kept).
- Shed trims, refuse drops. Dropping every cache at shed would make every following request
  rebuild the snapshot and graphs (hundreds of MB), pushing the footprint straight back into
  shed. At shed the registry evicts by LRU down to 50% of the cache budget and admits one
  rebuild flight process-wide while shed (others wait on it or are served stale with
  disclosure); only `refuse` drops everything. `TestShedTrimToHalfSingleRebuildHysteresis`
  drives a shed → rebuild → shed cycle and asserts it settles under the hysteresis.
- Idle: after 30 min without tickets, `Drop(Idle)` then `debug.FreeOSMemory()`.
- **No doomed flights (amended 2026-10-19, O1014).** A `Get` whose context deadline is shorter
  than the last measured build of its (group, service) starts no flight unless the flight
  would be kept (deadline at least half the expected cost and the build's size within the
  limit in force); otherwise it returns `ErrWouldNotFinish` at once, named per I38 and
  counted `declined`, and takes no rebuild token. No deadline, or a nested build, always
  starts. The per-(group, service) duration and size record replaces the `ExpectedCost`
  constant with a measurement, like the gate's `P50Tool`; it holds no derived data and
  serves no reader, so it is not a cache under the table freeze. `Cancelled` splits into
  abandoned (the last waiter left) and refuse-cancelled (a refuse drop ended it).
- I21's clause "result caching of whole tool answers is still absent" stands for MCP tool
  answers: no memo group caches a tool's response. `obsModel` and `operate` cache console
  page projections, which are not tool answers; I51 governs them.
- As built (RT-74, RT-75): keys carry the store's identity too (`Scope{Store, Service,
  Watermark}`, `pkg/client.(*Client).StoreID`), so the MCP tools and the console — one
  client in the daemon — share entries and two stores never do; a backend that names no
  store is never cached. `callgraph.Build`/`BuildBoth`/`BuildResolved` have no caller in
  `internal/mcp` or the console but `memo.GraphFor` (pinned by
  `TestGraphStore_OneGraphPerServiceWatermark`, which also refuses the node-slice helpers
  that build one — `impact.BlastRadius`/`TestGap`, `findings.FileNeighborhood`; the serving
  paths call their graph-taking `…On` forms); batch CLI verbs and analysis packages
  (`impact`, `review`, `certify`) still build their own for one-shot work, and so does
  `review_diff`'s conservation dimension (`conserve.Run`/`Residue` read the store directly
  and build per review) — open. SU-4's
  single-file refresh patches the snapshot and graphs copy-on-write (`memo.PatchPackage`).
  §18 (2026-10-26) measures that patch and the eviction on a watermark move, and designs the
  re-warm that keeps the graph resident across one.
- Groups (migrations): `graphstore` keyed `(service, watermark, kind)` — replaces
  `callgraph.CachedCallGraph`, `projectIndexMemo`'s graph, the console plans graphs;
  `BuildBoth` becomes two keys — so no service's graph is held three times.
  `snapshot` — an immutable per-(service, watermark) symbol set with a name index and a
  callee index, lowercase keys stored once in the index; replaces `ListAllSymbols` loads for
  iteration, the console search's private copy, and `loadNavGraphs`' per-call reload.
  Also: `obsModel`, `operate`, `unsupported`, `layerCoverage`, `packUnion`, project
  activity / wiring / intent / explain / certify / layers.
- `internal/resultcache` (zero importers) is retired.
- If a single app-kit graph exceeds 40% of the cache budget, the graph representation is
  compacted (interned strings, `int32` node ids) before any budget raise.

---

## 6. Ingest-time derived facts

Additive tables (`CREATE … IF NOT EXISTS`), written in the ingest's final transaction:

| Table | Written by | Replaces request-time | Size today |
|---|---|---|---|
| `file_stats(service_id, path, size, mtime_ns, ino, content_hash, lang, excluded)` | pass 1 | `Sources`/`SourcePaths` for paths and languages, obligations corpus selection, the manifest watermark | ~45k rows after gitignore |
| `service_summary(service_id, watermark, symbol_count, source_kinds_json, unsupported_langs_json, file_count, bytes, excluded_counts_json, source)` | end of ingest (with `service_meta`, one transaction) | `ServiceSummaries`' full symbol load, `unsupportedLanguagesCached` | 21 rows |
| `observation_calls(service_id, caller_rowid, callee_key, callee_name)` + `INDEX(callee_key)`, `INDEX(callee_name)`, `INDEX(caller_rowid)`; `observation_calls_state(service_id)` marks a service complete | triggers on `observations` (insert, delete, rename), so every writer keeps it in step | `fleetCallers`, `crossServiceCallees` | ~669k rows, 30–40 MB |
| `service_routes`, `service_http_calls`; `service_refs_state(service_id)` marks a service complete | ingest (serviceref extractor moves here): extracted from the fetched content, written just before the final commit, after every pass that can halt; a per-file refresh replaces its file's rows; read once per watermark (the `service_refs` memo group, dropped on a per-file refresh) | `serviceref.BuildFromStore` per call | small |
| `file_imports(service_id, path, content_hash, imports_json, resolved_json)` | ingest; unchanged hash reuses the row | `fileresolve` re-parsing every JS/TS/Python file twice | per JS/TS/Py file |
| `ingest_state(service_id, state, pid, started_at, target_commit, path)` | refresh | the watermark-before-extraction bug | 21 rows |

Indexes: `observations(service_id, symbol)`. Pragmas at open: `cache_size = -8192`,
`soft_heap_limit = 268435456` (advisory), `hard_heap_limit = 536870912`,
`journal_size_limit = 67108864`, `temp_store` left at file
(sorts removed instead).

Migration: `service_summary` and `observation_calls` are derivable from rows the store
already has, so they are backfilled by SQL at first use, never by a re-ingest: `SELECT
service_id, count(*) … GROUP BY service_id` plus the distinct-extension aggregate for the
summary, `INSERT INTO observation_calls SELECT … FROM observations, json_each(calls)` for
the call index — one service per transaction under the ingest slot, no content reads
(`TestSummaryBackfilledWithoutIngest`). As built (RT-79, RT-160): `list_services` derives a
missing or stale summary itself at first read when the ingest slot is free (a GROUP BY,
the same cost as wave A's aggregate) and names the absence (`symbol_count_error`) when it
is not, never falling back to a symbol load or a walk; the daemon derives every service's
summary and call index once after warm-up; cross-service callers keep today's query for a
service whose call index is not complete (`DerivedState.CallsIndexed`). No 21-service
re-ingest after the deploy. An ingest's final transaction indexes a service the
store's trigger did not see from birth, so a service first ingested after start-up is
never left out. A purge's VACUUM may renumber rowids, so it rebuilds every service's call
index in place (never left empty until a restart), and `CallersOfKeys` re-checks each hit
against the caller's own `calls`. Only
`file_stats` genuinely needs a walk: until a service's first post-upgrade ingest,
consumers of it (RT-82, the stat manifest) answer from `SourcePaths` or name the absence
(I38), never a whole-tree content read.

Watermark ordering (RT-109, wave B — cancellation, the producer governor and quarantine all
need an aborted ingest to leave the old watermark): `ingest_state='in_progress'` is written
first; `recordIngestMeta` moves to the final commit. `ensure` treats `in_progress` with a dead or foreign pid as "re-ingest
needed" (`TestWatermarkNotAdvancedByKilledIngest`): foreign means another process that is no
longer running — a live owner that started no later than the row is a concurrent ingest and
is left alone, a pid reused by a later process is dead — and the re-ingest happens even at a
HEAD this daemon already refreshed to, once per interrupted row. The row carries the corpus
root, so a first ingest killed before any `service_meta` exists is re-ingested from it. An
ingest that stops before its first write (Discover or fetch failure, IT-15 refusal) puts the
previous row back.

New ingests beside a live owner (2026-10-26, GDEV-02). The live-owner rule above also
governs a new ingest by `fathom ingest`, serve-http or serve-mcp. Before it writes its own row, an ingest
whose service has an `in_progress` row owned by another process that the installed probe
reads alive (the pid-reuse-safe check above, cmd/fathom's `ingestOwnerProbe`, installed by
`fathom ingest`, serve-http and serve-mcp through `fusion.InstallIngestOwnerProbe`) is
refused by name (`fusion.ConcurrentIngestError`: service, owner pid, start), before any
read or write; and `ensure` defers a drift beside such a row (`deferred (another process
is ingesting <svc>: pid N since T)`) instead of queueing a second ingest. The queue counts
the refusal as a refusal (no failure, no backoff, no distress), the `ingest` tool answers
it class-scoped in §3.4's format, and `fathom ingest` exits 1 with `outcome: "busy"`. A
library caller with no probe installed is unchanged, and so, for now, are `fathom watch`,
`ingest-diff` and `platform-ingest`, which install none. Known limits: two processes that start
in the same instant can both pass the check before either writes its row (closing it needs
a conditional store write); and a row an ingest left `in_progress` after a write reads the
same as a running ingest while its owner lives, so a long-lived owner (the daemon,
`fathom watch`, a serve-mcp on the same store) refuses a CLI ingest of that service, and
defers another process's drift, until it ingests the service again or restarts. The CLI
names the row, not a certainty; telling the two apart needs a field or a lock, which waits
for RT-M1 (ADR-049 d2).

ADR-017 amendment: a service whose stored watermark is a git SHA never takes the content
manifest path — a git failure is `freshness: unknown`, disclosed. Genuine non-git corpora
use a stat manifest (paths, sizes, mtimes from `file_stats`), capped and cached with a TTL. (As built, RT-110:
`Client.ServiceWatermark` reads a git-SHA service's HEAD with `gitro.Head` only, and
`LocalConnector.Watermark` answers an unreadable HEAD in a git work tree with
`gitro.ErrFreshnessUnknown`. A non-git corpus keeps the portable content manifest an
ingest records, gated by a stat manifest (paths, sizes, mtimes; no reads): the ingest's
`Watermark` recomputes it only when the stats move; over 20,000 files it is
`ErrManifestTooLarge`, remembered for 30 s. The request path never computes it: auto-refresh
asks `Client.ServiceFreshnessProbe` → `LocalConnector.FreshnessProbe`, which walks the stats
at most once per 5 s per root and answers the recorded manifest while they stand, or a
`stat:` drift token that queues a refresh — the ingest then computes the manifest off the
request path. `file_stats` can replace the walk once the storage lane lands it.)

---

## 7. `internal/refresh` and streaming ingest

### 7.1 The queue

`refresh.Request(service, reason, wait bool) Status`, called by `ensure()`, the `ingest`
tool, the post-commit route (`POST /refresh-request`, 202) and `/refresh-file`'s
whole-service case.

- Per-service state: `idle → queued → running (→ dirty) → idle`; a request while running
  sets `dirty` → exactly one follow-up, never a parallel run. Explicit ingests update the
  auto-refresh debounce.
- One global heavy slot (`ingest` class). A second slot is not offered (app-kit measured
  5.6 GiB before streaming).
- Ordering: most recently queried first, then oldest drift; after any start, 60 s wait then
  one service at a time (warm-up). The ordering function is an interface (the decision-port
  option stays free, §vision 8).
- Paused at `shed`, refused at `refuse`, in safe mode and for a quarantined service;
  `store_distress` refuses. (As built, RT-100: pause, safe mode and quarantine apply to
  background requests — auto-refresh, post-commit, `/refresh-file`; an explicit `ingest`
  call is not paused at shed (admission admitted it in its class), passes safe mode
  (which refuses tree and fleet, never ingest — RT-39) and a quarantine (only it lifts
  one). Explicit requests start first and are not held by the post-start wait or the
  stagger. `/refresh-file` has no whole-service case: while the queue holds the
  service it leaves the file to that refresh and says so.)
- The ingest runs under the worker's daemon-lifetime ctx; `wait: true` callers wait under
  their own ctx and never cancel the shared job; drain on shutdown stops at a batch boundary.
- HEAD without a fork: `gitro.Head(root)` reads `.git/HEAD`, `refs/…` or `packed-refs`
  (worktree `gitdir:` handled), cached per root, invalidated by mtime; fallback
  `CommandContext` with a 2 s timeout; timeout = `freshness: unknown`. The fallback's
  answer is cached against the files it was asked about for at most 30 s, so an
  unreadable layout forks once per TTL, not per read; a branch git confirms has no
  commit (`ErrUnbornHead`) is freshness by content manifest, as a non-git corpus.
- Reads answer at once with `staleness{index_stale: true, refreshing|queued: true,
  indexed_commit, head}` (I4).

### 7.2 Streaming, incremental ingest

- **Pass 1, stat gate:** compare `file_stats` with the live `(size, mtime_ns, ino)`; read
  only changed files; unchanged files keep `content_hash`. Full re-hash only with `ingest
  --rehash` or when stats are absent.
- **Pass 2, bounded:** 4 fetch workers feed `{path, content}` through an in-flight byte
  semaphore (`[ingest] inflight_bytes = 64 MiB`); each file is hashed, extracted and written
  in batches of 256 observations per transaction, then released. Files > 2 MiB are never
  read; binaries sniffed on 8 KiB. Peak content memory ≤ 64 MiB regardless of corpus.
- (As built, RT-102/RT-103, `internal/fusion/stream.go`: pass 1 stats through the
  connector's optional `Stater` and reads a file only when its `(size, mtime_ns, ino)`
  moved, its stored fingerprint no longer equals the recorded hash, or the record was
  written under another `ExtractorEpoch` (the `file_stats` row carries the epoch, or an
  epoch bump never reaches unchanged files — O9); a file whose mtime is within 2 s of its
  stat is racily clean and never vouched for by it (git's rule). The prior record is
  the store's `file_stats` (RT-180: serve-http and the CLI ingest call
  `Pipeline.WithStoreStats`, which installs `WithStatSource`), so a restarted daemon or a
  repeat one-shot ingest reads only the files whose stat moved. The final commit writes a
  vouching row with pass 1's own stat, taken before the read, and its hash tagged
  `<epoch>:<flags>:<hash>` (flags `s` for a sniffed file), since `file_stats` has no epoch
  or sniff column under the table freeze; a bare hash (a racily clean file, a row from
  before RT-180) never vouches. A pipeline with no source keeps its own record of its last
  successful ingest of the service. That in-memory record holds at most
  250,000 files across the fleet (least recently ingested service evicted first), is
  forgotten on a remove or rename and dropped at refuse; losing it costs one full read,
  never a wrong answer. Each successful ingest hands its live records
  to `WithStatSink`, when one is installed, at the final commit; no entry point installs
  one, since that commit writes the `file_stats` rows itself. `Config.Rehash` (`ingest --rehash`) reads
  everything. Pass 2 reserves the 2 MiB read cap per read and settles to the bytes read,
  so content held never exceeds the window; results reach the consumer in input order;
  observations are written 256 at a time and a file's fingerprint only after its
  observations. The legacy-anchor rebuild and oversize fingerprints wait for the first
  write, so a wedge that reads nothing still writes nothing. `Report.StatSkipped` and
  `Report.PeakInflightBytes` are the instruments. The window is `Config.InflightBytes`;
  no `[ingest]` config key yet.)
- **Typed/CUE gate:** the typed pass runs only if a `.go`/`go.mod`/`go.sum`/`go.work` file is
  in the changed set since the last successful pass (`typed_pass_state`); it loads only the
  changed packages plus reverse dependencies from the stored import graph. The CUE pass
  likewise on `.cue`, and under the same heavy slot. (As built, RT-104/RT-105: the
  changed set is this ingest's new, changed and deleted paths; `typed_pass_state` is a
  row per pass in the typed-edge fingerprint table under `typed-pass-state:go|cue`,
  removed when a pass starts and written only when it processed every package; the Go
  reconcile never touches another pass's namespaced rows. The narrowed load is deferred,
  RT-D9: implementer candidates come from every loaded package.) Children: `GOFLAGS=-p=2`,
  `GOMAXPROCS=2`, `nice 10` via `SysProcAttr`, `taskpolicy -b` on darwin when present.
- **File-resolve pass:** reuses the pipeline's extractors (`p.exts`) instead of two new
  `TSExtractor`s per language per ingest; `TSExtractor.Close()` exists and is deferred;
  per-module `MemoryLimitPages` (1024 pages = 64 MiB); `file_imports` rows reused for
  unchanged hashes; `MaxExtractSize`, `IsBinary` and the known-fault fingerprint applied;
  faults counted and disclosed (the `_ =` drops at `fileresolve.go` removed). A regression
  test counts wazero modules before and after 3 ingests.
  (As built, RT-107/RT-108: `file_imports(service_id, path, content_hash, imports_json,
  fault)` — no `resolved_json`, since a file's resolution depends on the whole file set;
  a fault is recorded against the bytes' fingerprint so the same bytes are not re-parsed
  and stay disclosed. The pass takes its symbols from the rows this ingest stored
  (`FileImportsStore.SourceObservations`), not a second extraction, and runs only when a
  TS/JS/Python file changed since its last successful pass (`typed-pass-state:file-resolved`).
  The module memory cap is the runtime's `WithMemoryLimitPages(1024)`.)
- `/refresh-file` stats before reading (2 MiB cap) and finds the file's packages with
  `WHERE source_ref = ?`, not `ListAllSymbols`.

---

## 8. launchd posture and lifecycle

### 8.1 Plist schema 2 (`plistBody`)

```xml
<!-- fathom-plist-schema: 2 -->
<key>ProgramArguments</key> … <string>serve-http</string><string>--managed</string> …
<key>RunAtLoad</key><true/>
<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
<key>ThrottleInterval</key><integer>60</integer>
<key>ProcessType</key><string>Background</string>
<key>LowPriorityIO</key><true/>
<key>LowPriorityBackgroundIO</key><true/>
<key>Nice</key><integer>5</integer>
<key>ExitTimeOut</key><integer>20</integer>
```

- Exit 0 = stay down (breaker stop, kill switch, "already served"). Non-zero and signal
  deaths relaunch; `Crashed` is not added (a SIGKILL is already not a successful exit).
- Throttle 60 s: gives hook breakers time to open; costs at most 60 s of fail-open hooks.
- `ProcessType Background`: the class Apple assigns to indexing; inherited by `git`/`go`
  children. On probation (RT-M6); fallback `Standard` + `Nice 5` + children under
  `taskpolicy -b`.
- `HardResourceLimits.ResidentSetSize` is not used (advisory on macOS).
- systemd mapping, documentation only (no unit is generated and no Linux reader beyond RSS
  is built until an adopter exists, RT-D8): `MemoryHigh = budget`, `MemoryMax = exit
  mark`, `Restart=on-failure`, `RestartSec=60`, `StartLimitBurst=5`,
  `StartLimitIntervalSec=3600`, `Nice=5`, `IOSchedulingClass=idle`.

### 8.2 Self-restart

- Adoption exits **75** (was 0). `TestSelfRestartExitCodeMatchesPlistSchema` renders the
  plist and asserts launchd relaunches on 75 under both schema 1 (`KeepAlive true`) and
  schema 2 (`{SuccessfulExit: false}`), and that exit 0 relaunches only under schema 1 — the
  dict is why the adoption code must be non-zero. (Amended in wave A: "non-zero exactly
  when `KeepAlive` is a dict" would have required exit 0 under schema 1. Until RT-13 ships
  the schema-2 renderer the test derives the schema-2 plist from the schema-1 render;
  RT-13 swaps in its own render.)
- Poll stat `(size, mtime, ino)` every 20 s; SHA-256 only when it changes (today: ~4,320
  full hashes of an 89 MB binary per day). A hash failure is logged and retried on the
  next poll; a candidate whose `version` check fails is re-verified after the cooldown.
- Cross-process cooldown: last adoption in `lifecycle.jsonl`; ≥ 5 min between adoptions;
  deploys during the cooldown coalesce. An unreadable ledger is named, and adoption then
  waits until the process itself has run 5 min. No adoption at `refuse` or above. The
  watcher runs only when managed: `--managed`, or launchd's `XPC_SERVICE_NAME` equals an
  installed fathom agent's label. Adoptions are not counted by the breaker.
- Drain before exit (§8.5).

### 8.3 Migrating installed plists: `fathom daemon install --reconcile`

- Doctor and `daemon status` row `daemon_posture`: find the installed plist (the label from
  `XPC_SERVICE_NAME` when under launchd, else `labelInstalled`), parse with
  `encoding/xml`, diff the tenancy keys (KeepAlive shape, ThrottleInterval, ProcessType,
  LowPriorityIO, Nice, ExitTimeOut, `--managed`, schema marker) against schema 2. WARN with
  the exact remedy: `fathom daemon install --reconcile --label <label>` (the resolved label)
  then the reload line.
- `--reconcile` rewrites only the tenancy keys and keeps the label, `ProgramArguments`
  paths, store, call log, `WorkingDirectory` and the environment dict; writes
  a backup `~/.fathom/daemon/<label>/<label>.plist.bak.<ts>` (beside the receipt, never
  in `LaunchAgents`, where launchd could load a same-label v1 job) and a receipt (law 15). A plist fathom did not write needs `--adopt`
  (this machine's hand-written one).
- Order is enforced: `--reconcile` refuses unless the installed binary's `version --json`
  reports `tenancy_contract >= 1` (it exits 75 on adoption). Sequence: `task deploy`,
  confirm, reconcile, reload.
- Reload (`launchctl bootout` + `bootstrap`) is printed, not run, when the caller is an agent
  shell (`CLAUDECODE` or `CODEX_*` set): running it from an agent's Bash tool wedges.
- At start the daemon reads its own plist; schema < 2 is disclosed in `/statusz`,
  `resources` and (once a day) the primer: `posture: v1 (unconditional KeepAlive, no throttle)`.

### 8.4 Startup order, unavailable store, held port

1. Kill switch (`disabled.json`, `paused.json`) — before anything.
2. Breaker evaluation (§2.3).
3. Bind (was after the store open).
4. Store open. On failure, stay up in `waiting-for-store`: `/healthz` and `/statusz` answer
   with the errno; `tools/call` returns 503; reopen with backoff 5 s → 5 min; a
   `store_wait` row (not counted). EPERM on a path that `stat`s is labelled `tcc-wedge`;
   its remedy names the responsible process — the daemon binary
   (`~/.local/libexec/fathom/fathom`), its signing identity from `codesign -dvv`, and the
   Full Disk Access / Removable Volumes grant it needs — never a terminal's bundle id (a
   `tccutil reset … <terminal>` does nothing for a launchd job). An ad-hoc signature
   (`Codesigning ID: a.out`) is named as the likely cause. ENOENT under `/Volumes/` is
   `volume-not-mounted`.
6. Signing: `task deploy` fails loudly (`fathom-dev signing identity missing`) instead of
   `|| true`-installing an ad-hoc binary whose TCC grant is void (RT-147); `fathom daemon
   status` and `resources` report the running binary's signing identity (RT-148).
5. Port held: probe `/statusz`; a managed fathom of the same label → log "already served by
   pid N", exit 0; anything else → exit 75 (counted as `port_held`), `resources` and doctor
   name the holder's pid and command line, `daemon reap` handles a scratch holder.

   A supervised holder only (owner-architect design 2026-10-19, O1363). On 2026-10-19 an
   agent session hand-started `serve-http --managed` with the managed label's store and
   address while the launchd job was down; the reloaded job found the port held by an
   answering managed fathom of its own label, exited 0 as already served, and KeepAlive
   SuccessfulExit=false never relaunched it, so the managed daemon lived on as a session's
   child. A managed start now records `supervised` in its daemon record and its start row
   (darwin: `XPC_SERVICE_NAME` equal to the label; linux: `INVOCATION_ID`; either: init as
   the parent). Exit 0 stays for a holder recorded supervised, or whose record predates the
   field (a mixed-version relaunch never loops); a holder recorded `supervised: false` gets
   exit 75 under `port_held_unsupervised`, which neither the breaker nor RT-M1's day merge
   counts as unclean or as an exit rung, so launchd relaunches every ThrottleInterval and
   takes the port over within a minute of the hand start's exit. An unsupervised managed
   start is not refused (other supervisors exist): it logs one line naming
   `launchctl kickstart -k gui/<uid>/<label>` (linux: `systemctl --user restart <unit>`),
   and the daemon-down text agents read names that command and says not to start
   `serve-http --managed` by hand.

### 8.5 Drain

`signal.Notify(SIGTERM)`: **first** write the `exit{reason: drain}` row (so a SIGKILL that
races the drain still leaves a not-counted exit); stop admitting heavy classes; in parallel,
let `point`/`index` finish and an in-flight ingest reach its next batch boundary, all within
**12 s in total** (under `ExitTimeOut 20`; `ingest_state` stays `in_progress` if it cannot
finish, so the next start resumes); remove the daemon record; **exit 0**. SIGTERM → exit 0
means an Activity Monitor "Quit" or `fathom daemon stop` stays down under schema 2, and
`launchctl kickstart -k` (which restarts the job itself) is unaffected. `task deploy` writes
a `deploy` intent row (pid, new binary hash) before its kickstart, so a kickstart whose
SIGTERM did not reach a drained exit is still not counted (§2.3). `debug.SetCrashOutput(~/.fathom/daemon/<id>/crash.log)` makes
runtime fatals durable.

---

## 9. The kill switch

| Command | Mechanism |
|---|---|
| `fathom daemon stop [--for 2h] [--reason …]` | write `~/.fathom/daemon/disabled.json {by, reason, since, until?, addr}`; find the managed pid from the record, cross-checked by the census (executable path and start time must match — pid reuse guard); SIGTERM, 10 s, SIGKILL; poll until the port is closed and no process remains; print the proof (`pid 75018 gone after 3.1 s; :7575 closed; launchd will not relaunch: disabled.json`) |
| launchd relaunch after a stop | the new process's first action reads `disabled.json` and exits 0 in < 50 ms; launchd stays down |
| `--for <dur>` | while `until` is in the future a fresh process exits 75 (retried every 60 s at < 50 ms, disclosed); after it, normal start |
| `fathom daemon start` | remove `disabled.json`; write an `operator_reset` row (breaker window reset); `launchctl kickstart gui/$UID/<label>` — printed instead in an agent shell |
| `fathom daemon pause` / `resume` | `paused.json`: the daemon stays up in safe mode, picked up on the next 2 s tick |
| no binary available | `touch ~/.fathom/daemon/disabled.json` and kill the process; an empty file reads "disabled, reason unknown" |

Hooks `stat` both files before any RPC and return silently in < 5 ms when disabled.

**Under an installed schema-1 plist** (`KeepAlive true`, until the operator runs RT-28's
reconcile) exit 0 does not stay down: launchd relaunches every 10 s. `stop` and the breaker
read the installed plist's schema and say so instead of claiming otherwise: `launchd will
relaunch every 10 s and each start exits in < 50 ms; to stop fully, run from your terminal:
launchctl bootout gui/$UID/<label>` followed by the `--reconcile` line. Under v1 the
kill-switch check writes no lifecycle row, so ~360 starts an hour do not flood the ledger
(`TestStopUnderV1PlistNamesRelaunchAndBootout`).

`disabled.json` and `paused.json` govern only the managed daemon (§2.3).

---

## 10. Scratch daemons and tests

### 10.1 Managed vs unmanaged

Managed: started with `--managed` (plist schema 2), or `XPC_SERVICE_NAME` equals a fathom
label, or systemd `INVOCATION_ID` with `[daemon].managed = true`. Everything else is
unmanaged:

| Default | Behaviour |
|---|---|
| `--exit-with-parent` | kqueue `EVFILT_PROC NOTE_EXIT` on the startup ppid (x/sys/unix); fallback: poll `getppid() == 1` every 5 s. Survives SIGKILL of the parent, traps and `Setpgid` notwithstanding |
| `--idle-exit 20m` | no requests and no `/events` subscribers |
| `--ttl 8h` | hard stop |
| unlinked check | every 60 s, `fstat` of the executable and store; `nlink == 0` → exit (frees the deleted files it holds) |
| `--auto-refresh=false`, no self-restart watcher, no scavenger tick, feeders lazy | a scratch daemon never re-ingests real repos |
| operator state refused | `--store`/`--call-log` resolving to the managed daemon's paths (from its record or installed plist, under `HOME` and the account's own home, since a swapped `HOME` holds neither) is refused without `--allow-operator-state`; an unreadable managed record refuses too (I38) |
| `[tenancy.unmanaged] budget 512 MiB` | a leaked scratch daemon cannot become a second 5 GiB ingest engine |

Every exit logs its reason (`parent 4121 exited`, `idle 20m`, `ttl`, `store unlinked`).

### 10.2 Registry and census

`DaemonRecord` schema 2 lives at `~/.fathom/daemon/<id>/record.json` beside the ledger and
ring (the legacy `~/.fathom/daemons/` is read for one release, then pruned) and adds
`managed`, `ppid`, `exe` + inode, `cmdline_sha`, `idle_exit`,
`ttl`, `heartbeat_at` (every 60 s), `state_root`; removed on clean exit and, for an unmanaged
daemon, on SIGTERM/SIGINT/SIGHUP. A daemon recording itself prunes scratch records
(`addr-<port>-<pid>`) whose pid is gone, and a lookup for an address reads only the managed
label's directory and `addr-<port>-*` (RT-175). The managed daemon
prunes records whose pid is dead or reused hourly (metadata, not evidence).

`fathom daemon ps`: records joined with a live census (`ps -axo pid,ppid,etime,rss,command`
filtered to `serve-http` of any fathom executable, including those with no record). Columns:
pid, addr, managed, age, footprint, idle, parent alive, unlinked files, record state.
Verdicts: `ok`, `orphaned`, `idle`, `unlinked`, `no-record`, `stale-record`.

`fathom daemon reap [--apply]`: dry-run by default; kills only unmanaged daemons whose
verdict is not `ok` (SIGTERM, 5 s, SIGKILL); never the managed label; prunes stale
records. Doctor `scratch_daemons` WARNs on any orphan or an unmanaged daemon idle > 1 h.

### 10.3 Scripts and bench

`scripts/context-bench.sh`, `scripts/stranger-check.sh` and `internal/scenariobench`
rely on the default parent-death watch (scenariobench keeps `Setpgid`). `stranger-check`
moves to `mktemp -d` and removes it in its trap (the shared-dir race; 227 MB left behind).
`TestUnmanagedServeHTTPExitsWhenParentKilled` starts a parent, runs serve-http, SIGKILLs
the parent, asserts exit within 10 s.

### 10.4 Tests never reach the operator

- `internal/testisolate.Main(m)`: sets `FATHOM_HTTP=http://127.0.0.1:1` and `FATHOM_TEST=1`, temp dirs for
  `XDG_STATE_HOME`, `HOME`, `FATHOM_THREADS` and the hook caches, and unsets an inherited
  `FATHOM_STATE_DIR` and `FATHOM_CALL_LOG` (both then resolve per repository under the
  isolated `XDG_STATE_HOME`; pinning one path folded every repository's state and every
  service's log into one); **exits 2** if it cannot (today a failed `MkdirTemp` silently
  keeps the real HOME).
- Backstop: `defaultFathomURL()` and `custodian.DefaultDaemonURL()` return
  `http://127.0.0.1:1` when `testing.Testing()` or `FATHOM_TEST=1` and `FATHOM_HTTP` is
  unset. `testing.Testing()` is false in a child process, so a test that execs the built
  `fathom` binary is covered by the env var it inherits; a test that builds `cmd.Env` by hand
  without `os.Environ()` is caught by the lint's `test-env` rule (§4.7).
- Every client sends `X-Fathom-Caller: pid=…;ppid=…;origin=…;session=…;test=0|1`, with
  `test=1` derived from `FATHOM_TEST=1` as well as `testing.Testing()`; the
  managed daemon answers `test=1` with 409 and counts `fathom_test_callers_rejected_total`;
  unmanaged daemons accept tests.
- `TestEveryPackageWithDaemonDefaultsIsIsolated` walks the import graph and fails for any
  package that reaches those resolvers without `testisolate.Main`.

---

## 11. Hooks

### 11.1 One deadline per invocation (`internal/hookguard`)

`deadline = start + descriptor.TimeoutSec − max(1 s, 20%)` from
`internal/harness/descriptors.go` (Claude Code 5 s hooks → 4 s; 10 s hooks → 8 s; Codex
SessionEnd 3 s → 2 s). Every RPC derives from it and sends `X-Fathom-Deadline` (ms
remaining). `fetchServices`' fresh 4 s retry client is replaced by a retry only on
`ECONNREFUSED`/`ECONNRESET` and only within the deadline — never after a timeout.
`TestNoHookRPCOutlivesItsDescriptorBudget`: every descriptor against a hanging server,
every hung RPC abandoned within its budget (wall clock, from that RPC's start), and the hook's
CPU time (its own plus its reaped git children's) plus its wall time waiting on RPCs ≤ deadline
+ 250 ms of local work (inside the max(1 s, 20%) margin before the harness kill). The whole-hook
bound is CPU, not wall: under load a fork is slow to start, not costly, and that wait is
neither a hung daemon nor a spinning hook (codex `session-end-hook`, all local work, took 701 ms
against a 200 ms scaled budget at load 12 on 10 cores). Wall time still backstops it at the
descriptor's whole `TimeoutSec`, the harness kill. `session-end-hook`'s four independent git
reads run together and are skipped outright once the deadline is spent. The deadline bounds
RPCs; past it a hook also skips the local work that only feeds a refused RPC (the identity
lookup's git read) and its optional local work — `session-hook`'s outbox sync and continuity brief (replaced by a note
naming `fathom prime`), `doctor --brief`'s remaining checks (counted in one `hook_deadline`
row the brief always shows) — so a hook stuck on a hung daemon exits at its budget even at
background priority on a loaded machine. Bounding local work before the deadline on large
repos is §11.3's.

The header's value is the shorter of the hook's remaining deadline and the RPC's own context
deadline (amended 2026-10-19), so the daemon sizes its partial to the caller's cap (the stop
hook's 5 s verify_plan, the pre-edit hook's 500 ms blast_radius), not the hook's remainder.

**Decision models (2026-10-19 amendment).** None applies. Each rule is integer arithmetic on
the 2 s sampler tick or the request path, cheaper than any port call, and the port is closed
at refuse. The deterministic fallback is the rule itself; the opt-outs are `[tenancy.host]
allowance = 0` and `FATHOM_TENANCY_BUDGET`; the measurements are RT-M13 (read by RT-189) and
RT-M14.

### 11.2 Shared breaker

`$HOOK_CACHE/daemon-health-<sha8(baseURL)>.json` `{state, until, failures, last_error}`,
written by rename.

- Opens on 2 failures (timeout, 5xx or refused) within 10 s — one timeout alone would blank
  obligations for every session for 5 s: backoff 5 s, 10 s, 20 s … 300 s.
- On 503 with `Retry-After`: `until` = Retry-After (≤ 60 s); busy is not a failure.
- Half-open: one hook holds a non-blocking `flock` lease (the kernel drops it when its holder
  dies, so there is no stale lease to break) and probes `GET /healthz` (300 ms); every other
  hook fails open at once. A good probe closes the breaker but keeps the backoff ladder
  (`/healthz` can answer while real RPCs hang); only a real RPC success resets it.
- Every read-modify-write of the file holds a short `flock`, so concurrent failures all
  count; a success from an RPC sent before the latest open does not close it.
- A caller's own `http.Client.Timeout` counts as a failure (the timeout, not the caller,
  ended it); only a cancellation before any deadline does not.
- While open: serve the identity cache stale where possible; otherwise silent (I9, P18);
  beats record `breaker_open` and `busy`.
- `TestHookBreakerSingleProber`: 32 concurrent hook processes, exactly one probe.

### 11.3 Less fan-out

- Every identity lookup (`subagentPrimer`, `worktreeAdvice`/`indexedServiceFor`,
  `cwdChangedPrimer`, the SessionStart stamp and primer, post-commit) goes through the
  cached resolver (`resolveIndexedCandidateCached`, `lookupIdentityCached`: an in-process
  memo plus the on-disk ident cache), backed by `GET /identity`; SessionStart makes one
  lookup, and reads `list_services` only when nothing matched (to name the indexed
  services). Doctor's rows that need the registry's payload rather than one directory's
  identity (`doctor_languages`' unsupported-language breakdown, the indexed-service list,
  the `fathom` service's path) keep `list_services`; they run outside hooks.
- `SubagentStart` reuses the parent session's SessionStart resolution from the session
  stamp (zero RPCs).
- `gitToplevel` memoized in-process and cached per cwd (keyed by cwd and the device and
  inode of the `.git` nearest the cwd, 10 min TTL; not `.git`'s mtime, which every index
  refresh moves, so a key on it would miss on nearly every call).
- Observe-only paths (the Read|Grep|Glob observer; post-bash with no write targets) exit
  before any git or daemon work, and are registered non-blocking (async) in the hook
  template where the harness supports it, so an agent's tool call never waits on them
  (RT-169).
- The Stop hook reads the transcript from a per-session offset stamp, not up to 16 MB each
  turn.
- `custodian.walkAgentConfigFiles`: depth 6, 20,000 entries, a deadline 2 s under the hook
  timeout; a non-git root is refused and named; FileChanged audits debounced across sessions
  with a lease keyed on `sha(root, file, mtime)`.

Targets (from `hooks.jsonl`): no-op paths p50 ≤ 30 ms; breaker-open fail-open p50 ≤ 15 ms;
post-bash p99 ≤ 4.0 s (5,017 ms max today). Doctor `hook_budget`: p99 vs deadline per
channel, breaker-open minutes, edits served while the breaker was open (the guard feature
degrades silently then, so it is counted), harness kills (an invocation whose `seen` beat's id, `hook_inv`, never reaches
`hook-latency.jsonl`: it began and never finished — a silent exit after `seen` still finishes). The beat figures read the beats back to the window's start across `hooks.jsonl` and
`hooks.jsonl.1` (at most 32 MiB of them); when those end first, the row names the span they cover
instead of "/24h".

---

## 12. Disk

### 12.1 `fathom gc` (dry-run default; `--apply`)

| Class | Policy | Managed daemon runs it daily at low priority? |
|---|---|---|
| call log | rotate at 64 MiB: rollup, gzip, archive (never deleted) up to 1 GiB, then report. The daemon's writer only renames (live → `.1`, old `.1` → `.<ts>.pending`); roll-up + gzip run in a background pass off the request path, under `<log>.archive.lock`, which `gc --apply` shares; a failed rotation retries after a minute, never per row. `gc` never renames a live log a daemon holds; it archives pending generations | rotate: on the writer; roll-up + gzip: yes, in the background; delete: never |
| verify / session / intent ledgers, `decisions.jsonl` | report at 32 MiB, keep all (I33 needs history); rotation waits until their readers read archived generations — rotating now would hide history from them (RT-125) | no; reported |
| `session-stamps` | delete after 30 days | yes |
| `~/.fathom/daemon/<id>/record.json` (and legacy `~/.fathom/daemons`) with a dead pid | delete | yes |
| `$TMPDIR` `fathom-edit-set`, `fathom-*-test-*`, `fathom-stranger-check`; entries of the hook caches `fathom-filechanged`, `fathom-toplevel-cache`, `fathom-ident-cache`, `fathom-guard-stamps`, `fathom-bash-doubt` | delete after 1 day | yes |
| `workspace/artifacts/scenariobench/worktrees` | keep last 5 runs or 14 days; `.pin` exempts | no; reported |
| `workspace/tmp/fathom-bin-*` | keep last 3 | no; reported |
| `~/.fathom/daemon/<id>/diag` | 10 captures / 200 MiB | yes |

The daily run (RT-181) is the managed daemon applying `runGC` over the home and `$TMPDIR` only — the rows marked yes — once a day, never in its first 10 minutes, never while work is in flight or the ladder is above normal; each run writes one line to the serve-http log.

Console tails read the rotated generation; every usage reader (`classifyCallLogRead` and the discoveries pointer rows) reads every generation — archives, pending, `.1`, live — so a rotation hides no history (I38). A pending generation whose archive already exists (a kill between the archive's rename and the pending file's removal) is read once, as its archive. A windowed reader (`discoveries --since`, `metrics traffic --since`) never opens a generation wholly older than its window: a generation is named for the moment it left `.1`, so every row in it is older than its name. An all-history reader (the console's totals, `instrument --adoption`) still reads every generation per render, as it read the one unbounded live log before rotation; bounding it (serving archived generations from their rollups) waits until a console render over the archives is measured slow (Revisit when: an Operate or Overview render over the call log exceeds 1 s on the operator's machine). Doctor `disk_retention`: reclaimable bytes by
class, the largest classes, internal-disk free. Targets: `workspace/` ≤ 3 GiB after `gc
--apply` (10 GB today); `~/.fathom` ≤ 500 MB.

### 12.2 Stdio logs and WAL

- Rotation moves off the scavenger tick onto its own 60 s ticker (`FATHOM_SCAVENGE=off` no
  longer disables it); the copy streams with `io.Copy`; above 256 MiB it truncates without
  copying and writes one line naming the discarded bytes.
- `journal_size_limit` 64 MiB; `wal_checkpoint(TRUNCATE)` after 5 idle minutes, at most
  hourly; `VACUUM` only via `fathom gc --apply --vacuum`, deferred (RT-D10) until a store is measured
  at more than 1.5x its live pages.

### 12.3 Gates on a shared machine

- A machine-wide lease `flock ~/.fathom/locks/gate.lock` queues concurrent `task
  validate`/pre-push runs (`waiting for gate lease held by pid N (repo X)`).
- Gate runs use `nice -n 10` and `go test -p 4`. (First shipped as `taskpolicy -b` on macOS;
  background QoS ran every package ~3x slower — `cmd/fathom` 441 s against 168 s niced —
  and timed the gate out, so it is opt-in via `FATHOM_GATE_NICE=background`.)
- On a busy host, set `FATHOM_TEST_SERIAL_LANES=1` for a local gate. The four
  `cmd/fathom` shards finish before the four `cmd/fathom-lang` shards, as usual.
  The package run starts after both sets finish. A failed set still fails the
  gate and leaves the other results visible. By default the packages run
  alongside the CLI tests. Neither schedule limits subcommands inside a test.
- The post-commit relink runs in the background, niced; the post-commit ingest becomes
  `POST /refresh-request` (202, coalesced), refused at refuse and in safe mode.
- The post-commit hook's failure message says what happened (`daemon refresh failed: …;
  nothing was ingested; run fathom ingest <svc> when the daemon is back`). Today it announces
  "falling back to a store-direct ingest" and returns without running one
  (`postcommithook.go:119`) — a false claim during exactly the incidents it reports (wave A,
  RT-170).
- The gate lease is proven by `scripts/gate-lease_test.sh`, run by `task scripts-check`: two
  concurrent holders of the lease around a stub command must serialize.

### 12.4 Disk writes

The audit's macOS resource report showed 8.6 GB dirtied in 1,395 s against a ~99 KB/s
limit. Contract: ≤ 2 GiB/day written by the managed daemon outside explicit ingest. The
sampler reads cumulative bytes written (`proc_pid_rusage`'s `ri_diskio_byteswritten`, self
and children — rusage has no children's disk-I/O field, so each live child is read per sample
and `ChildWriteTracker` keeps a monotonic floor: a child's writes after the last sample that
saw it are missed); the ring keeps it per minute (in memory until RT-47 persists it, so the
window since start is exported and named, never called 24 h); `resources` and doctor's
`disk_writes` row (beside §12.1's `disk_retention`, which reports reclaimable bytes) judge the
day against the budget (`DiskWriteVerdict`); `fathom_bytes_written_total` carries it by
subsystem — `self` and `children`, since rusage cannot attribute bytes to the call log, the
WAL or ingest. RT-M12 reads seven days. A breach is disclosed, not enforced: the
writers are the call log, the WAL and ingest, each bounded by its own mechanism.

---

## 13. Visibility

### 13.1 The resource ring

`~/.fathom/daemon/<id>/resources.ring`: fixed-size records (1 per minute × 24 h, ~160 B
each, ~230 KB), written in place and on every ladder transition: footprint,
total−released, live heap, GC CPU fraction, in-flight by class, oldest in-flight with its
tool, level and mode, pressure, swap, disk free, rejected and abandoned counts. Readers
(doctor, `resources`, the primer) need no daemon.

### 13.2 `fathom resources [--json] [--since 24h]`

Exit 0 within budget; 1 over budget, crash-looping, breaker-stopped or scratch daemons
leaked; 2 files unreadable.

```
fathom resources — <label> (managed, plist schema 2, signed fathom-dev)
state      normal · budget 4.0 GiB (auto: RAM 32 GiB / 8) · exit mark 8.0 GiB
footprint  1.2 GiB now (+0.1 children) · 24h max 3.4 GiB (09-26 21:14, shed) · ▁▁▂▅▃▁
lifecycle  up 3h12m · 2 starts/24h · 0 unclean · breaker closed · 0 quarantined
host       pressure normal · swap 3.1/22.0 GiB · internal disk 41 GiB free
in-flight  point 3 · index 1 · tree 0/2 · fleet 0/1 · ingest idle · refused 24h: 17 (tree 14)
hooks      post-edit p99 1.9s/4.0s · breaker open 0 min/24h
scratch    0 unmanaged daemons
disk       ~/.fathom 212 MB · workspace 2.8 GiB (reclaimable 0.4) · call log 23 MB · written 0.3/2.0 GiB today
diag       last capture 09-26 21:14 refuse → ~/.fathom/daemon/…/diag/…
```

Every fact names its instrument (P22). Daemon unreachable: the report says so and shows
the ring's last sample with its age, never nothing (I38).

### 13.3 Surfaces

- **Doctor:** `daemon_footprint` rewritten to judge `phys_footprint` from the ring against
  the budget and never SKIP for an unreachable daemon; new rows `daemon_lifecycle`,
  `daemon_posture`, `scratch_daemons`, `host_pressure`, `hook_budget`, `disk_retention`,
  `tenancy_scope`. The remedy "restart the daemon" is gone; remedies name the level, class
  and top tool, and `fathom resources`.
- **Primer attention line** (≤ 160 B inside I12's 3,200 B cap, cut named): only when not
  normal — `fathom: safe mode since 21:07 (3 over-budget exits/30m; top: obligations) —
  fathom resources` or `fathom stopped by breaker 21:20 — operator: fathom daemon start`.
- **`/statusz`:** a `tenancy` block with the same projection (level and since, footprint vs
  budget, in-flight by class with tool and origin, refusals in 5 min, mode, last diag).
- **`/metrics`:** `fathom_tenancy_level`, `fathom_budget_bytes`, `fathom_host_pressure_level`,
  `fathom_swap_used_bytes`, `fathom_volume_free_bytes{vol}`, `fathom_inflight{class,origin}`,
  `fathom_oldest_inflight_seconds{class}`, `fathom_queue{class}`,
  `fathom_rejected_total{class,reason,origin}`, `fathom_abandoned_total{tool,cause}`,
  `fathom_bytes_read_total{tool}`, `fathom_bytes_written_total{subsystem}`,
  `fathom_cache_bytes{group}`, `fathom_lifecycle_starts_total{reason}`,
  `fathom_memory_released_bytes`, `fathom_gc_cpu_fraction`, `fathom_sqlite_memory_used_bytes`,
  `fathom_test_callers_rejected_total`, `fathom_children_footprint_bytes`,
  `fathom_quarantined_services`. `HeapSys` stays only as a labelled virtual-size gauge.
- **Scavenger line:** logs total−released and phys_footprint before and after.
- **Call log:** per row `class`, `queued_ms`, `bytes_read`, `outcome ∈ {ok, partial,
  refused, abandoned}`, caller identity; `schema_version` bump (I32).

### 13.4 Automatic diagnostic capture

Triggers: first crossing of each power of two (1, 2, 4, 8 GiB) per process; entry to
`refuse`; `exit`; pressure critical. Written to `~/.fathom/daemon/<id>/diag/<ts>-<trigger>/`:
`heap.pb.gz`, `goroutine.txt` (labelled by `pprof.Do(tool, origin)` in the dispatch
wrapper), `inflight.json`, `trace.out` from `trace.FlightRecorder` (started at `shed`, 8 MiB
window), `metrics.txt` (including `fathom_gc_cpu_fraction`, which RT-M7 reads for refuse
windows). The exit rung writes only the heap profile and `inflight.json`, within 1 s. Rate: ≤ 1 per 10 min per trigger kind (footprint crossing, refuse, pressure; the exit rung is never limited) — one global limit would let a 1 GiB crossing suppress the refuse capture a minute later, the one that matters (RT-122). A footprint crossing the limit suppressed is deferred, not spent: when the window reopens with the footprint still over a higher power, that capture is taken then, so a fast climb keeps its most informative heap; retention 10 captures / 200 MiB. Logged at
info with the path; the latest shows in doctor and `resources`.

### 13.5 pprof and diagnostics (the socket deferred)

pprof and `/debug/inflight` stay on the TCP mux behind the loopback `Host` check (§3.5)
and a loopback peer address (the client chooses `Host`; a hosted daemon drops the Host guard),
with `seconds` capped at 30 and one profile at a time; `/metrics` stays where it is. A
private unix socket (`diag.sock`, its own goroutine budget, outside admission) would be a
new breaking surface whose only argument is reachability under saturation, which the Host
check plus admission may already give. It is deferred (RT-D7) until RT-M3 records `/metrics`
unreachable under load.

---

## 14. Console

- Logs: incremental tail readers keep windowed aggregates (per-day and per-tool counts,
  latency sketches) over the maximum window any page shows (35 days), extending the
  `LedgerTail` pattern; the call-log tail keeps aggregates plus a 35-day ring (no row per
  line forever); nothing `os.ReadFile`s `hooks.jsonl`.
- Session pages: a per-session offset index (LRU of 64 sessions) into `hooks.jsonl` and its
  rotated generation; the legacy `/observatory/session` JSON route uses the same index.
- `cachedObservatoryModel` becomes a `memo.GetStale` group: serves the last model and
  rebuilds in one flight outside the global mutex.
- No loopback self-calls: `fetchCompileStates` calls `buildStatuszReport`; `surfaceSchemaTax`
  reads the in-process registry; `fleetFreshness` uses `gitro.Head` and one in-process
  statusz; the plans portfolio calls the verify-plan handler in process under a deadline
  and does not re-queue a key whose verification is running; `/learn/ask` goes through
  admission with `origin=console`.
- `console.Jobs`: 2 workers, a queue of 32, single flight per key, a superseded queued key
  is dropped; serves plans, conserve and the project index (replacing `go
  computeRefactorReport` and the wipe-at-64 map); git via `CommandContext` with 10 s;
  conserve refuses diffs above `conserve_max_files` with a named truncation.
- Feeders start on the first `/events` subscriber and stop at zero; the store poll reads only
  compile runs newer than a cursor.
- **Operate → Tenancy panel:** renders `fathom resources --json` (ADR-045: every panel renders
  a verb; JSON parity test), app-kit role utilities only, CSS via `task ui:css`
  (`cmd/fathom/AGENTS.md`): a 24 h footprint sparkline with budget, refuse and exit marks;
  the ladder timeline; lifecycle events; in-flight by class; the scratch census; disk
  classes; per-tool per-hour p95 (the resources report carries no call-log latency, so
  this one is the adjoining panel over its own verb, `fathom metrics traffic --by
  tool-hour --since 24h --json`, read from the call-log tail's ring).

---

## 15. Proof

### 15.1 In the gate (`task validate`, `-race`)

- `internal/tenancy`: ladder transitions and hysteresis (table, fake sampler and clock);
  breaker safe-mode and stop; budget resolution per RAM class (8/16/32/64 GiB);
  gate priority (a hook never waits behind console work), zero-wait try-acquire < 1 ms,
  waiters released on ctx cancel, `observe` never refuses but logs.
- `TestEveryToolDeclaresCostClass`, `TestEveryToolHasCostRow`, the cost tests (§4.8), the
  stampede tests, `TestTenancyRules`, `TestTenancyAllowlistOnlyShrinks`.
- `TestClientDisconnectCancelsReadWork` (ctx done within 100 ms; abandoned counter +1);
  `TestIngestSurvivesDisconnectAndCoalesces` (two requests → one run + ≤ 1 follow-up);
  `TestWatermarkNotAdvancedByKilledIngest`; `TestDocOnlyChangeRunsNoTypedPass`;
  `TestIngestPeakContentWithinInflightBytes`; `TestWazeroModulesStableAcrossIngests`.
- `TestAdmissionReturnsNamed503WithRetryAfter`; `TestDiskFullIsDistressNeverZero`;
  `TestRefusalIsNamedNeverEmpty`.
- `TestPlistV2RoundTripAndReconcileKeepsOperatorKeys` (fixture shaped like this machine's
  hand-written plist); `TestSelfRestartExitCodeMatchesPlistSchema`;
  `TestDisabledFileCheckedBeforeStoreOpen` (store stub panics on open);
  `TestStopKillsDaemonIgnoringSIGTERM`; `TestStopProofRequiresPortClosed`;
  `TestTimedPauseExits75UntilExpiry`; `TestEmptyDisabledFileDisables`.
- `TestUnmanagedServeHTTPExitsWhenParentKilled`; `TestEveryPackageWithDaemonDefaultsIsIsolated`;
  `TestTestCallerRefusedByManagedDaemon`.
- `TestNoHookRPCOutlivesItsDescriptorBudget`; `TestHookBreakerSingleProber`.
- Review additions: `TestCostClassMatchesMeasuredCost`, `TestProducerHaltsWithinOneFile`,
  `TestLadder_SwapFractionAloneNeverSheds`, `TestLadder_LateSampleEscalatesAndSamplerZeroAlloc`,
  `TestExitMarkHaltsIngestBeforeExiting`, `TestIngestInFlightAtOverBudgetExitQuarantines`,
  `TestEnsureIngestSurvivesRequestCancelAndSerializes`, `TestEnsureSeenOnlyAfterSuccess`,
  `TestDeployKickstartNotCountedByBreaker`, `TestStopUnderV1PlistNamesRelaunchAndBootout`,
  `TestReferences_NoIdentityNamesChoices`, `TestSummaryBackfilledWithoutIngest`,
  `TestShedTrimToHalfSingleRebuildHysteresis`, `TestDiscover_HonoursGitignoreAndKeepsSkipDir`,
  `TestCallerHeaderTestFlagFromEnv`, `TestTCCWedgeRemedyNamesDaemonBinary`.
- `TestResourcesRendersFromRingWhenDaemonDown`; `TestGCDryRunDeletesNothing`;
  `TestStdioRotationStreamsAndHardCaps`; `TestBudgetConfigUserScopeOnly`; CUE pairs.

### 15.2 The stress harness: `scripts/tenancy-stress.sh` (committed, not in the gate)

Runnable by anyone, heavy, run only on a quiet machine with the operator's go-ahead.

- Builds the binary under test into `workspace/tmp/`, copies the fleet store (sqlite3
  `.backup`) into a `mktemp -d` under `workspace/tmp/` on the external volume (never the
  91%-full internal disk), starts an **unmanaged** daemon on a free port as the harness's
  own child with `--exit-with-parent` (serve-http has no `--parent-pid`; its parent is the
  harness), a scratch `HOME` under the run dir, and
  `--lifecycle-id tenancy-stress-<run>` (so the breaker sees every simulated relaunch in one
  ledger; the default unmanaged id `addr-<port>-<pid>` would start a fresh ledger each time),
  `[tenancy] budget` forced to 1 GiB and `exit_enabled = true` (so the ladder is exercised
  without endangering the host), and an app-kit-shaped fixture corpus (generated under
  `workspace/tmp/`: 40k files, 5 GiB including a gitignored cache dir and 400 files over
  2 MiB). It refuses to start when the port, store or call log resolve to the managed
  daemon's, or the fixture dir is on the internal disk; `--self-check` exercises those
  refusals and is run by `scripts/tenancy-stress_test.sh` in `task scripts-check`.
- Every run needs the operator's explicit go-ahead (`--i-have-the-operators-go-ahead`),
  on a quiet machine.
- Load mix (the 2026-09-26 shape at 2× the 2026-09-24 peak rate, ~1,560 calls/min):
  32 concurrent cold `list_services`, 16 concurrent `obligations` on the fixture, 4
  `references` with `services: ["*"]`, one ingest, plus the recorded call-log mix.
- Then five SIGKILL/relaunch cycles (relaunch simulated by the harness with a 60 s
  throttle).
- Samples `/metrics` over TCP every 1 s and records each sample's reachability (the RT-D7
  trigger); writes a reading to
  `docs/bench/readings/tenancy-stress-<date>.md` with the plain-language verdict first.
- **Pass (the wave-B binary — seatbelt without brakes; the literal pre-fix binary has no
  ladder):** max footprint ≤ exit mark + 1 GiB, measured; a diag capture exists; safe mode by
  the 3rd start; breaker stop by the 5th; `fathom resources` exits 1 and names
  `list_services`/`obligations`.
- **Pass (the post-wave-D binary):** no exit rung; max footprint ≤ budget; hook-origin p99 ≤ 2 s;
  refusals only in `tree`/`fleet`; after a SIGKILL, no ingest in the first 60 s and one
  service at a time.

### 15.3 Field measurements

RT-M0..RT-M9 in vision 36 §6, read from the ring, lifecycle ledger, call log and
`hooks.jsonl` over 7 days on the operator's machine. The ring holds 24 h, so RT-M1 is read
from the per-UTC-day summaries beside it (`resources.days`, RT-184): `fathom resources
--days 8 --json`, its `verdict` (RT-185).

---

## 16. Rollout

Each step is a reviewable commit with a `Verified:` line, `task validate` green, then `task
deploy` (never a raw `cp`). The plan's waves:

| Wave | Content | Why here |
|---|---|---|
| **A. First deploy** | the causes, in forms with no schema change: the hotfix (RT-1, RT-2); obligations' single-file fallback, layer coverage from `SourcePaths` memoized and single-flighted, the `loadUnion` memo (RT-81, RT-143, RT-83); `list_services` from SQL aggregates (RT-144); `IsIndexed` (RT-80); connector stat-before-read, 2 MiB cap, ctx, default cache ignores, dry-run stats (RT-69, RT-145, RT-70); two `Sources` slots, hooks never waiting (RT-146); `ensure()` detached under one ingest ticket, `seen` after success (RT-149, RT-151); the stat caps (RT-26, RT-27). The off switch and hygiene: kill switch (managed only; honest under a v1 plist); hook deadline and breaker; adoption exits 75 with stat-gated hashing; test isolation with `FATHOM_TEST`; unmanaged parent-death/idle/TTL; signing fails loudly and is reported; the post-commit message corrected | replaying 20 sessions editing app-kit against this binary no longer reads any whole tree's contents on the edit path, `list_services` loads no symbol row, and inline ingests run one at a time |
| **A2. Posture and census** | plist schema 2 + `install --reconcile`; daemon records under `~/.fathom/daemon/<id>/`; `daemon ps|reap`; then the operator's RT-28 | ships with A when time allows; RT-28 needs reconcile, reap and signing |
| **B. Seatbelt** | tenancy sampler (children, disk writes, lateness, no allocation), ladder with pressure / swap-growth / swap-volume triggers, producer governor, refuse cancelling every heavy ticket, exit rung that halts ingest first and skips the drain, quarantine, `ingest_state` watermark (RT-109), `ensure()` gated by level; lifecycle ledger with `--lifecycle-id`, deploy intent, breaker, safe mode, warm-up; SIGTERM → drain row first, 12 s, exit 0; GC hint at the exit mark; runtime/metrics instruments; ring + `fathom resources`; doctor rows + primer line; store-wait (with the right TCC remedy) and bind-first; admission gate in `observe` with classes by today's cost, `r.Context()` (after RT-149/150/109) and server timeouts | bounded regardless of cause: the ladder and the governor bound memory; the admission envelope does not hold yet |
| **C. Brakes** | `internal/corpus` + gitignore discovery (keeping `skipDir`; the default flips after RT-M11) + stat-first reads; `Sources` out of `QueryInterface`; `internal/memo` (shed trims, refuse drops) with graphstore/snapshot; derived tables backfilled by SQL + indexes + pragmas (`hard_heap_limit` too); `file_stats`-backed obligations, summary rows, nav, `references` (named `-32602` without identity), search rewrites, each moving its tool's class down with its cost row; tenancy lint (syntactic rules) + ratchet; cost and stampede tests; RT-M0 starts after RT-79/81/82/85, then admission to `enforce` | removes the causes structurally; the envelope holds from here |
| **D. Ingest** | refresh queue; streaming stat-gated ingest; typed/CUE gating; extractor reuse + wazero Close; `gitro.Head`; RT-M10 feasibility per RAM class | ingest ≤ 300 MiB and off reads |
| **E. Console and hygiene** | console tails, `console.Jobs`, in-process calls, lazy feeders, Tenancy panel; diag capture; pprof capped behind the Host check; `fathom gc` + WAL + stdio rotation; gate lease with its script test; hook fan-out trims and async observe-only registration; custodian cap; stress harness with `--self-check` | the long tail |
| **F. Close** | ratchet at zero; stress-harness readings (RT-M3, RT-M5, RT-M10); field readings (RT-M1, M2, M4, M6–M9, M11–M13); record corrections (O108, O112, CHANGELOG, fleet-index, configuration.md, memorylimit.go); domain.md platform facts | honesty debt paid |

---

## 17. Records

- ADR-047 (this design); ADR-017 amended (§6); ADR-020's premise refined (no pool cap).
- Invariants I47–I53 written VIOLATED, rising a rung as each test lands.
- INC-23 (2026-09-26), INC-24 (O108's misreading).
- P23 (a guest on the operator's machine).
- Scope G14.
- Compatibility surface additions: `-32050` + the 503 envelope, the 409, `[tenancy]`,
  `fathom resources --json`, `fathom daemon stop|start|pause|resume|ps|reap`, plist schema 2,
  the lifecycle ledger row shapes (`quarantine`, `deploy` included), `serve-http
  --lifecycle-id`, SIGTERM → exit 0, `references`' named `-32602` without identity.
- `docs/intent/domain.md` platform facts (in wave F): `SetMemoryLimit` is soft and excludes
  mmap'd memory; `HeapSys` never falls; `ps` RSS ≠ `phys_footprint`; jetsam kills
  neighbours before the largest process; swap on the internal disk leads to `SQLITE_FULL`;
  macOS grows swap files on demand, so the swap-used fraction is not a pressure signal;
  `KeepAlive` dict semantics and the 10 s default throttle; `ResidentSetSize` is advisory;
  Background QoS is inherited by children; `.gitignore` is the authority for build and tool
  caches in git worktrees.

---

## 18. The resident graph across a watermark move (2026-10-26, #71)

Status: proposed 2026-10-26 (#71, parent #9). This is a design only, with no Go in this change. Plan:
`docs/plans/responsible-tenant.md` §H, rows RT-195 to RT-199 and RT-M15. Reading:
`docs/bench/readings/tenancy/graph-patch-2026-10-26.md`. It builds on §5 (the memo registry) and §7 (the refresh
queue), ADR-041 decisions 3 and 4, and ADR-047 decisions 4 and 7. The trigger
is O1504, K2's pre-registered branch for a watermark-dominant reading: on the managed daemon, 170 of 254
graphstore evictions in 40.3 h (67%) were watermark evictions.

### 18.0 The decision on one screen

The verdict is to keep evicting and rebuild ahead, not to patch. On a watermark move the superseded entries leave
as they do today. The refresh job that moved the watermark then rebuilds, at the new watermark, every entry it
evicted, before the next hook call needs them. That rebuild is affordable only once one function stops dominating
the build.

| Class | What |
|---|---|
| **Build first** | RT-195: constructor-scoped resolution through an index. That scan is 96–97% of a cold `callgraph.Build`, and the index takes a build of this repository from 17.1–25.3 s to 0.56–0.93 s with an identical graph, on 25 snapshots |
| **Then** | RT-196: the refresh job re-warms what it evicted, at the new watermark, under the ladder's rules. That is a snapshot, typed edges and three graphs for about 3.6 s of indexed work at the median on this VM, against about 44 s cold today |
| **Correctness debt found** | RT-197: the one-file refresh's patch (`ReplacePackage`, SU-4) differed from a rebuild on 13 of 24 real commits, with duplicate edges and edges a rebuild does not have. Its graphs must equal a cold build over the patched snapshot |
| **Gated** | RT-198: the exact row-level patch, built only if RT-M15 shows the re-warm window still costs answers. Measured here, it is not cheaper than the indexed rebuild: 0.82–1.53 s against 0.56–0.93 s |
| **Intent kept** | RT-199: ADR-041 decision 3's "invalidated per package instead of per watermark" is amended to what is built. I21 and I51 stand unchanged: the re-warm is a build at the new watermark, never an entry carried across an ingest |
| **Reading** | RT-M15: K2 re-read under commit traffic. The answered share must be at or above 50%, and watermark evictions left un-re-warmed must fall from O1504's 67% of graphstore evictions to under 10% |
| **Refused** | Re-keying an entry from the old watermark to the new one on a "no change" ingest, and any patch whose equality with a rebuild is not proven by a test (§18.6) |

### 18.1 Intent that applies

- **I21.** Derived graphs are keyed by the store watermark only and never carried across ingests; a new watermark
  evicts. The re-warm keeps this to the letter. The old entry is evicted, and the new entry is a fresh build from
  the store at the new watermark. Nothing built under the old watermark serves a reader of the new one. A row-level
  patch (RT-198) would derive the new entry from the old one. It stays behind a gate: it needs I21 amended ("an
  entry derived from the previous watermark's entry plus the changed rows, proven equal to a rebuild") in the same
  commit as the patch, which this design does not make.
- **I51.** Every derived cache is a memo group: byte-accounted, evicted on a watermark move, trimmed at shed,
  dropped at refuse. Re-warmed entries are ordinary `Get`s into the same groups, under the same budget. No group is
  added.
- **I38.** A re-warm that does not run, or fails, is counted and named (`rewarm_skipped{reason}`,
  `rewarm_failed`), never silent. A reader then sees today's cold-graph partial (O1446).
- **I53 and RT-191 (no doomed flights).** Unchanged. The hook keeps declining a build it cannot finish. The re-warm
  runs with no deadline on the refresh worker, so RT-191 never declines it.
- **ADR-041 decision 3** asks for "the call-graph cache invalidated per package instead of per watermark". SU-4
  built that for the one-file refresh, which does not move the watermark (`memo.PatchPackage`). §18.3 shows the
  per-package patch is neither exact nor cheap on this repository. RT-199 amends the clause to what this design
  builds. Decision 4 (typed edges stay package-granular until the next ingest) is unchanged.
- **ADR-047 decision 4** (read work dies with its caller; only ingest and single-flighted memo builds run detached)
  and **decision 7** (one cache registry). The re-warm is a memo build run by the ingest's own job, so both hold.
- **The table freeze.** Everything here is in memory. No table, column, cache group or memo file is added. The
  constructor index lives only during a build. The re-warm adds no goroutine, queue or job kind: it runs inside
  the existing refresh job's `Run`, on the queue's one worker, after `IngestService` returns and before the job
  ends. Whether the freeze's "no new background job" reaches work added to an existing job is the owner's call
  (§18.9, Q1).
- **Fired conditions.** RT-M14's K2 fired on its watermark branch (O1504), and this design is its follow-up. No
  `Revisit when` of ADR-047 fires here: nothing changes the ladder, marks, host triggers or the cache budget, so
  RT-M1's window is not restarted.

### 18.2 What a watermark move changes

A service's memo scope is `Scope{Store, Service, Watermark}`, where the watermark is `store.WatermarkOf(meta)` =
`IndexedCommit@IndexedAt`, plus a suppression token when one applies (`client.MemoScope`). `IndexedAt` is set
from the clock by every completed ingest (`fusion.(*Pipeline).Ingest`). **So every ingest moves the watermark,
even one that changes no row**: three of the 24 measured ingests changed no symbol row.

The rows an ingest can change:

| Rows | Changed by | Read by |
|---|---|---|
| `observations` (symbols, their `calls`) | pass 2 for each file whose stat or hash moved (`PurgeSource` then `PutObservations`), and the purge of each file gone from discovery (`Report.Deleted`) | `ListAllSymbols` → the `snapshot` group |
| `typed_edges` | the typed pass, per Go package whose content hash moved (`TypedEdgeReport.PackagesLoaded`); SCIP import | `TypedEdges` → the `typed_edges` group |
| `file_stats`, `service_summary`, `observation_calls`, service refs, docs, centrality | their own passes | not the graph groups |

The entries a move evicts are every entry of the `(store, service)` pair (`memo.EvictStoreService`, called by the
refresh job after `IngestService` at `internal/mcp/autorefresh.go:147`, by the `ingest` tool and by SCIP import):

| Group | Key | Built from | Cold cost on this repository (median, this VM) |
|---|---|---|---|
| `snapshot` | scope | `ListAllSymbols` plus `newSnapshot`'s name and callee indexes | 0.39 + 0.18 s |
| `typed_edges` | scope | `TypedEdges` | 0.64 s |
| `graphstore` syntax | scope, kind | `callgraph.Build(snapshot)` | 21.2 s |
| `graphstore` both | scope, kind | `Build` + `AddTypedEdges` | 21.5 s |
| `graphstore` resolved | scope, kind | `buildIndexes` + resolved typed edges | 0.68 s |
| `product_reach` | scope, kind | `ProductEntryReach(graph)` | 0.14 s |

`blast_radius`, `symbol_context` and the navigation tools load the snapshot, the typed edges and all three graphs
(`loadNavGraphsAt`). About 44 s of serial work is lost on each move, and 42.7 s of it is the two `Build` calls.

### 18.3 Can each entry be patched from the changed rows?

**Snapshot.** Yes, by file: take the old nodes, drop the changed and deleted files' nodes, add the new rows. But
`Build` resolves duplicate keys by "final observation wins", so a patched snapshot must also reproduce the load's
node order. The saving is at most the load, 0.37–0.48 s.

**Typed edges.** Yes, by package, because the typed pass already writes them per package. The saving is at most
the load, 0.58–0.76 s.

**Syntax graph.** A changed file changes its own nodes' outgoing edges. It also changes every unchanged caller
whose call strings resolve through an index entry that changed. Resolution (`Graph.resolve`) reads, in order:

1. the constructor-scoped lookup for `<import-path>#.Method`, which takes the unique `.Method` in that directory;
2. an exact key;
3. the caller's own package (same-package binding);
4. `byName` (bare names unique in the whole service);
5. `byPkgName`;
6. `byDirName`;
7. `bySuffix`, then `byDotSuffix` (component suffixes unique in the whole service).

So the reach is **one hop and service-wide**. It is one hop because resolution never chains: a caller's edge
depends only on its own call string and the indexes. It is service-wide because uniqueness is global. Adding a
function `Close` anywhere makes every bare-name `Close` call in the service unresolved, whatever its package or
import graph. The exact recomputation is:

- re-resolve every caller in a changed file;
- re-resolve every caller with a call string whose resolution path reads a touched key (added, removed, or in a
  changed file), a changed index entry, or a touched `.Method` suffix;
- keep every other caller's callee list.

That is the scoped patch the reading measured: 0–7,258 callers re-resolved (median 58), identical to a rebuild on
24 of 24 commits. **But it is not cheaper.** Rebuilding the five name indexes over the new node set (0.33–0.75 s)
and diffing them against the old (0.28–0.54 s) are each O(nodes), and they alone cost more than an indexed `Build`
resolving every edge (0.56–0.93 s). A patch could beat the rebuild only by keeping the indexes incrementally and
holding a reverse index from call string to callers. That index costs memory on every resident graph (220k call
strings here) to save about half a second per move. RT-198 is gated on a reading that shows the half second
matters.

**Both graph.** The syntax graph plus `AddTypedEdges` over all typed edges (0.38–0.64 s). `AddTypedEdges` also
drops syntax-only method guesses in every file the typed pass resolved (`dropTypedFileGuesses`), a rule over the
whole typed file set. A per-package typed patch would have to re-derive that set. Re-running it over all typed
edges is the measured, exact choice.

**Resolved graph.** `buildIndexes` plus the resolved typed edges: 0.61–1.06 s. It has no syntax resolution to
save, so it is rebuilt.

**Product reach.** A whole-graph walk from the product entry points (0.12–0.19 s). Any edge can change it, so it
is recomputed. It is cheap.

**The existing per-package patch.** `Graph.ReplacePackage` (SU-4, run by `memo.PatchPackage` on a one-file
refresh) differed from a rebuild on 13 of 24 commits and took up to 54 s on a 241-file commit. It has three
defects:

- it adds a duplicate-key node's edges twice;
- it selects by `Package` name across directories, and binds duplicate keys "first in the list" where `Build`
  uses "final observation wins";
- it never re-resolves other packages' callers.

Its comment's "never a WRONG edge" does not hold. Its cost is the constructor scan again: every call string it
re-resolves pays the O(nodes) loop. This is in scope because the one-file refresh feeds the same resident graph
the hooks read (RT-197).

### 18.4 The design

#### 18.4.1 Constructor-scoped resolution through an index (RT-195)

`resolveCtorScoped` scans `g.nodes` for each `<import-path>#.Method` string. There are 3,845–3,882 such strings
against 64–69k nodes, about 250 million name checks per build. `Build` instead builds one map, directory to
`.Method` suffix to keys, over the method-shaped nodes. A lookup tries the import path itself and each of its
`/`-boundary suffixes, with the same rule as the scan: exactly one match is an edge; zero, or two different keys,
are nothing. The map lives for one `Build` and is not stored on the `Graph`, so the resident graph does not grow.
`ReplacePackage`, while it lives, keeps the scan.

Cost: 0.56–0.93 s against 17.1–25.3 s. The scan's share of the build is 95.9–97.4%. Equality holds on 25 of 25
snapshots for both `Build` and `BuildBoth`. RT-195's test keeps the old scan as its oracle, over generated node sets
with colliding directories, nested import paths and same-named methods, and over the fauxtown fixture.

#### 18.4.2 Re-warm what the ingest evicted (RT-196)

The refresh job's `Run` (`NewRefreshQueueLogged`) today calls `evictServiceCaches` after `IngestService`. The
change:

1. **Before the ingest,** record which of the service's entries are resident at the current scope: the snapshot,
   the typed edges, and each graph kind and product-reach kind (`memo.HasGraphs` generalised to name the kinds).
   Only what a reader built is re-warmed. A service nobody has read stays cold, so the re-warm never grows the
   footprint past what the registry held before the move.
2. **After the ingest succeeds and the eviction runs,** if the daemon's level is `normal`, take the new scope
   (`navScopeNoEnsure`) and run the same loads the readers run (`serviceSnapshotAt`, `memo.TypedFor`,
   `memo.GraphForTyped` per recorded kind, `memo.ProductReachFor` per recorded kind) under the worker's context
   with no deadline. These are ordinary single-flighted `Get`s, so a reader arriving meanwhile joins the flight
   instead of starting a second build.
3. **At `shed`,** no re-warm runs. The shed trim already cut the registry to half its budget, and one rebuild
   flight is admitted process-wide; the next reader may take that token. At `refuse`, none runs either: the refuse
   drop cancels flights. A failed ingest re-warms nothing (`rewarm_skipped{ingest_failed}`): it may have written
   some rows under the old watermark, so the next reader builds as it does today.
4. **Counters.** `fathom_cache_events_total{group,event}` gains the events `rewarmed`, `rewarm_skipped` (with the
   level) and `rewarm_failed`. RT-M15 reads them beside `evictions{watermark}`.

Cost, at the median on this VM: 0.39 + 0.18 (snapshot) + 0.64 (typed) + 0.67 (syntax) + 0.67 + 0.45 (both) + 0.68
(resolved) + 3 × 0.14 (reach), about 4.1 s of CPU on the refresh worker. It runs once per watermark move of a
service someone reads, against today's about 44 s paid by the first reader of every move. On O1504's managed
daemon, 170 graphstore watermark evictions in 40.3 h bound the moves at 4.2 an hour, so at most
about 17 s of CPU an hour.

**The window.** Between the eviction and the end of the re-warm, a reader finds no resident entry. With no flight
in progress RT-191 declines a 500 ms hook, and with a flight running the hook joins it until its deadline. On this
VM the window is about 4 s per move. Readers also see the new watermark from the ingest's final commit, which is
before the job's eviction, and some may start the build first; the single flight makes that harmless. RT-M15
measures what share of hook calls fall in the window. RT-198 is the remedy only if that share matters.

#### 18.4.3 The one-file refresh's patch must equal a rebuild (RT-197)

`memo.PatchPackage` keeps its snapshot patch, which is exact when the package's rows are replaced whole and the
node order is the store's. It stops calling `ReplacePackage` for the syntax and both graphs, and instead rebuilds
them from the patched snapshot with the indexed `Build` in the same call. That costs 0.56–0.93 s for syntax plus
0.38–0.64 s for typed, against `ReplacePackage`'s 0.17–0.47 s on a one-package change, up to 54 s on a large one.
`ReplacePackage` and its comment go. If the in-handler rebuild measurably lengthens `/refresh-file` past its hook
budget, the scoped patch of §18.3 (0.82–1.53 s) is the alternative. Either one must pass the property test in §18.6.

#### 18.4.4 The row-level patch, gated (RT-198)

`(*Graph).PatchFiles(changed, newNodes)` is the scoped patch of §18.3: it re-resolves only the affected callers,
keeps the indexes incrementally, and uses a call-string-to-callers index built with the graph. It is built only if
RT-M15 reads under 50% answered with RT-196 in place, and the declined hook calls fall inside re-warm windows. It
is kept only if its measured cost, including the reverse index's bytes under `EstimatedBytes`, beats the indexed
rebuild on the same 24-commit series. I21 is amended in its commit, not before.

### 18.5 Concurrency with in-flight readers

- **Readers at the old watermark.** A `*Graph` handed out is read-only and never mutated (`GraphFor`'s contract).
  A reader holding the old graph finishes on it. The eviction drops the registry's reference, not the reader's.
- **Flights at the old watermark.** A flight still building at the old watermark completes for its waiters. Its
  result is not cached, because the registry has seen a newer watermark for the service
  (`noteWatermarkLocked`/`insertLocked`), as today.
- **Readers at the new watermark during the re-warm.** They join the re-warm's flight (`Group.Get` finds
  `g.flights[key]`). A reader with a deadline leaves at its deadline without cancelling it, because the re-warm's
  own waiter stays until the build ends.
- **A one-file patch during the re-warm.** `Group.Update` invalidates a flight in progress for its key
  (`invalidateFlightLocked`). The re-warm's waiter still gets its value, which is never cached, and the next reader
  rebuilds. No stale graph is cached.
- **A second ingest of the same service.** The refresh queue runs one job per service, and a request while it runs
  sets `dirty` for exactly one follow-up. Re-warms of one service are therefore serial, and each one targets the
  watermark its own ingest wrote.

### 18.6 Correctness: patched or re-warmed equals rebuilt

The property: **for every scope, any graph a reader gets equals `callgraph.Build`/`BuildBoth`/`BuildResolved` over
`ListAllSymbols` and `TypedEdges` at that scope.** Equal means the same node keys, the same sorted callee and caller
lists for every key, the same typed edge kinds, and the same `typedFiles` and `instantiates`.

- **RT-195's test** compares the indexed `Build` with the scan (kept as a test oracle) over generated node sets
  (seeded and deterministic) and fauxtown.
- **RT-196's test** ingests a fixture, reads the graphs, applies a commit that adds a same-named function in
  another package (the service-wide ambiguity case) and a file deletion, runs the refresh job, and then asserts
  three things: the entries are resident at the new scope without a reader building them; each equals a cold
  build at that scope; and none was re-warmed for a scope no reader had built.
- **RT-197's test** applies a one-file refresh that hits each of the three `ReplacePackage` defects (a
  duplicate-key `init`, two `package main` directories, a same-key build-tagged pair) and asserts that the patched
  snapshot equals a fresh `ListAllSymbols` and that the graphs equal a cold build over it.
- **RT-198's test** (only if built) is a property test. From a seeded generator it draws a node set and a sequence
  of file-level edits (add, delete, rename, change calls, add a same-named symbol elsewhere), and it asserts after
  each edit that `PatchFiles` equals `Build`. The 24-commit series from the reading is re-run as its measured
  check.

No test reads the clock or depends on map order: the generators are seeded and every comparison sorts.

### 18.7 Failure fallback

Eviction as today is the fallback at every step. If a re-warm load fails (a store read error, the refuse drop
cancelling its flight, a level change mid-run), it leaves no entry and counts `rewarm_failed`; the next reader
builds as it does now and answers the cold-graph partial while it cannot. A re-warm never holds the ingest slot:
`tenancy.AcquireIngestSlot` is released before it starts, and a backfill waiting on the slot does not wait on the
re-warm. If RT-M15 reads the re-warm itself as a cause of shed entries (§18.8, K7), the level check moves to "re-warm
only below 0.6 × the shed mark". If that still does not hold, RT-196 is reverted to evict-only, its counters kept.

### 18.8 Kill criteria

Pre-registered with the rows:

- **(K6)** RT-195's indexed `Build` ever differs from the scan on any generated or fauxtown input: the index is
  wrong. Fix the index, never the oracle.
- **(K7)** During RT-M15, any shed entry within 10 s after a re-warm started: the re-warm runs only below
  0.6 × the shed mark. A second such entry reverts RT-196 to evict-only.
- **(K8)** RT-M15 reads under 50% answered:
  - If the declined calls fall in re-warm windows, build RT-198.
  - If they fall outside them, the graph left for another reason (budget, shed, refuse, idle). Read `evictions`
    by reason as K2 does; the re-warm is not the lever.
- **(K9)** RT-198, once built, costs more than the indexed rebuild at the median of the 24-commit series: refuse
  it, and record the reading.

### 18.9 Owner questions

- **Q1.** Does the table freeze's "no new background job" cover work added to the existing refresh job's `Run`,
  on its one worker? This design assumes not, because no goroutine, queue, timer or job kind is added. If it does,
  RT-196 waits for the freeze to lift, and RT-195 alone takes each cold rebuild from about 44 s to about 4 s per
  reader here.
- **Q2.** RT-197 changes the latency of `/refresh-file` when a graph is resident: a rebuild of about 1–1.6 s
  instead of `ReplacePackage`'s median 1.23 s, with a tail of up to 54 s. Is that within the pre-edit hook's
  budget for the refresh, or does RT-197 take the scoped patch?

**Decision models (2026-10-26, §18).** None applies (ADR-073). Every choice in §18 is a deterministic function of
what the registry and the store hold:
- which entries were resident before the move;
- the ladder's level;
- `resolve`'s fixed lookup order.

No typed question through the port would improve on that. A model could guess which services to re-warm, but the
resident set already says exactly that, at no cost. The fallback with provider `none` is the design itself. The
opt-out is eviction as today (K7, K8). RT-M15 and K9 are the measurements that keep or kill each part.
