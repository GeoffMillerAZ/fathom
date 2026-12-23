MISS: the definite share is 0.82 (30196 of 37022 native entries) and the bar is 0.90.

# LP2-48b: environment slots of Compose services

## Question

For each environment slot and `env_file` entry of a Compose file, do the class
and the literal path equal what compose-go v2.10.1 reads?

## Method

`calibration/oracles/lang-library/lp2-48b` runs `fathom-lang extract` over every
tracked YAML file of the subjects in `subjects.json`. For each file read as
Compose it loads the same bytes with compose-go, with interpolation, extends and
include off. The class comes from compose-go's template package.

```
cd calibration/oracles/lang-library/lp2-48b
go run . -v -fathom-lang <binary> -checkouts <dir>
```

A slot is defaulted when every variable it reads, those inside a default
included, has a default. `TestComposeEnvironmentAgreesWithComposeGo` holds the
fixtures to slots compose-go wrote:

```
go run . -record ../../../../internal/extractor/testdata/composeenv
```

## Result

The 0.90 definite clause is not met. Every other clause is met. The reader ships
as experimental.

The measured share is the regression floor, not the bar. The oracle fails on a
wrong, extra or silently absent entry, and under 30196 of 37022. The Go test
fails on the same entries over its fixtures, and under 32 of 35.

| Subject | Files | Native entries | Variable | Defaulted | Inherited | env_file | Definite | Absent with a merge unknown |
|---|---|---|---|---|---|---|---|---|
| open-telemetry/opentelemetry-demo | 6 | 351 | 35 | 0 | 241 | 0 | 351 | 0 |
| langgenius/dify | 5 | 1117 | 256 | 256 | 0 | 766 | 415 | 694 |
| supabase/supabase | 11 | 245 | 145 | 16 | 0 | 0 | 245 | 0 |
| docker/awesome-compose | 26 | 113 | 10 | 0 | 0 | 0 | 113 | 0 |
| apache/superset | 5 | 113 | 10 | 10 | 0 | 50 | 109 | 0 |
| getsentry/self-hosted | 1 | 466 | 47 | 47 | 168 | 0 | 59 | 407 |
| bitnami/containers | 152 | 1636 | 0 | 0 | 0 | 0 | 1636 | 0 |
| getumbrel/umbrel-apps | 460 | 5312 | 1321 | 47 | 3 | 32 | 4639 | 420 |
| IceWhaleTech/CasaOS-AppStore | 142 | 937 | 167 | 2 | 0 | 0 | 937 | 0 |
| coollabsio/coolify | 414 | 8155 | 5747 | 2529 | 450 | 6 | 7214 | 941 |
| Dokploy/templates | 736 | 15280 | 7791 | 1866 | 1598 | 32 | 11314 | 3296 |
| 1Panel-dev/appstore | 282 | 1526 | 1108 | 115 | 5 | 6 | 1518 | 0 |
| vulhub/vulhub | 97 | 571 | 4 | 4 | 0 | 4 | 446 | 125 |
| Haxxnet/Compose-Examples | 144 | 1200 | 170 | 130 | 63 | 20 | 1200 | 0 |
| Total | 2481 | 37022 | 16811 | 5022 | 2528 | 916 | 30196 | 5883 |

- Definite classes that disagree: 0.
- Native entries absent without an unknown: 0.
- Extra entries: 0.
- Definite share: 0.82. The bar is 0.90.

Eight entries have a name that holds a variable. The name is withheld and each
has its own indexed unknown. compose-go could not load one file.

## Why the share is short

Projects share environment blocks through merge keys and aliases. An entry
reached that way reads unknown, as the row requires, so it is not definite. The
first six subjects read 0.54. Eight more were added. None was removed. Large
template collections use the same pattern, so adding projects does not close the
gap. Reaching 0.90 by addition needs about 31000 more definite entries.

## Limits

An entry reached through a merge key is not listed. The service has one
`compose.env` unknown for them. A service with `extends` has one unknown for
`compose.env` and one for `compose.envfile`. compose-go keeps the last entry of
a repeated name, so the comparison does too. The cleartext mark has no native
truth.
