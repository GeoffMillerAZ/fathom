### Added

- Go templates read as the `go-template` dialect: `.gotmpl` and `.gohtml` always, `.tmpl` and `.html` when the file holds a Go action. `define` and `block` are symbols, `template` calls are references, and the syntax verdict is that of `text/template/parse`. Helm chart templates read as before.
