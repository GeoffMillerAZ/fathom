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

## Output checks on 2027-01-01

`TestGraphPackageURLsOfTwoPins` reads the same two importing directories through
`closure`, `closure -brief` and `closure -rows`. Each returns one `x:npm:dep` node.
Two pins give the sorted URLs `pkg:npm/dep@1.0.0` and `pkg:npm/dep@2.0.0`.
Removing the second pin leaves the first URL and `package_withheld` containing
`unpinned`. The test also validates the row schema.

`newClosureReport` supplies the node objects in all three forms. The other
`Graph.Node` call in `graphLabel` supplies display text for DOT. `cycles` emits
component IDs and arcs, and `paths` emits endpoint IDs, arcs and a reachability
answer. Neither serializes an external node object. Package URLs belong to the
node object while the node ID retains the written target.

## Limits

The graphs are built from the recorded targets and versions, not from the source
trees. The reading does not prove that the readers find every site of a subject.
The record keeps one site for each importing directory and URL. It holds only
sites with a URL, so withheld reasons rest on fixtures. A node gathers the edges
of the whole graph read, including files that the walk did not reach.
