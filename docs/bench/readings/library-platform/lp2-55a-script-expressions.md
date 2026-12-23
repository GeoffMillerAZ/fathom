LP2-55a verdict: PASS

# LP2-55a: expressions pasted into Actions scripts

Bar: at least 60 native untrusted sites and 500 other script expressions from at least five projects. The untrusted
sites are equal in both directions. Every native expression in a script is listed once. At most 0.02 read unknown.
One fixture per list entry agrees with actionlint.

Grade: `calibration/oracles/lang-library/lp2-55a/grade.sh`, with actionlint 1.7.12. It fetches the pinned commits
into a temporary folder and compares actionlint with `fathom-lang extract`. A site is equal when the file, the line
and the list entries match.

| Measure | Result |
|---|---|
| Projects | 40 |
| Untrusted sites | 73 |
| Other script expressions | 3797 |
| Sites in composite actions (counted in the two rows above) | 209 |
| Differences | 0 |
| Unknown | 63 (0.016), all `untrusted-parent` |
| Digest of the product facts | `8c8486f0d5164013ae9dae154d87de91a1cd6d4b8036fdabb60dd7f027365098` |

No site is seeded.

## How the commits were chosen

The commits were chosen to reach the bar. They are not a random sample and say nothing about how common the pastes
are. A first set of 31 well known projects at their current heads had one untrusted site. Older commits of popular
projects and current heads of repositories that code search matched added the rest. Every sampled project with at
least one native untrusted site is pinned, one commit each. The table lists them.

| Project | Commit | Untrusted | Other | Composite | Unknown | Linter reports |
|---|---|---|---|---|---|---|
| activepieces/activepieces | `2adc155acec3` | 7 | 111 | 6 | 0 | 5 |
| agentcoinorg/evo.ninja | `0fce6d4cef63` | 1 | 8 | 0 | 0 | 1 |
| airbytehq/airbyte | `4ac62f3b4f90` | 2 | 157 | 47 | 0 | 2 |
| amondnet/vercel-action | `9471a5673361` | 1 | 5 | 0 | 0 | 1 |
| AstarNetwork/Astar | `3261e1c918b5` | 2 | 82 | 0 | 0 | 2 |
| calcom/cal.com | `ae027bb70e69` | 1 | 83 | 24 | 0 | 1 |
| cilium/cilium | `e1d0f6ebefd1` | 1 | 1814 | 6 | 45 | 1 |
| CodelyTV/dotly | `e381c553b477` | 1 | 1 | 0 | 0 | 1 |
| ContinuumIO/anaconda-issues | `acd83df4b41b` | 1 | 0 | 0 | 0 | 1 |
| cosmos/cosmos-sdk | `5097b0c22672` | 3 | 29 | 7 | 0 | 2 |
| dyndynjyxa/aio-coding-hub | `d28a2374058e` | 1 | 17 | 0 | 0 | 1 |
| elementor/elementor | `951e2226b7cb` | 1 | 3 | 0 | 0 | 1 |
| Expensify/App | `3daf59dab7d0` | 1 | 46 | 0 | 0 | 1 |
| gadenbuie/xaringanExtra | `0f5ac15b3aa4` | 1 | 1 | 0 | 0 | 1 |
| gitpod-io/gitpod | `588d2919dee3` | 2 | 73 | 0 | 0 | 2 |
| INESCTEC/yake | `f7944f645106` | 2 | 8 | 0 | 0 | 1 |
| JohanChane/clashtui | `8eb76a125316` | 2 | 29 | 0 | 0 | 2 |
| Kong/kong | `9cbbee3c8af6` | 5 | 70 | 0 | 0 | 2 |
| lee-to/aif-handoff | `ef2170dc22ed` | 1 | 7 | 0 | 0 | 1 |
| llama-farm/llamafarm | `6244d466e886` | 2 | 240 | 2 | 0 | 2 |
| llsc12/Paicord | `5c76f3674e2c` | 2 | 18 | 0 | 0 | 2 |
| logto-io/logto | `5e819665c7c1` | 1 | 1 | 0 | 0 | 1 |
| MidraLab/uDesktopMascot | `f00728d90401` | 6 | 30 | 0 | 0 | 4 |
| MLNLP-World/AI-Paper-Collector | `23e1a24481ed` | 1 | 4 | 0 | 0 | 1 |
| NVIDIA/JAX-Toolbox | `bf8a1586c3a5` | 1 | 296 | 85 | 0 | 1 |
| open-metadata/OpenMetadata | `3966238703a0` | 2 | 35 | 0 | 0 | 2 |
| PostHog/posthog | `8f02ac42af21` | 2 | 54 | 5 | 0 | 2 |
| pusher/pusher-http-ruby | `97b4912eb77f` | 2 | 5 | 0 | 0 | 2 |
| rggen/rggen | `2b0b8fe5b006` | 1 | 1 | 0 | 0 | 1 |
| shotgun-sh/shotgun | `4d344d5a46aa` | 3 | 148 | 0 | 0 | 2 |
| SonarSource/SonarJS | `c9284e1bdbcc` | 2 | 21 | 0 | 0 | 2 |
| StarRocks/starrocks | `ee8c12fb381b` | 2 | 116 | 0 | 0 | 2 |
| stellarwp/kadence-blocks | `6baf9cda6c83` | 1 | 35 | 0 | 0 | 1 |
| storybookjs/storybook | `14718f35d45d` | 1 | 15 | 0 | 0 | 1 |
| superlinear-ai/substrate | `ad9b9f61cd4c` | 1 | 4 | 0 | 0 | 1 |
| toeverything/AFFiNE | `36978dbed616` | 1 | 37 | 3 | 0 | 1 |
| tomoyane/springboot-bestpractice | `40170d2067fc` | 1 | 0 | 0 | 0 | 1 |
| webstudio-is/webstudio | `1826be0193e9` | 3 | 47 | 24 | 0 | 1 |
| wesql/wescale | `e1b754ebba5e` | 1 | 146 | 0 | 18 | 1 |
| zhangyuang/ssr | `eb0d0fdc4d6e` | 1 | 0 | 0 | 0 | 1 |

## Limits of the comparison

- actionlint lints workflows and not composite actions. For those the grade uses only its expression parser and
  untrusted input checker.
- For workflows the sites come from actionlint's workflow parser and checker, not from its report positions. The
  linter drops reports that share a position, so its report count can be lower than the number of sites.
- Where a folded or multi-line scalar loses the native line, the file is compared without lines.
- A file the reader skips as generated is not graded.
- A parent object such as `toJSON(github)` reads unknown. actionlint reports nothing for it.
- A computed key on an object above a listed field reads unknown.

## Added after this reading

The reader also marks the branch, commit message, commit author and committer, title and head repository fields of `github.event.workflow_run` as untrusted.
actionlint does not list them, so this comparison does not cover them. A run on the pinned commits may now differ at
such a site.
