LP2-189 verdict: MISS

# LP2-189: method signatures for Ruby, PHP and Kotlin

PHP agrees on every method. Ruby and Kotlin miss the mark of 1.000 on projects held out for this last reading.

## Last reading

Kotlin functions without a body now show their whole header. Ruby `def obj.x` on a local, a parameter or an
instance variable now has a symbol. A Kotlin function of an object expression inside an `init` block had no
symbol, which was the cause of the 3 in the first reading, and now has one.

The three Ruby and three Kotlin projects were chosen and pinned before their first run. Nothing was changed
after it. The comparison and the parsers are those of the first reading. PHP was not read again.

| Held-out project | Commit | Methods | Agree | No symbol |
|---|---|---|---|---|
| jekyll/jekyll | 97c3bdc822df | 1073 | 1072 | 0 |
| ruby-grape/grape | 93e5263367d1 | 598 | 598 | 0 |
| fastlane/fastlane | 9da0c9fff1c8 | 7026 | 7020 | 6 |
| InsertKoinIO/koin | 992804d6198c | 1861 | 1861 | 0 |
| arrow-kt/arrow | cf5933928bb9 | 5564 | 4972 | 506 |
| ktorio/ktor | 9e23fdd59899 | 16121 | 16008 | 28 |

| Language | Methods | Agree | Share | Share of methods with a symbol |
|---|---|---|---|---|
| PHP (first reading) | 3968 | 3968 | 1.0000 | 1.0000 |
| Ruby | 8697 | 8690 | 0.9992 (miss) | 0.9999 (miss) |
| Kotlin | 23546 | 22841 | 0.9701 (miss) | 0.9926 (miss) |

Misses, none repaired:

- Ruby: 1 empty method written on one line keeps its `end`. 4 methods of one file that holds long escaped strings
  have no symbol, cause not read. 2 are `def x.y` where `x` is a method call, which gets no symbol.
- Kotlin: 506 functions of arrow have a function type as receiver and no symbol. Corrected 2026-12-25 by LP2-246: they sit in one
  file that passes the memory limit of the grammar and reads incomplete, and the receiver is not the cause. 28 of ktor have no symbol, cause
  not read. 146 headers lack their `context(...)` clause. 25 headers lack the annotations before them.

### Development data

The projects of the first reading, read again. They were used to repair the causes and do not count.

| Project | Commit | Methods | Agree | No symbol |
|---|---|---|---|---|
| rack/rack | df2f3f280437 | 771 | 765 | 1 |
| rails/thor | 33b9682da680 | 541 | 541 | 0 |
| rubocop/rubocop | 9c2bc8eb11e2 | 6546 | 6545 | 1 |
| square/okhttp | d2dd1806973f | 6727 | 6727 | 0 |
| JetBrains/Exposed | 1c8b1147fa19 | 4052 | 4052 | 0 |
| Kotlin/kotlinx.coroutines | 5f8900478a8e | 7228 | 7228 | 0 |

The 2 without a symbol are `def Const.x` outside Const's own body. The other 5 of rack are empty one-line
`def obj.x(*) end` methods that keep their `end`.

## First reading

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
