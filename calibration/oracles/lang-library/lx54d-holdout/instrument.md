# LX-54d development and operator replay

Use CPython 3.13.16, the candidate's Go toolchain and the pinned Python
grammar. Run from a scratch tree. The held inputs and both the dry
and reader invocations belong to the independent operator. Follow
T48 H1–H4, T49 and T52 for custody, release and stopping conditions.

1. Use the exact ruled repositories and pins. For each subject run
   `python3.13 native_history.py freeze REPO PIN COUNTS/SUBJECT-input.json`.
   Save input digests before sampling. Build the native grammar
   acceptance adapter from `grammar.go` under an underscore-prefixed
   folder in the checkout's ignored `workspace/` into `COUNTS/grammar`.
   It checks both historical sides and seeded inputs without calling
   the reader. Run `python3.13 grammar-control.py COUNTS/grammar`
   to verify a CPython-accepted grammar refusal and its residual.
2. Run `python3.13 seed_context.py COUNTS CORPUS SEEDS --subjects SUBJECT ...`.
   The directory named SEEDS must be new. Seed 54 and the four
   20-target allotments are fixed. Run the synthetic tests with
   `python3.13 -B -m unittest -v test_seed_context test_written_occurrences`.
3. Run `python3.13 prepare.py COUNTS CORPUS WITNESSES --grammar COUNTS/grammar --seed-dir SEEDS --subjects SUBJECT ...`,
   then `python3.13 native_preflight.py WITNESSES --floor-results-only`.
   The historical pool is exhaustive. The preflight checks the pooled
   B1 counts, all four shape counts, B2 context floor and H4 exclusion
   rate. Native skip predictions are derived from the frozen bytes.
   For T60, freeze conditional writes from the native syntax tree. A
   written module assignment nested in control flow supplies a blocking
   occurrence of its authored identity. It has no admitted span and
   cannot produce a delta entry. P3 counts it together with any direct
   write of the same identity. The native repeat controls verify 2/2
   and 2/1 without consulting the reader. A written shared target also
   supplies a withheld occurrence. When an identity loses its kind,
   an independently known same-name occurrence with incomplete context
   blocks the entry. Count the native kind-boundary endpoints by side.
   Revisions with a skipped side and seed attempts that would be skipped
   leave the offered populations and are counted by reason. Store the digests of both the witness archive and seeded receipt.
   The reader remains unused at this step. An unmet floor is inconclusive.
4. When released, copy `grade.go`, `grade_test.go`, `refusal_test.go` and `skip_test.go` into a scratch
   package under the checkout's ignored `workspace/` and run the B5
   tests. Build the grader from the exact candidate. Invoke it once
   with `WITNESSES PRIVATE_CASES` and retain stdout and stderr in custody.
   It compares skip predictions in both directions. The case file is
   written exclusively at mode 0600. The aggregate records its digest and
   count, with no per-file findings. It compares
   the public reader's extraction and delta view with native witnesses
   and tracks product entries and any extract errors for native-refused
   cases separately. The B8 endpoints of emitted entries, equal
   comparable pairs and disjoint residuals account for the denominator.
   Relay only the approved aggregate by bar. Do not relay the raw witnesses.
