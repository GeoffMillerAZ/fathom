### Added

- Java, Rust, PHP and Jenkinsfile symbols carry `byte_fingerprint`, a byte-tier SHA-256 over their whole lines with line endings normalized (provisional). A span that holds a string or heredoc literal, or a value the literals rule withholds, reads `fingerprint_withheld: "withheld-scalar"`.
