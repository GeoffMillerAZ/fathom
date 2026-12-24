LP2-83 verdict: PASS

# LP2-83: the shell check against `bash -n`

Bar: at most 0.005 of the valid files read not clean, at least 0.95 of the seeded invalid scripts read not clean, and
every input of findings S1 and S2 is right.

Judge: `bash -n` of GNU bash 5.3.20. Program: `calibration/oracles/lang-library/lp2-83/measure.py`. Its output is
`measured.json` beside it.

## Corpus

Nine of the audited projects at their commits, listed in `measure.py`. One audited project is reserved and left out.
A shell file is a tracked file that the check reads as dialect bash. No file was sampled out. bash accepts 1,080 of
1,081 files.

Each valid file seeds one invalid script. The mutation is chosen by the file's index. When bash still accepts the
result, the next mutation is tried. The mutations are in `measure.py`.

## Result

| Measure | Before | After | Bar |
|---|---|---|---|
| Valid files read not clean | 23 of 1,080 (0.0213) | 0 of 1,080 (0) | at most 0.005 |
| Seeded invalid read not clean | 380 of 1,080 (0.352) | 1,080 of 1,080 (1.0) | at least 0.95 |
| Invalid file read clean | 0 of 1 | 0 of 1 | none set |

The S1 and S2 inputs are in `cases.py` with other hand inputs. `record.py` records the judge and
`TestBashCheckAgreesWithBash` compares all of them.

## Not proven

- The checker was corrected against this corpus and these hand inputs. The numbers are not a held-out measure.
- Extglob is read only where a pattern follows `==`, `=` or `!=` in `[[ ]]`. Elsewhere it is an error, as in
  `bash -n` without the option.
- A one-off run of 6,000 damaged variants of the hand inputs was not recorded. It left one known valid form that
  reads as an error, `>((` at the start of a command. A few others read unknown. None is in the corpus.
- A script that reads unknown gives no position. Its reason is a note on the library result and is not in the
  `check` output.
