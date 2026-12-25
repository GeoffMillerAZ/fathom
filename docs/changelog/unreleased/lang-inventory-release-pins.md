### Added

- `fathom-lang inventory` lists the versions that Flux and Argo CD objects pin: HelmRelease chart versions, the `ref` of OCIRepository and GitRepository, and `targetRevision` of Application and ApplicationSet. New input kinds are `oci-artifact` and `git-source`. A templated or unreadable value reads `unknown`. A repository URL is printed without its user, query and fragment.
