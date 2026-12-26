### Fixed

- A Kotlin file in which the grammar loses a function now reads incomplete with `syntax-error`. A Kotlin signature starts at its annotations and `context(...)` clause. Ruby `def call.x` and `def Const.x` outside its body are now methods, and an empty one-line Ruby method no longer shows `end`.
