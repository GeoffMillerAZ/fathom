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
