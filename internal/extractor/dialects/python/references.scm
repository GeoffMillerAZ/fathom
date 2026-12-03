; dialects/python/references.scm — the file resolver's references (LB-F74;
; vocabulary in internal/extractor/tsrefs.go), compiled apart from tags.scm
; and imports.scm (TSExtractor.ExtractFileSpecs).
;
; Every identifier and dotted attribute path outside a call's own text: a
; type hint, a base class, a value passed or assigned, an isinstance target,
; `pkg.mod.Name` through `import pkg.mod`. The extractor keeps only those
; whose head an import binds (and, in a file with `from m import *`, those
; starting with an upper case letter), so a local, a parameter or an
; attribute of self never reaches the store. Python re-exports by binding: a
; module's own imports are its attributes, which the resolver follows
; (internal/fusion/exports.go), so there is no @export capture here.
(identifier) @ref.name
(attribute) @ref.name

; Not references of their own: an attribute's name (`pm.helper`'s helper)
; and a keyword argument's label.
(attribute
  attribute: (identifier) @ref.not)

(keyword_argument
  name: (identifier) @ref.not)

; A name a function or lambda binds -- a parameter, a local assignment's
; target, a for target -- is local to it and to the functions inside it, so
; a use there of the same name is no reference to an import (#364 B9).
[(function_definition) (lambda)] @ref.scope

(parameters (identifier) @ref.local)
(lambda_parameters (identifier) @ref.local)
(default_parameter name: (identifier) @ref.local)
(typed_parameter (identifier) @ref.local)
(typed_default_parameter name: (identifier) @ref.local)
(list_splat_pattern (identifier) @ref.local)
(dictionary_splat_pattern (identifier) @ref.local)
(assignment left: (identifier) @ref.local)
(augmented_assignment left: (identifier) @ref.local)
(for_statement left: (identifier) @ref.local)
