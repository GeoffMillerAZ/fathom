# LP2-22: byte-tier fingerprints

Dialects covered: java, jenkinsfile, php, rust. `TestFingerprintBytesDialects` holds the list. The rule is level L3
or L4, span proven and structural fingerprint unmeasured. Terraform and Dockerfile read their fingerprint as
not-applicable and get no value.

Mutation: `TestFingerprintBytesChangesOnSingleTokenMutation` changes one token in one fixture per dialect, three
ways each. All 12 mutations changed the value, a share of 1.000. This is a fixture check, not a corpus reading.

Secrets: `TestSeededSecretsAcrossVerbs` plants unbound literals in functions of all four dialects and matches the
digest of every whole-line run that holds a seed. No verb prints one.

Limit: a span is withheld when it may hold a string, char or heredoc literal, so most functions with a string get no
value. Numbers and comment text are still hashed. The digest is unkeyed, so anyone holding a candidate span can test
it.
