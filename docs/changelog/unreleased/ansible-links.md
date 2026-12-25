### Added

- `fathom-lang links` has an `ansible` family. It joins playbooks to imported playbooks, task files, variable files and roles, and `closure` and `paths` follow these links. A templated name, a collection name and a role that is not in the tree read `unknown`. A written path with no file reads `missing`. A file that a written import or include names is read whatever its name.
