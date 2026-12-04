LX-54b verdict: PASS

# LX-54b Go fingerprint context

The standalone Go reader supplies a separate versioned `context` digest.
It frames the declaration keyword, the zero-based spec index and effective
RHS in a parenthesized const group, and admitted authored directives. An
implicit repeat uses the closest earlier explicit ConstSpec, including
the optional type repeated with the expression. A shared or unavailable
effective expression leaves the context absent. Existing body and
signature values and their withhold reasons retain their original shape.

Declaration doc directives bind to the written declaration. A
`//go:linkname` directive binds by its written local name. File build
constraints and the attached `import "C"` preamble apply to declarations
in the file. The reader hashes directive bytes and emits no directive
text in this fact. The digest stays within the supplied file and omits
source positions and ordinary comments. It encodes written evidence for
the three F46 contexts without evaluating the const, directive, or
selected build.

| Control | Public receipt |
|---|---|
| Earlier const entry added | The grouped const index changes the context. The existing body and signature values stay equal. |
| Implicit const repeat | A changed effective expression or repeated type changes the context. The body and signature stay withheld. |
| Attached directives | An embed operand, a named link target, a file build constraint or an attached cgo preamble changes context. |
| Declaration keyword | `var X = 1` and `const X = 1` retain the same exact-node values and have different contexts. |
| Ordinary comments and authored offsets | Context and exact-node values stay equal across the controls. |

The tested consumer contract is comparison of separate context values
for already established declaration identities. The file and tree view
identity rules remain governed by the separate delta work.

The public `extract` compatibility replay read every Go blob in the
three development cohorts, 1,391 files. After projecting out only the
new `context` field, all extraction documents matched the base.
The reader added 17,233 contexts, including 134 implicit const repeats.

Extraction, at, find and symbol rows admit the same optional digest.
The SQL kit keeps fingerprint fields in the raw rows.

## T31 file delta

T31 file delta verdict: PASS

The Go file delta compares the context digest alongside the signature
and body fingerprints for an exact identity. A kind boundary yields a
removal and an addition when every same-name occurrence on both sides
has exact contextual evidence. A uniquely located implicit repeat
uses its physical const-spec order and the reader's context digest.
The original body and signature withholds on that record remain.
One-sided context and ambiguous repeats stay residuals. The proof
compares written changes and does not evaluate their runtime effects.

The independent native grader compares normalized token lists and
authored context structures in both directions. The frozen LX-5a
history contains 1,027 file revisions from 200 pinned Go commits.
The original [LX-5a reading](lx-5-delta.md) records the pre-context
baseline. The T31 replay uses the same input population.

| Measure | T31 replay |
| --- | ---: |
| File revisions / complete file revisions | 1,027 / 1,027 |
| Added / removed / changed entries | 4,399 / 140 / 933 |
| Pairs with equal tokens and admitted context | 9,945 |
| Native occurrences, before / after | 18,816 / 25,351 |
| Residual symbol occurrences, before / after | 7,798 / 10,074 |
| Missing / invalid entries | 0 / 0 |
| Residual / population / native parse disagreements | 0 / 0 / 0 |

The replay JSON Lines SHA-256 is
`e900c67e3e47f7e9941f9edd00806dc9e4d482dc9085af92193cb741053ae62f`.
The CLI and library Go goldens carry the optional context field.
The other 16 ring 1 library goldens are byte-identical to the base.

Under T37, review E4 follows the contextual delta. Review E9 retains
its context-free comparison on the same two snapshots until LX-43c
grades the wider admission. Both preregistered Go signature labels
still read unknown.
