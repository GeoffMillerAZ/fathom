# F281 Python check campaign, 2026-12-21

F281 verdict: MISS

Python `check` remains `partial`. LX-3u remains deferred and LX-3v holds
publication at partial. F281 puts the proving campaign for the six-patch
candidate of F263-R2 on hold while B8 stands as written. The candidate remains held
off main. The F278 rehearsal supplies development evidence on spent
projects. F279 accepted the instrument and route condition.

## F278 spent rehearsal

The instrument ran on main at `d9f155ddd`. Both fresh stock arrays matched
both filed arrays at each three-, four- and five-pin prefix. The first two
exercises decided `extend`. The five-pin exercise decided `pass` with scoped
coverage. Patched and count phases completed, and the foreman independently
recomputed the sealed records. The grade carries `coverage: scoped`,
`not_exercised: [F1, F2, F3, F4]` and `passed: false`, with no verdict.

The final pooled exercise counts were 98 against 10 and 1,492 against 100.
The disposition set apart one original family with eight unobserved cases,
one observed case and zero unavailable cases. Its stock-clean tree stayed
in the tree comparison.

| Form | D / minimum | C / minimum |
|---|---:|---:|
| F1 | 0/1 | 7/5 |
| F2 | 0/1 | 9/5 |
| F3 | 0/1 | 2/2 |
| F4 | 0/1 | 22/5 |
| F5 | 1/1 | 29/5 |

F1 not exercised on real code (D 0/1). F2 not exercised on real code (D 0/1).
F3 not exercised on real code (D 0/1). F4 not exercised on real code (D 0/1).
The one counted F5 witness was native-accepted, had a stock diagnostic and
read clean through the six-patch door. The spent exercise met only F5's
D minimum. Even a scoped pass would keep Python partial.

| F234-R7f bar | Reading | State |
|---|---:|---|
| B1 Accepted originals, minimum 200 | 3,078 | Met |
| B2 Rejected mutants, minimum 500 | 17,674 | Met |
| B3 Errors on accepted originals, maximum zero | 0 / 3,078 | Met |
| B4 Errors on accepted mutants, maximum zero | 0 / 5,373 | Met |
| B5 Uncovered, maximum zero | 0 / 26,145 applicable | Met |
| B6 Rejected mutants detected, minimum 90% | 17,353 / 17,674 | Met |
| B7 Stock-diagnosed accepted exercise mutants that fail to read clean, maximum zero | 0 / 98 | Met |
| B8 Stock detections lost outside the frozen exception, maximum zero | 2 outside, 1 excepted, 17,356 stock detections | Miss |
| B9 Stock-clean tree changes, maximum zero | 0 / 3,087, including the set-apart stock-clean tree | Met |

F249 reported zero lost detections across 2,201 cases. F278 reported two
unexcepted losses over 26,145 applicable cases. F281 infers that whether
B8 reads zero depends in part on how often a stock false alarm and a shared
grammar gap occur in the same rejected mutant.

## Loss diagnosis and recommendations

The F279 recommendation attributed removal of the unrelated stock
diagnostics to F5 and F1, one loss each. F280 ruled that both remaining
CPython objections were shared grammar gaps and kept both losses
unexcepted. The F280 recommendation declined an excuse class because
the authored separations supply no reusable grammar rule that guarantees
the false alarm can be removed while preserving the native fault in its
parser context. F281 adopted that recommendation. B8 remains a miss under
the existing F247-R3 matcher.

### Authored witnesses

The counts are upstream stock, public main at `d9f155ddd`, and the frozen
six-patch candidate, in that order. Both witnesses have no terminal LF.

F5 removes the decorator diagnostic by reading through the column-one
comment. CPython rejects the empty function body. The three counts are
**1 / 1 / 0**.

```python
if x:
 @d
#
 def f():
```

F1 removes the diagnostic on the valid bare tuple with a starred string.
CPython rejects the triple star in the call. The three counts are
**1 / 1 / 0**.

```python
a=0,*""
f(***x)
```

### Known gaps of the grammar, shared by stock, main at `d9f155ddd` and the candidate of F263-R2

- An empty function body at end of file reads clean in the authored control
  with the comment indented. CPython rejects the empty body.
- The isolated call `f(***x)` reads clean. CPython rejects the triple star.

F281 leaves the campaign at a miss. LX-3u's trigger remains an
architect-accepted proving pass with full exercise coverage and every D
and C minimum met.
