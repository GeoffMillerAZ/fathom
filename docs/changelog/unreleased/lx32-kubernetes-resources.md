### Added

- `iac.ReadFile` and `fathom-lang resources` read Kubernetes YAML block-mapping document and
  flat List item identities, attributes, value classes and source spans.
  `-values` discloses a fixed list of structural attributes. Secret and
  ConfigMap data, environment values, command arguments and annotations
  remain withheld.

- Flow-style Kubernetes YAML roots report `unsupported-form`. Image references outside the admitted grammar retain an unknown and empty image fields.
