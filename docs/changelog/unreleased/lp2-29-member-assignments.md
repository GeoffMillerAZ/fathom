### Changed

- The JavaScript and TypeScript reader lists two more assignments of a function or class at module scope. `module.exports = ...` is named by the value's own name, or `default`. An assignment to a longer member path such as `a.b.c = ...` is named by its last property. These symbols have no fingerprint, so `delta` does not compare them.
