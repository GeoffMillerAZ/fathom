LX-74v count: STOP, accepted by architect ruling F163. V-W1 answers 200,102 of 401,865 native field endpoints (49.79 percent) with equal pairs, 831 under the 200,933 that F152-R4 sets. The line is not moved and LX-74v is not built. The control V-W0 reproduced the sizing exactly first: 201,652 and 204,317 with equal pairs, and every other control figure, in every subject column. The whole gap of 1,550 from 201,652 comes from rules the note wrote: lists written as an operand of `+`, `&` or `|` (-1,192), list embeddings in a struct (-284), lists under a struct comprehension (-8), and V-Q4's "P is not a residual" (-66). That split depends on the order the rules were switched on: left out alone, `placed` costs 1,706 and the other rules together give back 156. Without equal pairs the row would have answered 12,260 endpoints (3.05 percent), which is 733 indexed statements in 76 revisions. No cause falls outside V-D2's text.

For a successor, from F163 and not applied to this count: `depth` is the label count (F163-R4), which this count already used. A list anywhere under a pattern or dynamic label is not placed (F163-R5). V-W3 counted 34,319 placed lists under the narrower reading, and under the ruled reading it is 33,904 (415 fewer). V-W1 does not change, because Q4 refuses every field under a non-static label. No recount is ordered, and no `ListPath` member or scope clause is added (F163-R7).

# LX-74v counts: V-W0 to V-W6 on the LX-74h pool

The counts of `LX-NOTE-74v.md` (version 3, released by F152), lane cap,
test-only, no product code. The pool, counter and K outputs of LX-74h stay
frozen (`count.json` `5c35083c…`), and so does the sizing (`v.json`
`10dc920a…`). Native means the LX-74b and LX-74h native side: language
server names and starts, the independent lexer's tokens (inserted commas
included, comments dropped, an attribute is one `attr` token), and the
LX-74h frame rule `chain.py`. No product reader is imported.

## Escalations (F152-R8)

Two places where the note cannot be implemented as written without a
choice. The count applies the choice shown, and neither moves V-W1
(both are argued under I4 and I7 and the V-W3 rows bear them out). Each
fixes the V-B1 fact the build must match, so each needs a ruling before
the build. `w.json` carries both under `escalations`.

- E1, `depth` (I4). V-D2 says `depth` is "a label count, the one the walk
  keeps", and its examples (`1:0` for `l: [..]`) give the label count.
  The walk keeps one more: `cueextract.go:191` calls
  `w.declare(f.Decls, nil, 1)`, so the file level is 1. Counted as the
  label count. The question: does `list_path` carry the label count or the
  walk's depth?
- E2, `placed` under a pattern or dynamic label (I7). "True only when (a)
  and (b)" admits `[string]: {l: [..]}`: `l` has a static label and (b)
  names no pattern label. "False otherwise: ... a list under a pattern or
  dynamic label" refuses it. Counted as placed (only a list held by such a
  label is refused, A3). The pool holds 415 such placed lists (V-W3), and
  under the broad reading they carry 0 stated indexed occurrences, because
  Q4 refuses every field under a non-static label. The question: is a list
  placed when a non-static label sits above its holder?

No V-W3 count row is escalated.

Ruled by F163: E1 is the label count (F163-R4). E2 takes the broad reading: no list below a pattern or dynamic label is placed (F163-R5). Neither ruling moves V-W1.

## Instrument

- Inputs: the frozen LX-74h pool `92ccca80…`, native receipts `9f42da87…`
  and reader facts `3d92350a…`, checked by digest, with the runtime
  `cue-v0.16.1` `e409bdc5…` and `native-lsp` `f784d761…`.
- The opt-in test `TestLX74vWCount` in `pkg/lang/cue/lx74v_wcount_test.go`
  reruns the frozen counter (`count.py`) and the frozen sizing (`v.py`)
  and fails unless `count.json` is `5c35083c…` and `v.json` is
  `10dc920a…`, byte for byte. Then it runs
  `calibration/oracles/lang-library/lx74v-wcount/w.py`.
