### Changed

- The TypeScript and JavaScript dependency reader (`deps`, `closure`, `affected`, `needs`, `unused-exports`) reads package imports in a tree with symbolic links, pins versions from `pnpm-lock.yaml` and `yarn.lock`, and adds an implied import of the JSX runtime to a file that holds JSX. A `jsxImportSource` setting no longer stops files without JSX.
