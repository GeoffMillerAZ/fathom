### Changed

- The capability `fingerprint` for bash now reads `proven`, for functions only, so `delta` on shell scripts answers `proven`. Bash functions no longer carry the byte fingerprint that dialects without a proven structural fingerprint take. A function the token reader cannot read still has no fingerprint and counts as unread.