- `w.py` restates the step facts and the rules below and reads every
  revision under a configuration of switches. All off is the legacy
  switch (V-W0). It counts nothing unless V-W0 matches the frozen
  `v.json` in every column.
- `test_w.py` holds 45 fixtures: the step facts, every row of the
  `placed` table below and the construct of each unplaced list (tokens
  only), the rules on revisions (draft 1's shape change, the holder
  written twice, a swap, an index over every item, a trailing comma,
  unequal, dynamic and unplaced lists, the quoted `"l[0]"`, an equal
  index at a different depth, children of an indexed parent, nested
  lists, I3, imports, `placed` on every step and both sides, `dynamic`
  on neither side, the label chain past the holder's parent, a repeat
  inside one item, each half of V-Q1(b)), the two shapes F152-R7 owes on the pinned `cue`,
  and the legacy switch against `v.py` on twelve revisions, with dynamic
  lists withheld and kept, and against LX-74h with no name indexed.
- The first 29 were written before `w.py`. Without it they failed on an
  ImportError, not on their assertions, so that run proves no rule. The
  rules are proven by mutation instead: removing each of 39 rules from
  `w.py` one at a time (every V-Q check, each of A1 to A4, B1 to B3, C1
  to C6 and the callee, the step facts, the keys and list names) turns at
  least one fixture red for 38 of them. Ten fixtures were added for that
  after the cold review (V-Q2 on its own side, a list named by the steps
  above it, the holder and the label chain written twice by reason, no
  field on the other side, two literals under one holder, P's key counted
  twice, the list path condition, the callee, the owed shapes).
- A second cold critic mutated 23 more rules and found seven gaps, K701
  to K707. Six fixtures and one assertion close them, each red under its
  mutant and green after revert:
  - K701, V-Q1(c) read on the innermost step only: the outer list an
    operand of `+` (the mutant states `changed x.l.b 1:0/2:1`).
  - K702, V-Q1(c) read on one side only: one side `+ []`, and the mirror.
  - K703, V-Q3 `dynamic` read on one side only: one side ends in `...`
    (the mutant states `added l.a 1:1`), and the mirror (`removed`).
  - K704, the equal index at a different depth now asserts its reason,
    V-Q1(d) shape, an unknown-occurrence on both sides.
  - K705, V-Q3's label chain walked to the holder's parent only: `s`
    written twice two labels above the holder. V-Q4 refuses the same
    occurrence behind V-Q3, so the stated set is equal under the mutant.
    The reason is not, and `w.json` publishes it (V-W3 `paths, name
    repeated`), so the fixture asserts it.
  - K706, each half of V-Q1(b) alone. The stated set is equal under
    either mutant: an import or package symbol has a one-segment name,
    so a field of that name sits only in a file-level list, which (c)
    refuses, and a name with a field outside lists fails (d) or, with no
    step on any occurrence, V-Q2. The reasons differ (V-W3, and V-W5
    counts names that fail (d) alone), so the fixture asserts both.
  - K707, V-Q1(a) mutated back to P5. Not equivalent: a repeat written
    twice in one item (`l: [{a: 1, a: 1}, {x: 1}]`) has the cause "chain
    reopened", and V-Q1(a) indexes it and states `added l.a 1:1`, which
    P5 withholds. The fixture asserts that entry.
