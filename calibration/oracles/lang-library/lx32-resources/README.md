# LX-32 resource replay

Run the LX-21 pinned subject preparation first. Its proof directory supplies
the six verified checkouts, their scoped pins, the kubectl binary and checksum,
the image reference oracle, and the native YAML file-selection adapter. The
comparator's first argument is a directory whose lx21 subdirectory holds those
artifacts. Use PyYAML 6.0.4, the pinned kubectl 1.36.1 and an ignored scratch
directory for materialized corpus inputs and the result.

    (cd calibration/oracles/lang-library/lx32-resources && "$PYTHON" -B -m unittest -v test_compare)
    go build -o "$SCRATCH/fathom-lang" ./cmd/fathom-lang
    "$PYTHON" -B calibration/oracles/lang-library/lx32-resources/compare.py \
      "$ARTIFACTS" "$SCRATCH/fathom-lang" "$SCRATCH/resources"

Re-run the opt-in generated image grammar property with the pinned
LX-21 `native-image-parts` executable:

    LX32_IMAGE_ORACLE="$ARTIFACTS/lx21/native-image-parts" go test -race -v ./internal/imagepin \
      -run TestKubernetesImageGrammarIsSubsetOfPinnedOracle -count=1

The test checks both dependency pins in the binary before use. It accepts
no reference refused by the pinned parser and compares every field for
each admitted reference.

The comparator invokes kubectl locally with no cluster configuration. It
matches written object occurrences by API version, kind, name and namespace.
PyYAML source marks supply the occurrence and attribute spans. The block
scalar end is the end of its last nonblank source line. The comparator checks
attribute paths, classes and multiplicity, typed reference names, and the
presence and value of all six image parts. A source occurrence can be
consumed once. Fixed per-subject populations and the exact named residue
are checked before the receipt is written. It checks the zero-JSON census independently
of the file suffix. A native refusal requires the pinned
exit status, empty stdout and a matching diagnostic digest for that input.
Every product refusal must give its own documented no-reader outcome. On native-rejected partial reads,
the comparator also walks the authored records and checks the typed drops,
unread evidence and withheld payloads. Only opt-in values can differ between
read modes. The JSON receipt retains counts and locations.

The table control in internal/iacfacts/kubernetes_values_test.go exercises
each admitted path through the resource reader in both modes. The public
fixtures cover nonplain YAML and opt-in withholding.

Compare the detailed YAML wire against an exact LX-32 r4 binary using
the six materialized subject directories from the replay:

    "$PYTHON" -B calibration/oracles/lang-library/lx32-resources/compare-r4-yaml.py \
      "$R4_FATHOM_LANG" "$SCRATCH/fathom-lang" "$SCRATCH/resources"

This comparison allows only empty image slots at sites the r4 report
already classified unknown. It compares all other rows and both exit modes.

For T25, build `fathom-lang` in a clean checkout of the pinned comparison
base on main. Compare the two binaries with the exact escalation witness:

    "$PYTHON" -B calibration/oracles/lang-library/lx32-resources/compare-json-main.py \
      --baseline "$MAIN_FATHOM_LANG" --candidate "$SCRATCH/fathom-lang" \
      --artifacts "$ARTIFACTS" --repo . --scratch "$SCRATCH/json-main" \
      --escalate-fixture "$ESCALATE_58_JSON"

The six repositories supply every tracked `.json` file at the frozen pins,
including paths outside the 527-file manifest census. The differential
also reads CloudFormation's golden inputs and the retained JSON controls.
It asserts matching stdout, stderr and exit status in both value modes.
