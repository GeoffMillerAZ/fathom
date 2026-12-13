### Changed

- The standalone library's Markdown reader no longer withholds a whole file because a heading sits in a list, in
  eligible files: those with no other reason to withhold the whole file. A file whose headings include one in a block
  quote, or one not written as an ATX line, is still withheld whole. That covers a setext heading, and the key lines
  of a front matter block the reader does not recognize (a changeset file with quoted keys). In an eligible file, the list shape that was
  withheld now has exact sections: a heading held in a list reads `fingerprint_withheld: "container-heading"`, a
  section whose lines hold the first line of such a list keeps `no-exact-node`, and every other document section
  gains its written range and fingerprints.
- The Markdown delta answers a section around a heading held in a list only where that heading changes no heading
  path, name group or ancestor. Every other section in such a file is counted under a residual reason. That proves
  less than answering the sections whose identity depends on whether list headings count.
