### Fixed

- Dockerfile `ENV` and `ARG` values, merge keys, Terraform splats, CloudFormation `Fn::Sub` names, Helm line numbers and Markdown links are now read correctly. Kubernetes objects with no name read incomplete.
- Some false symbols, calls, references and tests are fixed, from shadowed names in Go and Python, versioned Go imports, Java annotations and escaped JavaScript and TypeScript test titles. Other cases in these and other languages are fixed too, such as Kotlin `init` blocks, but not every false result.
- Go symbol lines and calls in generated files with `//line` directives now point at the physical line, and Go services run the typed pass again once.
- A Go function that uses a table of functions now has an edge to it, so who-calls and test selection reach those functions.
- Emacs Lisp, GLSL, Jinja2, SQL and Swift parse U+017F and U+212A again, and every service extracts all files once.
- Python annotations followed by a comparison chain now parse, and every service reads its files again once.
- SQL procedures and functions are each named once, and a `RETURNS TABLE` column is no longer a symbol. Re-extract indexed `.sql` files.
- Shell files list every function body shape, and one the reader rejects reads incomplete. Compose services end after their last line, and TypeScript call signatures read their full range while interface accessors give no exact span.
- C# and C++ end lines, YAML multi-line values and modern TypeScript syntax are read correctly, and indexed TypeScript and Markdown files are extracted again.
- A cut `.proto` file no longer hangs `fathom conserve` and reports, and a hostile `.cue` file no longer overflows the stack at ingest.
- SCIP indexes under symlinked directories keep their identity, and TypeScript object-literal properties no longer become typed edges to a same-line variable.
- Compiling document selectors no longer wastes allocations.
- An MSBuild `ProjectReference` with a wildcard, property or condition is no longer stated as a definite edge.
- A Go test file with its own `init` no longer hides what the product files run at start-up.
- Protobuf files with `import option`, `local`, `export` or commented `extensions` are read.
