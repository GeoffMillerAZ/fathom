; dialects/ruby/tags.scm — symbol + call queries for the wazero tree-sitter engine
; (internal.extractor.NewTSExtractor("ruby"), ADR-021 §4; LB-Q-ruby).

(module
  name: (_) @name) @definition.module

(class
  name: (_) @name) @definition.class

(method
  name: (_) @name
  body: (_)? @body) @definition.method

; def obj.x and def @obj.x: the method is named as written, `obj.x`, so a bare `each` never
; reads as a top-level method to the file resolver. An identifier that no local or parameter
; binds is a method call's result, and the engine drops its match (tsextract_locals.go).
(singleton_method
  object: [(identifier) (instance_variable)] @name.receiver
  name: (_) @name
  body: (_)? @body) @definition.method

; def self.x and def Const.x. `def Const.x` is defined only in Const's own body,
; where the class or module qualifies it: outside it (at top level, or in another class) the
; owner is Const, which no container names, so it is left out too (#364 B17).
(singleton_method
  object: (self)
  name: (_) @name
  body: (_)? @body) @definition.method

([(class
    name: (_) @_c
    body: (body_statement
      (singleton_method
        object: [(constant) (scope_resolution)] @_o
        name: (_) @name
        body: (_)? @body) @definition.method))
  (module
    name: (_) @_c
    body: (body_statement
      (singleton_method
        object: [(constant) (scope_resolution)] @_o
        name: (_) @name
        body: (_)? @body) @definition.method))]
 (#eq? @_o @_c))

; alias new old / alias_method :new, :old — the new name is the definition.
(alias
  name: (_) @name) @definition.alias

((call
  method: (identifier) @_m
  arguments: (argument_list . (simple_symbol) @name)) @definition.alias
 (#eq? @_m "alias_method"))

; attr_accessor :a, :b — one property per symbol argument. The definition is the symbol
; itself, not the call: N names sharing one node would nest in one another and lose their
; owner's qualification.
((call
  method: (identifier) @_m
  arguments: (argument_list (simple_symbol) @name @definition.property))
 (#any-of? @_m "attr_accessor" "attr_reader" "attr_writer"))

; define_method(:name) { ... } and define_method("name") { ... }. A string holding an
; interpolation ("#{attr}=") names a method only at run time, so it is left out (#364 B18).
((call
  method: (identifier) @_m
  arguments: (argument_list . [(simple_symbol) (string . (string_content) .)] @name)
  block: (_)? @body) @definition.method
 (#eq? @_m "define_method"))

; CONST = value
((assignment
  left: (constant) @name
  right: (_) @_rhs) @definition.constant
 (#not-match? @_rhs "^(Class|Module)\\.new"))

; Name = Class.new(...) / Module.new, and the same bound to a local (`app = Class.new`): the
; methods its block defines qualify under it.
((assignment
  left: [(constant) (identifier)] @name
  right: (call
    receiver: (constant) @_r
    method: (identifier) @_n)) @definition.class
 (#eq? @_r "Class")
 (#eq? @_n "new"))

((assignment
  left: [(constant) (identifier)] @name
  right: (call
    receiver: (constant) @_r
    method: (identifier) @_n)) @definition.module
 (#eq? @_r "Module")
 (#eq? @_n "new"))

; Calls: the method name of every call node, and every constant reference.
((call
  method: (_) @reference.call)
 (#not-any-of? @reference.call "alias_method" "attr_accessor" "attr_reader" "attr_writer" "define_method"))

(constant) @reference.call

; A bare identifier (`helper`: no receiver, no parentheses, no arguments) is a call unless it reads a
; local variable. The engine's locals rule (manifest queries.locals, locals.scm; LB-F254) keeps it
; only where no local of that name is in scope (the pattern's `(#set! is-not "local")`), as upstream's
; `[(identifier) (constant)] @name @reference.call (#is-not? local)` does; it leaves out the names
; upstream leaves out and the definers the call pattern above leaves out. A name another pattern
; takes (a method's own name, a call's method name, an @ignore below) is no bare call of its own.
; A bare `it` (Ruby 3.4) and `_1` to `_9` are a block's implicit parameter, a local read and
; never a call (#364 B19).
((identifier) @reference.call
 (#not-any-of? @reference.call "lambda" "load" "require" "require_relative" "__FILE__" "__LINE__"
   "alias_method" "attr_accessor" "attr_reader" "attr_writer" "define_method"
   "it" "_1" "_2" "_3" "_4" "_5" "_6" "_7" "_8" "_9")
 (#set! is-not "local"))

; Neither a call nor a local read: a setter's name (`def x=`), and a singleton method's name and
; object on a local (`def obj.x`, named whole by the singleton pattern above: the object is the local it is
; defined on, read in the scope around the def, not inside it).
(setter (identifier) @ignore)
(singleton_method name: (identifier) @ignore)
(singleton_method object: (identifier) @ignore)
