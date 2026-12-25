LP2-29 development verdict: PASS

# LP2-29: the JavaScript symbol delta against acorn

This is the development replay and the corpus round trip. The independent holdout is in
`docs/bench/readings/library-platform/lp2-29-javascript-delta.md`.

## Corpus and selection

| Project | Pinned commit | Licence | Cases |
|---|---|---|---|
| expressjs/express | `43fca52d28a422c8be48fd489cbd4f2d6152bab6` | MIT | 150 |
| chalk/chalk | `96a79b9fd859b1d0b9e2d2a6ea53803262f22a7f` | MIT | 150 |

Per project: walk the first-parent commits from the pin, newest first, without merges. Take each modified `*.js`
file in path order, as the pair of its blobs at the parent and at the commit. Stop at 150 pairs. No pair was
dropped or replaced. No project file is in this repository.

Each pair ran `fathom-lang delta` in both directions, 600 runs.

## Checks

The native reader is acorn 8.18.0 as shipped in Node 24.21.0.

- Each entry position is an acorn node with the same byte range.
- An added or removed entry has no symbol of the same kind and name on the other side.
- A symbol with a unique kind and name and complete fingerprints that only one side has is an entry.
- Such a symbol on both sides whose acorn token stream differs is a changed entry.
- The reverse run gives the same entries with added and removed swapped.
- Round trip, on both sides of every run: carried spans, entry spans and residue spans cover every byte. No two
  overlap, except an entry inside an entry (a method in its class). The pieces rebuild the file byte for byte.
  On the after side, carried pieces are copied from the before file.

## Result

| Count, both directions | Value |
|---|---|
| Runs | 600 |
| Files acorn did not parse | 0 |
| Runs withheld for syntax errors or owner | 0 |
| Added entries | 77 |
| Removed entries | 77 |
| Changed entries | 434 |
| Carried spans | 4320 |
| Symbols left out, `no-fingerprint`, per side | 8603 |
| Symbols left out, `unknown-occurrence`, per side | 205 |
| Disagreements | 0 |
| Silent or overlapping bytes | 0 |

The SHA-256 of the per-case results, concatenated in case name order, is
`b9539f77be6f8128a4cc58c13ad341f637bd4a211fee51d85ca64b958924163d`. The replay script has SHA-256
`e2d18bee51ddd75209ee6d026e55138ece99db0f9865e7f820aa48766b6fe0c2`. It is filed as `replay.js`.

An earlier pass flagged four entries in one chalk pair. The checker compared names without kinds, and the commit
turns `function Chalk` into `class Chalk`. The check now compares kind and name, as the delta does.

## Limits

- 44 changed entries have equal acorn tokens on both sides. They differ only in authored context, which acorn does
  not model, so they are not confirmed.
- The delta compares few of the symbols here. Most are left in the residue as `no-fingerprint`.
- The symbol list comes from the reader under test. acorn does not form its own list, so a declaration the reader
  never lists is not counted as missing.
- Only `.js` files are in the sample. `.cjs`, `.mjs` and `.jsx` are not.
- `treedelta` is not in the replay. A command test covers it.
