Lane eng-typed (issue #363; the integrator numbers the bump). B3: a Java reference written on a
declaration's own lines above its name (an annotation, a return type) is attributed to that
declaration, not to the definition enclosing it, and a top-level class's annotation is no longer
dropped. B4: a Java package
annotation is no longer the package of the file's symbols. B7: a C# record struct is
CSharpStruct. B16: a Kotlin definition
inside an init block is a local and emits no symbol. Every file fingerprinted before holds the old
extraction.