- All mutant sets rerun after the fixtures (the round-1 39, the second
  critic's 23, and nine for K701 to K707, two of them new mirrors): 68
  red, 3 green. The three green mutants are equivalent, and each leaves
  `w.json` and `w.md` byte-identical on the pool:
  - the depth dropped from the key: V-Q1(d) gives every occurrence of an
    indexed name the same depth at each step, so it is constant.
  - V-Q4's prefix half of the list path condition dropped: an occurrence
    lies inside its P, so every list around P's label holds it in the
    same item, and its steps always begin with P's.
  - `!=` weakened to `>` on the depth of the steps below P: a list
    inside P's value has P's labels above it, so its depth is never
    under P's label count.
- Two full runs wrote byte-identical `w.json`
  (`1c6f3db1c534f5b615e212842c867be579fc6b2d03880c7e4f5f8f09388ae901`)
  and `w.md` (`0aa82351…`). Before them, two development runs of `w.py` on the full
  pool, dev1 (11:22) and dev2 (11:25), both read 200,102 STOP. Between
  dev1 and dev2 the attribution categories changed (dev1 counted 229 let
  values as aliases and had an "other" construct, since split) and the
  V-Q3 check order changed (dev1 tested "literals disagree" before "holder
  or label chain written twice"). The `placed` verdicts and the answered
  set are identical across every run, and dev2's `w.json` is byte-identical
  to the two runs of the first submission (`ba709fbc…`), so nothing was
  tuned to a figure. Nothing on disk dates the Native rules text before 11:22.
  git 2.54.0, go1.27.4, CPython 3.13.17, base `f67e19af4`.

## Native rules

### Terms

- Frame, level and item are the ones `chain.py` builds. Every `{`, `[`,
  `(` and every interpolation opens a frame. A frame's kind is
  `chain.py`'s `_kind`. An item is the run of tokens at one level between
  two separating commas, or between the level's opener and a comma or its
  closer. A separating comma is a written or inserted `,` at that level
  that is not inside a comprehension clause header (`_inside_clause`).
  The prefix of a token is the tokens of its item before it. The suffix of
  a frame is the tokens of its item after its closer.
- A list opener is a `[` whose frame kind is `list` (G3 P1): not a pattern
  label `[x]:`, not an index (the token before it in its item is not an
  operand).
- An item is non-empty when it holds a written (non-inserted) token.
- The label count of a field occurrence is the number of `:` tokens in the
  prefixes of every level that encloses its label, plus its own. In
  `a: b: c: 1` the label count of `c` is 3.
- Static label: an identifier label or a string label without
  interpolation, as `chain.py` marks labels. The closer `]` of a pattern
  label, the `)` of a parenthesized label, and the tail of an interpolated
  string label are not static.

### The steps of a declaration (V-D2)

For an occurrence with label token `i`, the steps are the frames of kind
`list` in `chain.py`'s `raw[i]`, outermost first, one for every list
literal that encloses the label, placed or not. Package, import and
synthesized `Test…` symbols have no steps.

- `depth`: the list frame's `labels` member, the number of `:` tokens in
  the prefixes from the file level to the list's own prefix. `l: [..]` has
  depth 1, `a: b: [..]` depth 2, `"a.b": [..]` depth 1. The product walk
  keeps one more than this (`cueextract.go:191` starts the file level at
  1), so a build compares against the walk's depth minus one.
- `index`: the number of non-empty items before the item that holds the
  label. A comprehension is one item, `...T` is one item.
- `items`: the number of non-empty items.
- `dynamic`: true when the first written token of some non-empty item is
  `for`, `if`, `let`, `try` or `...`, each keyword used as a keyword (the
  next token is not `:`, `?` or `!`).

In `[1, {a: 1}, {a: 2},]` the field in the third item has index 2, and
the list has 3 items. The trailing comma adds none.

### `placed`, the token rule

A list opener `L` with closer `L'` is placed when (A) or (B) holds, and
(C) holds.

(A) The list is the whole value of a field with a static label, written
bare. All four:

- A1. `L` opens at a struct level: the file level or inside `{`.
- A2. The token right before `L` in its item is a written `:`. This
  refuses a value alias (`l: X=[..]`), a default marker or other unary
  operator, a binary operator before the list, and an embedding (empty
  prefix).
- A3. The label of that `:` is static. Going back from the `:`, skip one
  `?` or `!`. The token reached is a static label. A label alias before it
  (`X=l: [..]`) does not matter.
- A4. The suffix of `L'` is empty or holds only `attr` tokens. This
  refuses a binary operator after the list, an index, slice or selector
  on it, and a call.

(B) The list is the whole of one item of a placed list. All three:

- B1. `L` opens inside a frame of kind `list`, and that frame's opener is
  placed.
- B2. The prefix of `L` is empty.
- B3. The suffix of `L'` is empty.

(C) Nothing between the holding field and the file level is one of the
constructs V-D2(b) names. The holding field is the field of A3, or for
(B) the field of A3 for the outermost list of the nest. For every frame
in `raw[j]`, where `j` is that field's label token, none of these holds:

- C1. Its kind is `for` or `if`: a struct yielded by a comprehension, or
  a struct written in its clause header.
- C2. Its kind is `let`: a struct that is a let value.
- C3. Its kind is `call` (an argument list), or its closer is directly
  followed by `(` (a callee).
- C4. Its kind is `interp`.
- C5. The prefix of its opener starts with `for`, `if`, `try` or `let`
  used as a keyword: a list, parenthesis or struct written in a clause
  header or a let value.
- C6. Its closer is directly followed by `.` (a selector operand), or by a
  `[` whose frame kind is `index` (an index or slice operand).

Examples. Each line gives one list's verdict and the condition that
decides it.

| Source | List | `placed` | Why |
| --- | --- | --- | --- |
| `l: [{a: 1}]` | `l` | true | A, C |
| `a: b: [{x: 1}]` | `a.b` | true | A, depth 2 |
| `X=l: [{a: 1}]` | `l` | true | label alias, A3 |
| `l?: [{a: 1}] @go(L)` | `l` | true | A4 allows attributes |
| `"l-x": [{a: 1}]`, `#L: [{a: 1}]` | holder | true | static labels |
| `m: [[{n: 1}], [{n: 2}]]` | outer and both inner | true | A, then B |
| `m: [[{n: 1}] + [{n: 2}]]` | both inner | false | B3 and B2 |
| `l: X=[{a: 1}]` | `l` | false | A2 (`=`) |
| `l: ([{a: 1}])` | inner | false | A1 (level `(`) |
| `l: {[{a: 1}]}` | inner | false | A2 (embedding) |
| `[{a: 1}]` at file level | it | false | A2 (empty prefix) |
| `l: [{a: 1}] + [{a: 2}]` | both | false | A4, A2 |
| `l: #L & [{a: 1}]`, `l: *[{a: 1}] \| []` | first list | false | A2 |
| `l: [{a: 1}][0]` | `l` | false | A4 |
| `[string]: [{a: 1}]`, `(k): [..]`, `"\(k)": [..]` | it | false | A3 |
| `[string]: {l: [{a: 1}]}` | `l` | true | see I7 |
| `a: {for x in s {l: [{b: 1}]}}` | `l` | false | C1 |
| `a: [for x in s {l: [{b: 1}]}]` | inner, outer | false, true | C1; outer is `dynamic` |
| `a: {if c {l: [{b: 1}]}}` | `l` | false | C1 |
| `let y = {l: [{b: 1}]}` | `l` | false | C2 |
| `x: f({l: [{b: 1}]})` | `l` | false | C3 |
| `x: "\({l: [{b: 1}]})"` | `l` | false | C4 |
| `for x in [{l: [{b: 1}]}] {}` | `l` | false | C5 |
| `x: {l: [{b: 1}]}.l` | `l` | false | C6 (selector) |
| `x: (#A & {l: [{b: 1}]}).out` | `l` | false | C6 on the parenthesis |
| `x: [{l: [{b: 1}]}][0]` | `l` | false | C6 (index) |
| `x: {l: [{b: 1}]} & #X` | `l` | true | an operator on an enclosing struct is not in (b) |
| `x: [{l: [{b: 1}]}] + y` | `l`, outer | true, false | V-Q1(c) refuses on the outer step |
| `a: [{b: 1}, ...{b: int}]` | `a` | true | `dynamic` |

### Names, keys and lists (V-Q1 to V-Q5)

- Q5's count (V-Q1(a), B4) is the LX-74h one: per side, every symbol with
  that name, any kind, imports and the package symbol included (I1).
- Indexed names, keys and V-Q2 follow the note's text over the steps
  above. A key is the name and its `depth:index` steps.
- The holder of a list is the innermost occurrence whose node span holds
  the list opener and whose label count equals the list's depth. A placed
  list should always have one, and V-W3 escalates any that has none. A list is named by its holder's reader name and the
  steps above it (I9). The fields on its label chain are the holder and
  the holder's ancestors by span.
- Occurrences are read in order of name segment count, fewest first. At
  each count, each occurrence's own checks (V-Q3, then V-Q4 and Q4(b)) run
  first, and a failure then takes the occurrence with the same key on the
  other side. A child is read only after its P has its final status, so
  "P is not a residual" is well founded. The instrument computes this by
  memoized recursion from child to P, which gives the same statuses.
- Residual precedence: I10.

### Interpretation choices

- I1. "Q5 counts" in V-Q1(a) and the amended B4 is the LX-74h name count.
  The amendment that replaces Q5 by V-Q2 replaces its consequence, not the
  count that defines an indexed name.
- I2. "P passes Q4" in V-Q4 is Q4 as amended: V-Q4 with Q4(b), applied
  recursively. With the old Q4(a), no field under an indexed name could
  pass, which the note's change list contradicts.
- I3. "P is not a residual": P's final status on that side carries no
  residual reason, counterpart propagation and V-Q3 included. This clause
  applies to names that are not indexed too. It can take back an LX-74h
  `added` or `removed` under a P whose counterpart fails Q4. The V-W1
  causes list it as its own cause.
- I4. `depth` is the label count, as the note's definition and its
  examples (`1:0`) give it. The phrase "the one the walk keeps" is off by
  one against `cueextract.go:191`. This changes nothing native, and it is
  escalated (E1) because it fixes the V-B1 fact.
- I5. `index` counts non-empty items, like `ast.ListLit.Elts`. The sizing's
  item counter counts separators, so the two differ only on an empty item
  inside a list (a written comma after an inserted one). The V-W0 legacy
  switch keeps the counter. V-W3 reports lists where they differ.
- I6. `try` is a clause keyword for `dynamic` and C5. In the pinned parser
  a `try` clause carries no experiment gate
  (`cue/parser/parser.go:1215-1228`). Only `else`, `otherwise` and
  `fallback` require `@experiment(try)` (`:1249`), and a side with
  `@experiment` is withheld whole. The fixture F152-R7 owes settles it. A
  text prescan of the 3,802 populated pool sides finds no `try` clause and
  no value alias on a list, so neither owed fixture can move a figure.
- I7. "A list under a pattern or dynamic label" is a list held by such a
  label (A3). This is the only reading under which the "False otherwise"
  list agrees with "true only when (a) and (b)". A non-static label above
  the holder does not unplace a list. It cannot move V-W1, because Q4
  refuses every field under a non-static label. V-W3 counts these lists
  on their own row. Escalated (E2).
- I8. The constructs of V-D2(b) are value-position frames. "An index,
  selector or slice operand" is the expression before `[` or `.`, and a
  callee counts as "a call". The inside of index brackets is not named.
  V-W3 counts lists there on their own row, and a count above zero is
  escalated.
- I9. "The labels above it" in V-Q3 is the holder's reader name. Written
  labels and reader segments differ only under a quoted label that holds
  a dot. That label's field has the same name as the dotted path, so the
  holder is counted twice and the list is not known under either
  reading.
- I10. Residual precedence: `unknown-occurrence` (V-Q1, V-Q2) over
  `unknown-identity` (V-Q3, V-Q4). This moves no answered endpoint.
- I11. V-W1's difference from 201,652 is attributed by switching one rule
  at a time from the legacy rules to the note's, cumulatively, in this
  order: V-Q1(a); V-Q1(b); V-Q1(c) by construct (directly nested lists,
  aliases, parentheses, struct comprehensions, then every other unplaced
  cause); V-Q1(d); V-Q3 in place of P6 to P9 (the sizing's holder,
  off-value rule and list keys, and `dynamic` with `try`). Three more
  causes the note does not name come last: V-Q4's "P is not a residual"
  together with "P's key is counted once" in place of the sizing's "P in
  the admitted set" (I3), V-Q4's list path condition, and keying (the
  structured key in place of the sizing's rendered path, to which the
  userinfo rule was applied, the P10 skip, and `index` over non-empty
  items in place of the separator counter). A leave-one-out table from
  the note's rules is reported beside it as a sensitivity, not as the
  attribution.
- I12. V-W0 is reproducible. 201,652 is the frozen `v.json` row
  "sensitivity: V3(ii) without lists holding a comprehension, let or ...
  item, with equal pairs". The control must match it, 204,317 (the same
  rules with dynamic lists kept), both without equal pairs, and the LX-74h
  K11 (no name indexed), in every subject column.
