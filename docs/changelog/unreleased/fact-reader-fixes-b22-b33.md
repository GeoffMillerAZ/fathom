### Fixed

- Dockerfile ENV and ARG values whose only `$` sits inside single quotes or after the escape character read as literal, not as an expression with value-unavailable (B22).
- A backslash inside a single-quoted Dockerfile ENV or ARG value is kept literally, so `ARG V='C:\'` is the value `C:\` (B23).
- A services-level Compose merge key (`<<: *anchor`) is no longer a `ComposeService` named `<<`; the merged configuration stays disclosed (B24).
- A Kubernetes object with only `metadata.generateName`, or a List item the reader cannot key, marks the standalone read incomplete with an `unsupported-source-shape` unknown instead of reading complete without its image and reference edges (B25). The links view uses the written kind to narrow which targets the dropped object could name.
- A parsed Helm `define` reports its own line instead of line 1 (B26).
- Workloads and containers in a Helm `templates/*.yaml` keep their source lines after a whole-line multi-line action (B27).
- Helm values apply YAML merge keys: `web: {<<: *base}` declares `web.replicas` and `web.image`, never a `web.<<` key (B28).
- A workflow step `uses: docker://IMAGE` links to the cross-file build-push-action step that pushes IMAGE (B29).
- A Terraform output reading an attribute through a splat (`x[*].password`, `x.*.password`) names that attribute in its reads, so an unmarked output exposing a sensitive attribute is judged (B30).
- A CloudFormation `Fn::Sub` variable-map name no longer yields a `sub` reference to a resource of the same name (B31).
- A Markdown fragment link above the first heading is attributed to no section (B32).
- An `<a href>` inside an HTML comment in Markdown is no longer reported as a link (B33).
