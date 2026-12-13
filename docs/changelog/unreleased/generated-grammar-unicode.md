### Fixed

- Restore parsing of U+017F and U+212A in Emacs Lisp, GLSL, Jinja2, SQL and
  Swift where the grammar admits those characters. Diagnostics, syntax
  trees and extracted symbols may change in those contexts. The grammar
  lock is part of the embedded data digest, so each service extracts all
  files again on its first ingest.
