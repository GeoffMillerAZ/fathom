# LX-74a independent preflight and reader campaign

Use the immutable subjects in T53's version 3 note and the listed fallback
only under its pin-resolution condition. The lane has used the public
development corpus only. All held material and output detail remain in the
operator's custody.

1. Install the locked CommonMark 0.31.2 tool locally with lifecycle scripts
   disabled. Verify the tarball against `commonmark.sha256`.
2. Supply the operator's manifest as a JSON array. Each object has
   `label`, the full commit `sha` and the local Git `root`. Run
   `python3.13 t53-operator-freeze.py MANIFEST CENSUS/frozen`. The
   metadata captures the commit, count and full frozen source digest.
3. Run `node t53-eligibility.cjs CENSUS preregistration.json SUPPLY DRAWS`.
   The instrument predicts each skip from the frozen bytes under ADR-021
   and LB-F10. It requires no product binary or guard adapter in preflight.
   Keep T53's fixed strata and report actual shortages. Run
   `node t53-proof.cjs prepare CENSUS preregistration.json DRAWS MUTATIONS`
   for A2–A5. The eligibility and preparation scripts read no candidate
   fingerprints. T53 permits the fixed A4 and A5 seeds separately from
   natural files. Relay only the aggregate dry verdict and wait for
   the foreman's release before invoking the reader.
4. When released, build the scratch reader adapter from the exact
   registered candidate and grade the public door output against the
   frozen native witnesses. In one invocation, pipe the original
   selection and then MUTATIONS into the adapter with `-held`.
   Split its saved output by the empty `case` value and run
   `node t53-proof.cjs grade CENSUS - ORIGINAL_OUTPUT MUTATIONS MUTATION_OUTPUT PRIVATE_CASES`. The case file is exclusive and mode 0600. The aggregate carries its SHA-256 and case count.
   A6's separate development compatibility replay is outside the
   held campaign. Report A1–A5 and K3 admission
   per subject and pooled. Apply H3's pooled 70 percent line and record
   predicted skips, mismatches in either direction, and M7 withholding by cause. Relay no source or
   per-file result detail.
