# Threat model: reading untrusted files with `pkg/lang`

The attacker controls the bytes and names of the files that are read. The attacker does not control the reading
program, its options or its machine.

Two things are at risk. One is the reading process: its time, memory and life. The other is the file's content, which
could leave through output that the caller treats as free of secrets.

## Three ways to read

| Way | Safe against slow input | Safe against hostile input |
|---|---|---|
| In process (`lang.Reader`) | yes, the call returns by the deadline | no |
| `pkg/lang/supervise` | yes | within the limits below |
| `fathom-lang` verbs that take `-in-process`, without that flag | yes | within the limits below |

Read input you do not trust through the process boundary.

The in-process Reader is safe against slow input but not hostile input. Go cannot stop a goroutine. An overrun read
is abandoned and keeps its CPU and memory until it returns. A fatal stack overflow, a parser that never returns or
one that allocates without bound can still end or starve the caller.

## What the reader guarantees

### Supervised limits

- Each file has a read deadline. It is 30 seconds by default and can only be lowered for the library protocol.
- The parent kills a child that passes the deadline by the kill margin, 10 seconds by default.
- The child exits when its memory passes the cap, 4 GiB by default.
- A killed or dead child leaves the file in hand Incomplete with a reason. The batch goes on in a new child.
- Without an installed hook or a pinned binary, `supervise` returns an error. It never reads in process instead.
- A file over 2 MiB is skipped by default with a named reason.
- A file nested past 10,000 levels is not handed to a parser that recurses on nesting.

### Fail-closed redaction

These rules withhold by default. They are not a secret scanner. The package documentation in `pkg/lang/doc.go` is the
full statement.

- A code signature is cut at its first quote. A code dialect that is not on the tested list has no signature.
- A signature from a dialect that is not code is empty unless its symbol kind is listed as structure.
- A fact value under a key that looks like a credential reads `***`.
- The userinfo of a URL is dropped from what `pkg/lang` reads into a Result. An ssh account `git` and an image pinned
  by digest are kept. This does not cover `annotate`, `facts -values` or `resources -values`. The LP2-31 reading found
  that `-values` prints URL userinfo.

### No string or comment text

Signatures and notes follow this rule: a signature stops before its first quote, and a note carries a reason and a
line. It is the design rule for all output (`docs/plans/library-platform.md`, Positions, not payloads). It does not
hold for every output today. See below.

## What the reader does not guarantee

- **Names can still carry text.** Symbol names, reference targets and raw spellings are returned as written.
- **Other values can be returned.** A fact value that no rule names is returned as written. So is text before the
  first quote of a signature.
- **Some verbs return text by request.** `annotate` returns the text of its input records. `-values` asks for values.
- **A Result may carry a credential.** The LP2-31 reading below failed its bar.
- **The child is not a sandbox.** It runs with the caller's user, files and network.
- **The memory cap is not a hard limit.** The child polls its own runtime about every 100 ms and can overshoot.
- **A time limit can change output.** Equal inputs may differ when a deadline or a busy Reader decides.
- **A fingerprint is no secret keeper.** It is unkeyed, so anyone holding a candidate body can test it.

## Digests

The rule, verbatim:

A digest is emitted only for a file, a tree or a span holding no withheld scalar.

This is the contract for new digests. It is not proven for the digests that exist. No check for a withheld scalar
was found before a file, tree or fingerprint digest. Some symbol fingerprints hash the exact bytes of string
literals. Treat a digest of untrusted or secret content as sensitive.

## Readings

### LP2-31, seeded secrets: FAIL

`docs/bench/readings/library-platform/lp2-31-secrets.md`

- No digest of a seeded secret, or of its key-and-value span, was found. Digests of other spans were not searched.
- Without `-values`, and apart from `annotate`, three high-entropy seeds were printed. Each was written where a
  reference goes: an import specifier, a `COPY --from` operand and a `uses:` ref.
- With `-values`, URL userinfo and cloud keys that the source does not mark secret were printed.
- The test `TestSeededSecretsAcrossVerbs` pins the known leaks. A change in either direction fails it.

### LP2-32, parser bombs: FAIL

`docs/bench/readings/library-platform/lp2-32-bombs.md`

The bar asked every bomb to end Incomplete. Three ended as a named skip and one read complete. The parent did not
crash in any case.

`docs/bench/readings/library-platform/lp2-80-bombs.md` read a larger corpus against a corrected bar and passed. Every
bomb ended Incomplete, skipped with a named reason, or complete with the expected facts, inside both limits.

Not proven: the reading was taken on macOS, and the Markdown parser never saw the nested Markdown bomb. A passed
corpus says nothing about shapes outside it.

## Decision models

None applies. Limits, redaction and digests are fixed rules that must fail closed, and a model's guess could not be
the guarantee. Provider `none` is the whole feature.
