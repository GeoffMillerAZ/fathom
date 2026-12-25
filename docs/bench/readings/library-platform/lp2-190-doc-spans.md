# LP2-190: documentation spans for Kotlin, PHP and Ruby

Each language is compared with its own parser over three projects at pinned commits, every file of the
language in each. The dumps and the run are in `calibration/oracles/lang-library/lp2-190`.

| Project | Commit | Files | Documented with a symbol | Matched | Missed | Wrong |
|---|---|---|---|---|---|---|
| square/okhttp | d2dd1806973f | 507 | 1737 | 1737 | 0 | 0 |
| JetBrains/Exposed | 1c8b1147fa19 | 379 | 1980 | 1980 | 0 | 0 |
| Kotlin/kotlinx.coroutines | 5f8900478a8e | 1034 | 1743 | 1743 | 0 | 0 |
| guzzle/guzzle | 7b2f29fe81dc | 74 | 395 | 395 | 0 | 0 |
| Seldaek/monolog | 10d85740180e | 217 | 1069 | 1069 | 0 | 0 |
| symfony/console | 23c8aae6d764 | 255 | 758 | 758 | 0 | 0 |
| rack/rack | df2f3f280437 | 95 | 231 | 229 | 2 | 0 |
| rails/thor | 33b9682da680 | 77 | 271 | 268 | 3 | 0 |
| rubocop/rubocop | 9c2bc8eb11e2 | 1631 | 1790 | 1787 | 3 | 0 |

Totals: Kotlin 5460 of 5460, PHP 2222 of 2222, Ruby 2284 of 2292 with 0 wrong. A file matches when every
native declaration with a symbol reads its answer and no other symbol of the file binds a span.

| Language | Selected | Matched | Rejected by the native parser | Outside dispatch |
|---|---|---|---|---|
| Kotlin files | 1920 | 1920 | 0 | 0 |
| PHP files | 546 | 546 | 0 | 0 |
| Ruby files | 1803 | 1793 | 0 | 0 |

Kotlin truth is `KtDeclaration.getDocComment` of kotlin-compiler-embeddable 2.3.20. PHP truth is
`Node::getDocComment` of nikic/PHP-Parser 5.3.1 on PHP 8.3.14. Ruby truth is the RDoc parser of Ruby 2.6.10.

## Ruby reads partial

- A constant alias (`A = B`) reads none. RDoc gives it the comment of its target. This is all 8 misses.
- A comment on the line right after a class whose superclass is a call with a receiver (`< Struct.new(:a)`)
  reads none. RDoc takes that line with the class line. One case in these projects, `each` in rack
  `lib/rack/directory.rb`.
- 29 symbols with a span had no native answer: 21 in rack `lib/rack/utils.rb` and 1 in rack
  `test/spec_lint.rb`, which RDoc fails to parse in part, and 7 in thor `lib/thor/runner.rb`, which RDoc does
  not list. They are not judged and their files do not count as matched.
- RDoc gives text and not lines. A Ruby span matches when its lines hold the same text, with white space,
  `#`, `*`, `/` and directive lines left out, since RDoc rewrites those.
- The dump removes RDoc's `:nodoc:`, `:stopdoc:`, `:startdoc:` and `:enddoc:` switches before parsing. They
  hide a declaration from the documentation and do not move its comment.

## Not measured

Documented declarations with no symbol (25 Kotlin, 0 PHP, 19 Ruby) are outside this reading. Range
injection is not covered. These projects are not a held-out pool: the rules were corrected on them.
