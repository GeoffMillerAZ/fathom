### Changed

- The Java dialect now emits a symbol for each constant declared in an interface or annotation type, and for each element of an annotation type. `outline`, `at`, `find` and `delta` see them. A constant is a `JavaField` and is named as a class field is. An element is a `JavaMethod` named `Annotation.element`. Java files are extracted again.
