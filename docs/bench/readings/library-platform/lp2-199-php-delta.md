LP2-199 verdict: PASS

# LP2-199 PHP delta entries against the PHP tokenizer

Read 2026-12-25. Every mark of the row is met, so `delta` and `review` compare PHP.
The judge is `PhpToken::tokenize` of PHP 8.3.14, with nikic/PHP-Parser v5.3.1 naming the
declarations. The grader is `calibration/oracles/lang-library/lp2-199`.

## Subjects

| Project | Pin |
|---|---|
| thephpleague/flysystem | `53fd5d4aa1946d00b12406ad21743146b952aa79` |
| doctrine/dbal | `fd057a9c6c91a20d80cee7da3153b29005bf7491` |
| sebastianbergmann/phpunit | `826b2e382fba133c88aed936ac4262506a8a12a8` |

## Fingerprint values

Every `.php` file at the pin.

| Project | Files | Declarations | With a value | Token edits | Seen | Equal | No value after |
|---|---:|---:|---:|---:|---:|---:|---:|
| flysystem | 196 | 2,346 | 2,346 | 510 | 286 | 0 | 224 |
| dbal | 709 | 7,452 | 7,452 | 522 | 309 | 0 | 213 |
| phpunit | 6,605 | 72,820 | 71,984 | 473 | 255 | 0 | 218 |
| **Total** | **7,510** | **82,618** | **81,782** | **1,505** | **850** | **0** | **655** |

60,155 distinct signature and body pairs, and 0 pairs cover different PHP tokens, within a
file or across files and projects. The 836 declarations with no value read `no-exact-node`.
A declaration the judge does not name, 4,431 of them, is compared by the tokens of its byte
range. The judge rejects 230 files of phpunit, whose declarations are among those.

A token edit changes one name, number or operator of a declaration. The sample is the first
600 declarations of each project by a digest of path, name and line. An edit the tokenizer
reads as no change is left out. After 655 edits the declaration has no value, so they prove
nothing either way.

## Delta entries

The sample is the newest 40 non-merge commits below each pin that touch a `.php` file. Each
changed file is compared with its first parent, without rename detection.

| Project | Commits | Files | Entries | Wrong | Changed declarations | Listed |
|---|---:|---:|---:|---:|---:|---:|
| flysystem | 40 | 84 | 691 | 0 | 347 | 347 |
| dbal | 40 | 142 | 1,136 | 0 | 384 | 384 |
| phpunit | 40 | 434 | 3,160 | 0 | 1,401 | 1,401 |
| **Total** | **120** | **660** | **4,987** | **0** | **2,132** | **2,132 (1.000)** |

Marks: at least 5,000 values with no collision, 500 token edits, 100 commits, no wrong entry
and at least 0.90 of changed declarations listed. A file either judge or parser rejects on
one side, 73 in the commits, is not graded.

## How the grader decides

A declaration is a namespace, class, interface, trait, enum, function, method, property
(also a promoted constructor parameter), constant or enum case. It is changed when the other
side has none with its kind, name path and PHP tokens. An entry is wrong when the judge has
no declaration of its name on its line, or finds its tokens, its enclosing headers, the
namespace, the use declarations and the declare directives equal on both sides. Comments and
white space are dropped, as is white space inside a cast or `yield from` token.

The first runs showed three faults of the grader, which were repaired before the numbers
above. It took the line of an attribute for the line of a declaration, left an anonymous
class out of the headers, and joined a property's modifiers to it with a separator. The
reader did not change. No holdout was drawn.

## Limits

- 2,855 of the 4,987 entries are `changed` with no change in the declaration's own tokens.
  Its context changed: a use declaration, the namespace or an enclosing header.
- Comments are dropped, doc comments too. A doc comment that a framework or a test runner
  reads as behaviour, such as an annotation, changes no value.
- Keywords and names are not case folded, so a case only edit reads changed.
- A string, heredoc, nowdoc or command is one token with its whole text, as is the text
  outside `<?php ?>` with its tags. A layout edit inside an interpolation or between the
  tags reads changed.
- The value check joins no declaration across commits.
