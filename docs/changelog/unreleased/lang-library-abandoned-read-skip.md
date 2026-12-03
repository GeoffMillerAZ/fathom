### Breaking

- A read that passes its deadline now reads `Skipped` `read-deadline` (`lang.SkipDeadline`, a new member of the skip reasons), beside `Incomplete` and the unchanged `read-deadline:` note; it was `Skipped` "", so a `pkg/lang` caller or a `fathom-lang extract` reader that took `Skipped == ""` to mean "a dialect read this file" read an abandoned file as read. Affected: a caller that switches exhaustively on `Result.Skipped`. Migrate: handle `read-deadline` wherever you handle a skipped file. The deadline itself (30 seconds, lowerable only) is unchanged.
