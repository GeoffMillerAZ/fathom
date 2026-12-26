### Added

- `fathom-lang delta` names the added, removed and changed symbols of two versions of a Go, Python, Java, Kotlin, TypeScript, JavaScript, bash or Markdown file (provisional). What it cannot compare reads `unknown` or is counted as a residual with its reason, and C# is not compared.
- `delta` also names changed CUE definitions, Dockerfile stages, Compose services, GitHub Actions jobs, Taskfile tasks, Kubernetes resources and Terraform blocks.
- `delta -schema` compares CUE files or folders and GraphQL schemas and calls a change breaking only with proof (provisional). What it cannot prove reads `unknown`.
- `delta -parameters` lists parameter changes of Python, JavaScript and TypeScript functions (experimental). A function that may be rebound or cannot be read reads `unknown` with its reason.
