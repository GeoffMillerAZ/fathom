LP2-248 verdict: PASS

# LP2-248: every verb has a statement

`fathom-lang` dispatches 61 verbs, `version` included. 18 have a shipped view. 43 are in `verbs_without_view`. `neighbors` and `pathrefs` are planned views and no verb.

`treedelta` moved from planned to shipped. Its needs lost `signature`, `refline` and `links`. The verb and `pkg/lang/view` read none of the three. `-graph` builds the graph from dependencies only. The symbol trace reads fingerprints and lines, not declaration signatures or reference positions.

Changed `treedelta` cells: `helm`, `ceiling` to `unmeasured`. The ceiling came from `links`. No reading raised a cell, and no cell became partial or proven.

`TestCapabilitiesNamesEveryVerb` holds the list to the dispatch table and fails on three planted cases.
