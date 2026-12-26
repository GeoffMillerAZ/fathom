LP2-246 verdict: PASS

# LP2-246: no Kotlin function or Ruby method is left out in silence

This is a repair, not a third reading. The twelve projects of LP2-189 are development data here, at the same
commits, with the same parsers and comparison. LP2-189 stays closed below its bar and the signature cells of
Kotlin and Ruby stay partial.

"Silent" is a method with no symbol in a file that reads complete and is not skipped.

The "after" columns are one run of all twelve with the reader at commit `c7f098d11e2c`, which holds the last fix
to how raw strings close.

| Project | Methods | Agree before | Agree after | No symbol before | No symbol after | Silent before | Silent after | Header differs before | Header differs after |
|---|---|---|---|---|---|---|---|---|---|
| jekyll/jekyll | 1073 | 1072 | 1073 | 0 | 0 | 0 | 0 | 1 | 0 |
| ruby-grape/grape | 598 | 598 | 598 | 0 | 0 | 0 | 0 | 0 | 0 |
| fastlane/fastlane | 7026 | 7020 | 7022 | 6 | 4 | 2 | 0 | 0 | 0 |
| InsertKoinIO/koin | 1861 | 1861 | 1861 | 0 | 0 | 0 | 0 | 0 | 0 |
| arrow-kt/arrow | 5564 | 4972 | 5058 | 506 | 506 | 0 | 0 | 86 | 0 |
| ktorio/ktor | 16121 | 16008 | 16093 | 28 | 28 | 13 | 0 | 85 | 0 |
| rack/rack | 771 | 765 | 771 | 1 | 0 | 1 | 0 | 5 | 0 |
| rails/thor | 541 | 541 | 541 | 0 | 0 | 0 | 0 | 0 | 0 |
| rubocop/rubocop | 6546 | 6545 | 6546 | 1 | 0 | 1 | 0 | 0 | 0 |
| square/okhttp | 6727 | 6727 | 6727 | 0 | 0 | 0 | 0 | 0 | 0 |
| JetBrains/Exposed | 4052 | 4052 | 4052 | 0 | 0 | 0 | 0 | 0 | 0 |
| Kotlin/kotlinx.coroutines | 7228 | 7228 | 7228 | 0 | 0 | 0 | 0 | 0 | 0 |

## Remaining differences

All are methods with no symbol in a file that says why.

- arrow, 506: one file reaches the grammar module's memory limit of 64 MiB and reads incomplete
  (`module-memory-limit`). Its function type receivers are not the cause. Such a receiver has a symbol in a file
  that fits.
- ktor, 15: one file is skipped as `binary`.
- ktor, 13: the grammar loses the declaration. The file reads incomplete (`syntax-error`). 9 ktor files read so.
  No file of the other Kotlin projects does.
- fastlane, 4: one file with long escaped strings is skipped as `generated`.

## Causes repaired

- Ruby `def x.y` where `x` is a method call, and `def Const.x` outside Const's body, have a symbol named as written.
- A Ruby method with no body on one line no longer shows its `end`.
- A Kotlin header starts at its first annotation or `context(...)` clause.
- A Kotlin `fun` that the grammar read as a name, left in an error or read as an anonymous function with a name
  now makes the file read incomplete.

## Checked

`outline` marks such a file `incomplete`. `find` lists it as skipped and exits with its incomplete error. `delta`
reports `partial-input`. These three were run by hand on a file of the lost kind.

The incomplete mark covers the three shapes of loss seen here. Another shape could still be lost in silence.
