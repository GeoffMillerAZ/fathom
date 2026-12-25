LP2-205 verdict: PASS

`affected PATH` against the file nodes of `closure -reverse -kinds deps PATH`, the kinds `affected` follows there. "Marked" counts widened files with `reached`.

| Project at commit | PATH | core | widened | marked | closure files | extra | missed |
|---|---|---|---|---|---|---|---|
| pallets/flask at 49943b5a | src/flask/json/tag.py | 2 | 223 | 74 | 76 | 0 | 0 |
| honojs/hono at 4e045df8 | src/utils/url.ts | 1 | 546 | 168 | 169 | 0 | 0 |

Core plus marked equals the closure files in both cases. In the first, `src/flask/sessions.py` is marked and `.editorconfig` is not. A rerun of `affected` is byte-equal.
