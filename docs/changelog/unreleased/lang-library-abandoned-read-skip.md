### Breaking

- A read that passes its deadline now reads `Skipped` `read-deadline` (`lang.SkipDeadline`, a new member of the skip reasons), beside `Incomplete` and the unchanged `read-deadline:` note; it was `Skipped` "", so a `pkg/lang` caller or a `fathom-lang extract` reader that took `Skipped == ""` to mean "a dialect read this file" read an abandoned file as read. Affected: a caller that switches exhaustively on `Result.Skipped`. Migrate: handle `read-deadline` wherever you handle a skipped file. The deadline itself (30 seconds, lowerable only) is unchanged.

### Fixed

- The dependency reader states an abandoned pack read as `read-limit` (decidable by observation), never `parse-error`. `fathom-lang links` and `inventory`, and `view.ReadTree` (so `fathom-lang find`), list an abandoned file under `skipped` with reason `read-deadline` instead of `unreadable`, and the tree read still reads incomplete; a Kubernetes reference whose target may sit in an abandoned YAML file still reads `unknown`, `unreadable`.
