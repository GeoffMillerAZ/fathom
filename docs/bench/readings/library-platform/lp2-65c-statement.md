# LP2-65c: an SBOM in an in-toto Statement

## Question

Does `sbom -statement` write an in-toto v1 Statement that the reference package accepts, with each subject digest equal to an outside SHA-256, and does it refuse a Statement it cannot make whole?

## Method

`calibration/oracles/lang-library/lp2-65c/validate.py` reads 20 fixture Statements dumped by `TestDumpStatementFixtures`. It checks each one with `in-toto-attestation==0.9.3`, compares the subject paths and digests with `hashlib`, and runs one seeded fault per required field. `TestStatementsPassReferenceValidator` checks that the Go writer produces the bytes the reference accepted. `TestWriteStatement` and the `sbom` tests check the predicate, the refusals and the credential path.

## Result

| Measure | Count | Bar |
|---|---|---|
| Statements accepted by the reference | 20 | 20 |
| Subjects with outside-equal digests | 390 | 200 |
| Seeded faults rejected | 6 of 6 | one per required field |
| Faults caught by the reference | 5 | |
| Faults caught by the local name check | 1 (`subject.name`) | |

## Limits

The subjects are fixture bytes, not a pinned corpus, so the bar holds on 20 fixtures and not on 20 repositories. The reference package accepts a subject with a digest and no name, so the name check is local. The Statement is unsigned, and no DSSE envelope is written.
