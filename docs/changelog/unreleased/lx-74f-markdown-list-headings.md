### Changed

- The standalone library's Markdown reader no longer withholds a whole file because a heading sits in a list. A
  heading held in a list reads `fingerprint_withheld: "container-heading"`. A section whose lines hold the first line
  of such a list keeps `no-exact-node`. Every other document section gains its written range and fingerprints. A
  heading in a block quote still withholds the whole file.
- The Markdown delta answers a section around a heading held in a list only where that heading changes no heading
  path, name group or ancestor. Every other section in such a file is counted under a residual reason. That proves
  less than answering the sections whose identity depends on whether list headings count.
