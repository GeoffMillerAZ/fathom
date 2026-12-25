### Changed

- A TypeScript or JavaScript signature keeps the type parameters and type arguments that follow a name, `)` or `]`. A `<` still cuts where an expression can start, since it can open JSX text there. Quoted text stays masked.
- A TypeScript declaration without a body (an overload, an interface or abstract method, a declared function) has a signature that runs to its end, not only its first line. Indexed files are extracted again.
