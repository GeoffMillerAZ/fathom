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

Every clause of the bar is met on the second reading. The first reading read
0.82 definite (30196 of 37022), under the 0.90 bar, because merge keys and
aliases read unknown. It was ruled 2026-12-24 that they are resolved inside one
file and graded against compose-go. The second reading adds chatwoot/chatwoot at
`08c1f4657840b9f72a8e2ddc1f5553b190f40ce0`.

The measured share is the regression floor. The oracle fails on a wrong, extra
or silently absent entry, and under 37056 of 37064. The Go test fails on the
same entries over its fixtures.

| Subject | Files | Native entries | Variable | Defaulted | Inherited | env_file | Definite |
|---|---|---|---|---|---|---|---|
| open-telemetry/opentelemetry-demo | 6 | 351 | 35 | 0 | 241 | 0 | 351 |
| langgenius/dify | 5 | 1117 | 256 | 256 | 0 | 766 | 1117 |
| supabase/supabase | 11 | 245 | 145 | 16 | 0 | 0 | 245 |
| docker/awesome-compose | 26 | 113 | 10 | 0 | 0 | 0 | 113 |
| apache/superset | 5 | 113 | 10 | 10 | 0 | 50 | 113 |
| getsentry/self-hosted | 1 | 466 | 47 | 47 | 168 | 0 | 466 |
| bitnami/containers | 152 | 1636 | 0 | 0 | 0 | 0 | 1636 |
| getumbrel/umbrel-apps | 460 | 5312 | 1321 | 47 | 3 | 32 | 5312 |
| IceWhaleTech/CasaOS-AppStore | 142 | 937 | 167 | 2 | 0 | 0 | 937 |
| coollabsio/coolify | 414 | 8155 | 5747 | 2529 | 450 | 6 | 8155 |
| Dokploy/templates | 736 | 15280 | 7791 | 1866 | 1598 | 32 | 15280 |
| 1Panel-dev/appstore | 282 | 1526 | 1108 | 115 | 5 | 6 | 1518 |
| vulhub/vulhub | 97 | 571 | 4 | 4 | 0 | 4 | 571 |
| Haxxnet/Compose-Examples | 144 | 1200 | 170 | 130 | 63 | 20 | 1200 |
| chatwoot/chatwoot | 4 | 42 | 0 | 0 | 0 | 12 | 42 |
| Total | 2485 | 37064 | 16811 | 5022 | 2528 | 928 | 37056 |

- Definite classes that disagree: 0.
- Native entries absent without an unknown: 0.
- Extra entries: 0.
- Definite share: over 0.99 (37056 of 37064). The bar is 0.90.

The other eight entries have a name that holds a variable. The name is withheld
and each has its own indexed unknown. compose-go could not load one file, and no
fact was read from it.

## Limits

A service with `extends` has one unknown for `compose.env` and one for
`compose.envfile`. Services from `include` are not listed, and the file has a
`compose.merge` unknown. A merge that is not resolved (a source that is not a
mapping, a cycle, the depth or work bound) gives an unknown. Those cases are
held by fixtures, not by the corpus. compose-go keeps the last entry of a
repeated name, so the comparison does too. The cleartext mark has no native
truth.
