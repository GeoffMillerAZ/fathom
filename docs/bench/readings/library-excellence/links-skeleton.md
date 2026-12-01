Verdict: PASS on the synthetic local Compose include control and explicit tree bound controls.

The `links` CLI walks a supplied checkout, extracts files with the standalone
reader, and joins the results without reopening files in the view. One
synthetic two-file tree exercises this path. Two include sites produce one
`linked` candidate and one `unknown: target-not-in-tree`. The linked candidate
names the included file's Compose document symbol. This is a source link.

The view test adds an unreadable file, an ambiguous target, and a file under
an unreadable directory, for five expected outcomes across five sites. Reversing the file input produces equal output.
Walk tests cover the entry cap at the boundary and one over it, cancelled
inventory, file and byte caps, and a symlink. The CLI golden pins JSON bytes
and the embedded schema has a golden and a published copy. A linked-row
check is accepted. The schema rejects checks on unknown links, unsupported
outcomes and value fields.

The failure controls exercise the real command with a stalled child, a
parent escape, a rooted backslash path and a relative path containing a
colon. A partial root listing leaves an unseen target unreadable. A missing
root diagnostic preserves the OS reason. The budget control charges five
bytes from a growing file and two bytes from a partial read error before
applying the remaining four-byte tree cap.

Run `go test -race ./cmd/fathom-lang ./pkg/lang/view -run 'TestLinks|TestSchemaSubcommand'`.
The Compose feature row owns comparison against Compose's configuration oracle.
