LX-4c verdict: PASS

# Shared reader cancellation

The parent sends one request and receives one reply at a time. One deadline and cancellation
context cover both operations. The parent kills and reaps a canceled child, retains completed
items and emits an error for the active item before exiting 1. A real terminal sends SIGINT to
the foreground process group. The child delegates interrupt handling when its parent advertises a read-phase handler. A child with no advertised handler keeps the process default.
An in-process read and the unrelated boundary checker kept their default SIGINT exit.
Each supervised parent restores ordinary SIGINT behavior before writing its report.

## Controls

- A child completes the first request, then reads only a byte of the second request or reads it
  completely and withholds the reply. A separate pipe signals which boundary was reached. The
  process factory in this test has independent cancellation, so the supervisor must end the
  blocked exchange and reap the child itself.
- An open caller-owned input pipe blocks the sibling list read. Cancellation ends the wait.
  The caller still owns the pipe, and a separate finite pipe supplies the next invocation.
  The blocked read keeps its slot until it returns.
- The POSIX control waits for a FIFO reader to open the second source, then sends SIGINT to the
  foreground group. That control checks the partial nested JSON, the error for the active item,
  and exit 1. The same signal ends the in-process and unrelated commands by its default action.
- The blocked stdout control waits for the first byte of a report larger than the pipe, then
  signals the compiled parent without draining the pipe. The first candidate stayed blocked.
  The corrected parents exit by SIGINT for extract JSON and rows, outline, at, resources,
  links and inventory.

On the LX-4a baseline, the stalled request, withheld reply and caller-owned pipe
controls each failed. On the candidate, all three passed under the race detector,
along with the process-group control and the full standalone CLI suite. The
existing rows v2 controls confirm that the child keeps the join positions the
parent needs to reproduce in-process rows.

Run the controls with `go test -race ./cmd/fathom-lang -run 'TestLX4(SharedSupervisorRetainsPartialReportOnCancellation|CanceledInputKeepsCallerOwnershipAndAllowsFreshFinitePipe)$|TestSupervisedSIGINT'`.
