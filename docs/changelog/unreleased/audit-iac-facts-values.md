### Fixed

- A Terraform `required_providers` entry with no `source` now reports the implied `hashicorp/<name>` address as its inventory reference instead of the bare local name, and the built-in `terraform` provider is skipped in both the object and the string form.
- An override file (`override.tf`, `*_override.tf` and the `.tofu` spellings) read alone no longer reports managed resources: the read is incomplete with an unsupported-form unknown, decidable by plan.
- A Pulumi YAML `${list[0]}` no longer discloses the whole list as the attribute's value under values.
- A CloudFormation `Ref` to a `CommaDelimitedList` or `List<...>` parameter no longer discloses the default as a single string under values; the class stays defaulted.
- A Terraform `lifecycle.ignore_changes` entry with an index step, such as `tags["Name"]`, no longer reports the whole attribute as ignored under values; the class stays literal.
