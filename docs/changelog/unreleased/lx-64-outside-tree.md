### Added

- The dependency reader's closed list of unknown codes gains `outside-tree`: the reader proved that no tracked file in the tree can supply the name, and makes no claim about what does. A build or a lockfile decides it. The result contract, boundary evidence and the CUE schema accept it, and a file carrying it never reads complete. No reader emits it yet, so every existing reading is unchanged.