- I13. Synthesized `Test…` symbols are not modelled natively, as in the
  frozen LX-74h counter. They cannot meet an indexed name: they have no
  dot and a placed step has depth 1 or more.
- I14. V-W6 counts revisions in which a static quoted label holding `[`
  sits beside a list holder whose name it spells before the bracket
  (`"l[0]"` beside `l: [..]`), or a digit-only label sits under a field
  with a list holder's name.
- I15. V-W2 splits indexed `changed` entries as LX-74h K4 does: an
  ancestor when another stated entry (not an equal pair) lies inside its
  span on either side, otherwise innermost. "Lists" are the innermost
  lists of the stated keys, by list name. V-W4 groups indexed `changed`
  entries by name, the steps above the innermost list and that list, and
  counts a group as reorder noise when its before streams (signature and
  body) are a permutation of its after streams.
- I16. "Unusable paths by cause" (V-W3) are the occurrences with a list
  path, by their final status under the note's rules: stated, or the
  first rule that leaves them a residual.

### Fixtures F152-R7 owes, on the pinned CUE v0.16.1

`test_w.py` (`OwedFixtures`) asserts each verdict below against the
digest-bound `cue-v0.16.1`: exit codes, the error text and the native
side's status and `placed`.

- A value alias on a list, `l: X=[{a: 1}, {a: 2}]`: the parser and the
  formatter accept it, so the native side reads the file. Evaluation fails
  with "unreferenced alias or let clause X", and with a reference
  (`k: X[1].a`) also "reference "X" not found". The list is not placed
  (A2), as the note says.
