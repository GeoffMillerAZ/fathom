### Changed

- Java constants in interfaces and annotation types and annotation elements are now symbols, and Java files are extracted again.
- JavaScript and TypeScript namespaces, pattern bindings and more module-level assignments are now symbols. Re-extract indexed files.
- Ruby, PHP and TypeScript signatures are cut at the first literal and keep type parameters, and indexed files are read again.
- Dockerfile stages, Helm values and charts, Kubernetes containers, proto blocks and nginx files now have correct line ranges. Re-extract indexed Dockerfiles and charts.
- Java files that annotate varargs no longer read a syntax error.
- C# fingerprints and ranges read `>>`, extension blocks, namespaces and attribute lists after a `#region` line correctly.
