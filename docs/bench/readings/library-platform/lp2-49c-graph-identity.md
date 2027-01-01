LP2-49c verdict: PASS

# LP2-49c: package identity on external graph nodes

## Method

`TestGraphPackageURLsAgreeWithNativeRecord` reads the native record of LP2-49b.
For each subject it builds a graph with one file for each recorded read and takes
the external nodes. The URLs of a node, decoded to name and version, must equal
the set the native tool gave for that target. The node must withhold nothing. A
node with a site the native tool did not read is excluded. Cargo has no URL from
the reader, so it is not graded.

## Result

The bar is 50 agreeing nodes over three subjects in each ecosystem.

| Ecosystem | Nodes | Agree | Disagree | Excluded | Nodes with two or more URLs | Subjects |
|---|---|---|---|---|---|---|
| go | 493 | 493 | 0 | 36 | 1 | 4 |
| npm | 145 | 145 | 0 | 16 | 0 | 6 |

## Source replay on 2027-01-01

`TestGraphPackageURLsFromReaders` read 368 files at the exact eight clean
LP2-49b revisions with `deps.Reader.ReadFiles`. All 546 Go and 161 npm records
matched the external edge at the recorded file, line, target, version and
full package URL. The graph built from these files reproduced the table
above. Both tests check the exact sorted URLs, including subpaths, before
comparing the decoded names and versions with the recorded native answers.

Place clean checkouts named by `subject` in one directory using the revisions in
`calibration/oracles/lang-library/lp2-49b/subjects.json`. The subjects are
axios, caddy, cli, hugo, nest, pdfjs, prometheus and stylelint. Run

```sh
FATHOM_DEP_PACKAGE_CHECKOUTS="$checkouts" go test -race -count=1 -v ./pkg/depgraph/compose -run '^TestGraphPackageURLs'
go test -race -count=1 ./cmd/fathom-lang -run '^TestGraphPackageURLs'
```

## Output checks on 2027-01-01

`TestGraphPackageURLsOfTwoPins` reads the same two importing directories through
`closure`, `closure -brief` and `closure -rows`. Each returns one `x:npm:dep` node.
Two pins give the sorted URLs `pkg:npm/dep@1.0.0` and `pkg:npm/dep@2.0.0`.
Removing the second pin leaves the first URL and `package_withheld` containing
`unpinned`. The test also validates the row schema.

`TestGraphPackageURLsGoModules` reads two Go modules whose manifests and
payload sums pin different versions of the same dependency. Both URLs,
including the `#api` subpath, appear in order on one external node.
`TestGraphPackageURLsNamedRoots` keeps a URL on the left root and an
`unpinned` reason on the right for the same npm target. Removing the
package metadata copy in `Graph.merge` made both assertions fail.

`newClosureReport` supplies the node objects in all three forms. The other
`Graph.Node` call in `graphLabel` supplies display text for DOT. `cycles` emits
component IDs and arcs, and `paths` emits endpoint IDs, arcs and a reachability
answer. Neither serializes an external node object. Package URLs belong to the
node object while the node ID retains the written target.

## Limits

The offline test reconstructs edges. The source replay covers the recorded
representatives and reuses the native answers. It does not rerun the package
managers or establish recall over entire projects. The record keeps one site
for each importing directory and URL. Withheld reasons rest on fixtures. A node gathers the edges
of the whole graph read, including files that the walk did not reach.
