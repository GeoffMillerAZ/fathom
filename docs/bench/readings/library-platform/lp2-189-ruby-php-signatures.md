# LP2-189: method signatures for Ruby, PHP and Kotlin

Each language is compared with its own parser over three projects at pinned commits, every method of every
file the parser reads without an error. The dumps and the run are in `calibration/oracles/lang-library/lp2-189`.
A method agrees when its signature equals the header as written up to the first literal, comments left out and
white space collapsed. A method with no symbol does not agree.

| Project | Commit | Methods | Agree | No symbol |
|---|---|---|---|---|
| guzzle/guzzle | 7b2f29fe81dc | 679 | 679 | 0 |
| Seldaek/monolog | 10d85740180e | 1358 | 1358 | 0 |
| symfony/console | 23c8aae6d764 | 1931 | 1931 | 0 |
| rack/rack | df2f3f280437 | 771 | 737 | 34 |
| rails/thor | 33b9682da680 | 541 | 541 | 0 |
| rubocop/rubocop | 9c2bc8eb11e2 | 6546 | 6544 | 2 |
| square/okhttp | d2dd1806973f | 6727 | 6659 | 2 |
| JetBrains/Exposed | 1c8b1147fa19 | 4052 | 4047 | 1 |
| Kotlin/kotlinx.coroutines | 5f8900478a8e | 7228 | 7201 | 0 |

| Language | Methods | Agree | Share | Share of methods with a symbol |
|---|---|---|---|---|
| PHP | 3968 | 3968 | 1.0000 | 1.0000 |
| Ruby | 7858 | 7822 | 0.9954 (miss) | 1.0000 |
| Kotlin | 18007 | 17907 | 0.9944 (miss) | 0.9946 (miss) |

## Misses

- Ruby: 36 methods are singleton methods on a local (`def obj.x`). The dialect defines no symbol for them, so
  they have no signature.
- Kotlin: 97 functions with no body and a header on more than one line read its first line only. This includes
  an annotation on its own line. 3 functions have no symbol. No Kotlin signature differs in any other way.

## Sentinels

A sentinel in every literal form of Ruby and PHP reaches no signature (`TestRubyAndPHPSignaturesHoldNoLiteral`).

## Not measured

PHP functions outside a class. These projects are not a held-out pool: the Ruby `;` rule was corrected on them.

Truth is nikic/PHP-Parser 5.3.1 on PHP 8.3.14, Ripper of Ruby 2.6.10, and kotlin-compiler-embeddable 2.3.20.
