# LP2-54e: Go standard-library routes against go/types

LP2-54e verdict: PASS

## Bar

Set by the plan row. Against `go/types` over at least three pinned subjects with at least 100 native registrations, plus at least 30 calls of the same names on other router types: precision 1.000, recall published with the unresolved share, zero other-router calls reported.

## Method

`calibration/oracles/lang-library/lp2-54e/oracle.go` loads the packages and test packages of one subject that write the name `Handle` or `HandleFunc`, with `go/packages`, for linux and for darwin. A native registration is a use that the type checker resolves to `http.Handle`, `http.HandleFunc` or one of the two `http.ServeMux` methods. Any other use of the two names is another callee. A site matches when the file, byte span and row are equal, the literal state agrees, and a printed pattern and method equal the native literal. A site that reads `unresolved` is not a reported route.

Subjects are pinned in `subjects.json` beside the program. They were fetched into a temporary folder and none was sampled. golang/build, golang/pkgsite and tailscale/tailscale are there for native registrations. go-chi/chi and gorilla/mux are there for other routers. Toolchain go1.27.4, and go1.27.5 for tailscale/tailscale, on darwin/arm64 with `CGO_ENABLED=0`.

```sh
CGO_ENABLED=0 go run ./calibration/oracles/lang-library/lp2-54e/oracle.go SUBJECT_DIR
```

## Result

| Subject | Native | Not literal | Reported | Matched | Unresolved native | Other calls | Other calls reported |
|---|---:|---:|---:|---:|---:|---:|---:|
| golang/build | 101 | 7 | 100 | 100 | 1 | 11 | 0 |
| go-chi/chi | 3 | 0 | 3 | 3 | 0 | 24 | 0 |
| gorilla/mux | 0 | 0 | 0 | 0 | 0 | 89 | 0 |
| golang/pkgsite | 36 | 21 | 36 | 36 | 0 | 4 | 0 |
| tailscale/tailscale | 163 | 6 | 163 | 163 | 0 | 23 | 0 |
| total | 303 | 34 | 302 | 302 | 1 | 151 | 0 |

Precision is 1.000. Recall is 0.997 (302 of 303). The unresolved share of native registrations is 0.003 (1 of 303). No native registration is missing without a site. The one unresolved registration is on a field of a struct that another file declares.

Of the 151 other calls, 89 are on `mux.Router` of gorilla/mux, 24 on the chi routers, 18 on a tailscale debug handler and 20 on other types. Each reads `unresolved`.

In the output of the judged files, 161 sites are `unresolved`. 160 of them are other callees, called or not, and 1 is a native registration. So an `unresolved` site is weak evidence of a hidden mux in these subjects.

## Not judged

- The engine reports 10 more sites in files that neither load typed: 8 in tailscale and 2 in pkgsite. They have no native verdict.
- The loader reported directories with no Go file for a system and two nested modules. It reported no type error in a loaded file.
- 11 of the native uses that are not literal are method values, all in pkgsite. They read `computed`.
- No subject has a `withheld` site. Unit tests cover the withheld patterns, dot imports, aliases and shadowed names.
- Recall depends on how a project keeps its mux. A project that shares one mux field between files would read `unresolved` far more often than these subjects.
- `http.DefaultServeMux`, `new(http.ServeMux)`, a function result, an element and a promoted method are not followed. They read `unresolved`.
