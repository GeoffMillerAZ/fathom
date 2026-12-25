# unused-exports link proof (LP2-126)

Each candidate with reason `none-found` had its export deleted by byte position. Every `.js` module then linked under Node 24.21.0 `vm.SourceTextModule`. No module was run. External specifiers were stubs. CommonJS modules were not linked.

| Project | Commit | Root | Licence | Candidates | Deleted | Linked before and after | Missing-export errors |
|---|---|---|---|---|---|---|---|
| Leaflet/Leaflet | ca31671f7cafa0edc1ec60619fc52ee15d65de2d | src | BSD-2-Clause | 91 | 0 | 71, 71 | 0 |
| moment/luxon | f427515a38f6a671f8de663e6bcc040ed81f114e | src | MIT | 24 | 24 | 24, 24 | 0 |
| lodash/lodash (branch es) | d85490ebfb8f49ddc1eab84892aa33a3ef547894 | . | MIT | 641 | 317 | 641, 641 | 0 |
| ramda/ramda | 18b27a4e1a1fb22b1c243d73797e8e2cf5a7ddfa | source | MIT | 460 | 460 | 370, 370 | 0 |

Limits:

- Leaflet proves nothing by deletion. `src` holds TypeScript files, so every candidate reads `unread-importer`. At its root one script reads `unreadable`, so the status is `unknown`.
- A root below `package.json` sees no package entry. This is why ramda `source` and luxon `src` report no `package-entry`.
- At the roots of luxon and ramda, HTML files give every candidate `unread-importer`.
- The first lodash run found 13 missing exports. The parser hid the word `default` inside braces. A test now covers it.
