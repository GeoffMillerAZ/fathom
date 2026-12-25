LP2-158 verdict: PASS

# Go template define and block end lines

Date: 2026-12-25. Oracle: `text/template/parse`. The text from a define or block action through its end action must parse alone as the same name.
Sample rule: every `.tpl`, `.tmpl`, `.gotmpl`, `.gohtml`, `.html`, `.yaml`, `.yml` and `.txt` file at the pinned commit that holds a define or block.
Script: `calibration/oracles/lang-library/lp2-158/fetch.sh`.

| Project | License | Commit | Files that parse | Refused files | Defines and blocks | Parse alone |
|---|---|---|---|---|---|---|
| argoproj/argo-helm | Apache-2.0 | 83cd425b64182c12afa8a0b7ffcb9b2ac4fc38dd | 7 | 0 | 106 | 106 |
| bitnami/charts | Apache-2.0 | 1cadd10cd52ce1632757576bd206901daa566e74 | 173 | 0 | 2794 | 2794 |
| prometheus-community/helm-charts | Apache-2.0 | 7c50feef89cc0fbba60fdb27cdef746fe1b481f9 | 48 | 1 | 415 | 415 |

- Agreement: 3315 of 3315, 1.000. Every define and block symbol of a file that parses has an end line.
- Not counted: two define spellings in `charts/jiralert/values.yaml` of helm-charts. They sit inside a string literal, so they are not actions.
- Seeded files in `internal/extractor/testdata/lp2-158`: 1.000, with hand-written first and last lines.

## Not proven

- A file the template parser refuses keeps its symbols and no end line.
- The HTML symbols of an `.html` file are read by the HTML reader and are not graded here.
- The three projects are Helm charts. Web page templates are covered by the hand-written files only.
