# LP2-215 build contexts do not borrow services

LP2-215 verdict: PASS

`TestBuildContextDoesNotBorrowServices` builds 16 seeded layouts of two to four
build directories with a root and nested Compose files. Every file of every
layout is the changed file once. The reverse closure equals a brute join of
contexts and copy sources, with 0 extra and 0 missing nodes. `ShortestPath` and
the forward closure of each service agree with the same join. Before the fix
both reported services that do not copy the changed file.

`TestBuildArcsEqualJoinedNativeRecords` passes on its fixtures. Its corpus part
did not run, because no checkouts or native record were at hand.

The forward closure follows the same rule as the reverse one: a service a copied
file declares is listed, and its own build context is not followed.