- A `try` comprehension: a list item that starts with `try` does not parse
  ("missing ',' in list literal"; the pinned parser's list element takes a
  comprehension only after `for` or `if`), so such a side is withheld
  whole. `try` after a `for` clause in a list parses, and that item is
  already `dynamic` by its `for`. A struct-level `try` clause parses and
  fails evaluation without the try experiment ("try clause requires the
  try experiment (language version v0.16.0 or later)"). C5 refuses a list
  under it. Neither owed shape can move a figure on the pool (I6).

### V-W0, the control

The instrument keeps a legacy switch that applies G3 P4 to P10 as `v.py`
writes them (P5's repeat cause from one side, P7's off-value rule, P8's
key from the rendered path). It takes `items` and `dynamic` (without
`try`) from the restated step facts, and `index` from the separator
counter. With the switch on, it must give 201,652 pooled answered
endpoints with equal pairs, the `v.json` row "sensitivity: V3(ii) without
lists holding a comprehension, let or ... item", and the same row per
subject. If it does not, nothing is counted. `v.py` reproduces it as it
stands: three fix runs (`fix1` to `fix3`) and the G5 rerun all wrote
`v.json` `10dc920a…`.

## V-W0 control

Exact in every column, with and without equal pairs. Answered endpoints
with equal pairs (without in brackets):

| Control | kit | cue | dagger | fathom | catalog | netmeta | pooled |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| LX-74h K11, no name indexed | 4,207 (811) | 17,679 (1,451) | 10,067 (1,619) | 21,803 (1,601) | 25,571 (3,639) | 14,999 (1,675) | 94,326 (10,796) |
| legacy, dynamic lists kept | 6,133 (899) | 19,411 (1,481) | 10,475 (1,673) | 22,291 (1,603) | 45,998 (4,392) | 100,009 (2,387) | 204,317 (12,435) |
| legacy, dynamic lists withheld | 6,133 (899) | 18,143 (1,461) | 10,327 (1,659) | 22,291 (1,603) | 45,844 (4,392) | 98,914 (2,354) | 201,652 (12,368) |

The two columns without catalog and without netmeta match too
(155,808 and 102,738 for 201,652).

## V-W1 answered set under the note

| | kit | cue | dagger | fathom | catalog | netmeta | pooled | without catalog |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| native field endpoints | 15,278 | 37,646 | 29,738 | 30,520 | 62,636 | 226,047 | 401,865 | 339,229 |
| answered, with equal pairs | 6,133 | 17,856 | 10,323 | 22,267 | 45,429 | 98,094 | 200,102 | 154,673 |
| percent | 40.14 | 47.43 | 34.71 | 72.96 | 72.53 | 43.40 | 49.79 | 45.60 |
| answered, without equal pairs | 899 | 1,454 | 1,655 | 1,603 | 4,301 | 2,348 | 12,260 | 7,959 |
| percent | 5.88 | 3.86 | 5.57 | 5.25 | 6.87 | 1.04 | 3.05 | 2.35 |

Beside it, the five figures F149-R2 carries (the sizing): 204,317
(50.84 percent) with equal-count lists, 46.67 percent without the
kubevela subject (catalog), 44.24 percent on the largest subject
(netmeta) alone, 3.09 percent without equal pairs, and 201,652
(50.18 percent) with dynamic lists withheld. V-W1 reads 49.79, 45.60,
43.40 and 3.05 percent on the same four cuts.

Difference from 201,652 by cause, pooled, switching one rule at a time
in this order (I11). In this order, every switch not listed moved
nothing: V-Q1(a),
V-Q1(b), V-Q1(c) for directly nested lists, aliases, parentheses,
comprehension clauses and let values, calls, index, slice or selector
operands, labels that are not static, interpolations and index brackets,
V-Q1(d), V-Q3, V-Q4's list path condition, and keying.

| Cause | Endpoints, with equal pairs | Without equal pairs |
| --- | ---: | ---: |
| V-Q1(c) placed: struct comprehensions | -8 | 0 |
| V-Q1(c) placed: operands of an operator | -1,192 | -38 |
| V-Q1(c) placed: embeddings and the file level | -284 | -4 |
| V-Q4: P not a residual (I3) | -66 | -66 |
| total | -1,550 | -108 |

The operand losses are lists concatenated with `+` (`env: [ … ] +
_googleAuth`: 820 netmeta and 348 catalog endpoints) and 24 fathom
endpoints after a unary or binary operator. The embedding losses are 284
cue endpoints in lists embedded in a struct. The sizing admitted all of
them: its P7 does not refuse an operand or an embedding. V-D2(a) names
both as not placed.

Leave one rule out of the note's rules (sensitivity, not attribution):
without V-Q1(c) 201,808, without V-Q4's not-a-residual clause 200,168.
Without V-Q1(a), V-Q1(b), V-Q1(d), V-Q3, the path condition or keying
each stays 200,102. The attribution above depends on the order of I11;
the final 200,102 does not. Read from the final configuration, `placed`
(V-Q1(c)) costs 1,706, and the other rules together give back 156
against 201,652: "every other switch moved 0" holds only in I11's
order.

## V-W2 indexed statements

| | kit | cue | dagger | fathom | catalog | netmeta | pooled |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `changed`, body only | 41 | 3 | 20 | 1 | 276 | 290 | 631 |
| `changed`, innermost | 28 | 3 | 10 | 1 | 68 | 137 | 247 |
| `changed`, ancestors | 13 | 0 | 10 | 0 | 208 | 153 | 384 |
| `added` | 0 | 0 | 0 | 0 | 1 | 3 | 4 |
| `removed` | 0 | 0 | 0 | 0 | 13 | 85 | 98 |
| statements | 41 | 3 | 20 | 1 | 290 | 378 | 733 |
| revisions | 3 | 2 | 8 | 1 | 37 | 25 | 76 |
| lists | 3 | 2 | 8 | 1 | 40 | 166 | 220 |
| equal pairs | 915 | 87 | 102 | 231 | 8,711 | 41,014 | 51,060 |

No indexed `changed` differs in its signature.

## V-W3 the fact, natively

Over the 39,023 list literals on usable sides of usable revisions, each
revision side counted once:

- placed: 31,117 static and 3,202 dynamic. Not placed: 2,733 static and
  1,971 dynamic.
- Not placed, by construct: operands of an operator 2,184, struct
  comprehensions 1,018, calls 881, comprehension clauses and let values
  285, embeddings and the file level 205, labels that are not static 77,
  index, slice or selector operands 39, parentheses 10, directly nested
  lists 5, aliases 0.
- Directly nested lists: 220, none placed (215 sit in an unplaced outer
  list, 5 are not a whole item).
- Items: 0: 9,674. 1: 16,899. 2: 6,039. 3: 2,460. 4-5: 2,083. 6-10:
  1,483. 11-50: 379. 51 or more: 6. Lists with no field in any item:
  25,884.
- Steps by depth: 1: 113,726. 2: 50,492. 3: 115,977. 4: 58,939. 5:
  15,830. 6: 4,510. 7: 7,423. 8: 3,295. 9: 33. 10: 254. 12: 10.
- Placed lists under a non-static label above the holder (I7): 415.
- Paths (occurrences with a list path) of repeated names, by final
  status: stated 103,484. V-Q3: holder or label chain written twice
  68,922 (2,089 on the other side), items differ 20,575, no field of that
  side in the list 6,823 (other side), dynamic 2,920. V-Q4: parent a
  residual 11,819, parent key counted twice 1,622. V-Q2: key repeated
  4,261 (14 on the other side). V-Q1(c): operands 4,003, struct
  comprehensions 1,599, embeddings 636, comprehension clauses and let
  values 275, index, slice or selector operands 176, calls 103. V-Q1(b)
  75. Paths of names that are not repeated: 16,392 stated, 11,174
  residual.
- Guards, all zero: lists inside index brackets (I8), placed lists with
  no holder, lists whose `index` and separator counter differ (I5), lists
  dynamic only by `try`, value aliases on lists, occurrences whose label
  count differs from the language server path. No cause outside V-D2's
  text, so no count row is escalated (E1 and E2 are the note's text).

## V-W4 reorder noise

14 of 631 indexed `changed` entries (2.22 percent) carry streams that
are a permutation across positions, in 2 catalog revisions. No line.

## V-W5 shape changes

No name fails V-Q1(d) alone on the pool: 0 revisions, 0 endpoints.

## V-W6 the G4 collision

0 revisions: no quoted label holding `[` beside a list holder of the
name it spells, and no digit-only label under a list holder's name.
