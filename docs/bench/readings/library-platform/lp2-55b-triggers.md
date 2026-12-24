# LP2-55b: workflow triggers and checkout exposure

`gha.workflow.trigger` states each event that starts a workflow. `gha.checkout.persist` and `gha.checkout.ref` state, for each
`actions/checkout` step, the class of `persist-credentials` and of the ref. No fact joins them.

The persist fact is not keyed `persist-credentials` as the row words it. The secret mask withholds the value of any key
with `credentials` in it, so that key printed no class.

## Result

60 recorded commits. `records.json` in `calibration/oracles/lang-library/lp2-55b` holds what the native tools report on
them. `sh grade.sh` there fetches the commits and grades against it with no native tool, in 7 seconds once fetched.
`sh grade.sh -record` runs the native tools again and took 1 minute.

| Bar | Needed | Measured |
|---|---|---|
| Projects | 5 | 60 |
| Native checkout steps in workflows | 200 | 1127 |
| Credentials off | 40 | 167 |
| Workflows started by `pull_request_target` or `workflow_run` | 30 | 107 |
| Checkouts Scorecard reports as untrusted | 15 | 43 |

- Events equal those of GitHub's workflow parser on all 716 workflows compared.
- Each native checkout step has its facts, and no other step has one. The persist class and whether the ref is absent,
  literal or an expression equal the parser's inputs.
- The steps with credentials not off equal zizmor's `artipacked` findings, auditor persona.
- All 43 Scorecard reports read fork-head.
- No extra fork-head under those two triggers. No unknown.

Tools: `@actions/workflow-parser` 0.3.62, zizmor 1.33.1, Scorecard 5.7.0.

## Corpus

The 40 projects pinned for LP2-55a that are not reserved came first. They held 10 Scorecard reports, short of 15. The
other 20 are the first 20 projects, not reserved and not already held, that one GitHub code search returned for
`pull_request_target "github.event.pull_request.head.sha" actions/checkout`, each at its head on 2026-12-23. That search
favours risky checkouts, so the counts say nothing about how common they are.

## Limits of the comparison

- One workflow of cosmos/cosmos-sdk is skipped by the reader as generated, and zizmor cannot load it. It is not
  compared.
- The oracle removes a byte order mark and disarms `zizmor: ignore` comments in its temporary copy. zizmor skips a file
  with the mark.
- GitHub's parser reports errors on 4 workflows. They are compared on what it still reads.
- The parser reads workflows only. The 2 composite action checkouts are compared with zizmor only.
- Scorecard reads only the `ref` input, and reports any ref that names `github.event.pull_request`. A checkout of the
  base reads `expression` here and would be reported there. The fixture `target.yml` holds that case. The corpus has
  none.
- A ref passed through `env`, `needs`, a step output or an input is `expression`. It is not followed.

## Projects

| Project | Commit | Workflows | Checkouts | Off | Risky triggers | Untrusted | Composite |
|---|---|---|---|---|---|---|---|
| activepieces/activepieces | `2adc155acec3` | 42 | 55 | 0 | 4 | 0 | 0 |
| agentcoinorg/evo.ninja | `0fce6d4cef63` | 5 | 6 | 0 | 0 | 0 | 0 |
| airbytehq/airbyte | `4ac62f3b4f90` | 39 | 58 | 0 | 3 | 0 | 1 |
| amondnet/vercel-action | `9471a5673361` | 9 | 12 | 0 | 6 | 0 | 0 |
| AstarNetwork/Astar | `3261e1c918b5` | 17 | 27 | 0 | 1 | 0 | 0 |
| calcom/cal.com | `ae027bb70e69` | 50 | 33 | 0 | 7 | 0 | 1 |
| cilium/cilium | `e1d0f6ebefd1` | 63 | 156 | 155 | 5 | 1 | 0 |
| CodelyTV/dotly | `e381c553b477` | 1 | 3 | 0 | 0 | 0 | 0 |
| ContinuumIO/anaconda-issues | `acd83df4b41b` | 1 | 0 | 0 | 0 | 0 | 0 |
| cosmos/cosmos-sdk | `5097b0c22672` | 33 | 71 | 2 | 5 | 0 | 0 |
| dyndynjyxa/aio-coding-hub | `d28a2374058e` | 5 | 12 | 0 | 0 | 0 | 0 |
| elementor/elementor | `951e2226b7cb` | 16 | 36 | 0 | 1 | 0 | 0 |
| Expensify/App | `3daf59dab7d0` | 16 | 23 | 0 | 2 | 0 | 0 |
| gadenbuie/xaringanExtra | `0f5ac15b3aa4` | 2 | 4 | 0 | 0 | 0 | 0 |
| gitpod-io/gitpod | `588d2919dee3` | 22 | 28 | 0 | 1 | 0 | 0 |
| INESCTEC/yake | `f7944f645106` | 9 | 9 | 0 | 0 | 0 | 0 |
| JohanChane/clashtui | `8eb76a125316` | 3 | 11 | 0 | 0 | 0 | 0 |
| Kong/kong | `9cbbee3c8af6` | 14 | 21 | 0 | 3 | 0 | 0 |
| lee-to/aif-handoff | `ef2170dc22ed` | 6 | 5 | 0 | 0 | 0 | 0 |
| llama-farm/llamafarm | `6244d466e886` | 20 | 43 | 1 | 0 | 0 | 0 |
| llsc12/Paicord | `5c76f3674e2c` | 3 | 9 | 0 | 0 | 0 | 0 |
| logto-io/logto | `5e819665c7c1` | 9 | 11 | 0 | 0 | 0 | 0 |
| MidraLab/uDesktopMascot | `f00728d90401` | 6 | 12 | 0 | 0 | 0 | 0 |
| MLNLP-World/AI-Paper-Collector | `23e1a24481ed` | 3 | 3 | 0 | 1 | 0 | 0 |
| NVIDIA/JAX-Toolbox | `bf8a1586c3a5` | 30 | 46 | 0 | 0 | 0 | 0 |
| open-metadata/OpenMetadata | `3966238703a0` | 29 | 24 | 0 | 14 | 8 | 0 |
| PostHog/posthog | `8f02ac42af21` | 26 | 42 | 0 | 0 | 0 | 0 |
| pusher/pusher-http-ruby | `97b4912eb77f` | 4 | 4 | 0 | 0 | 0 | 0 |
| rggen/rggen | `2b0b8fe5b006` | 1 | 4 | 0 | 0 | 0 | 0 |
| shotgun-sh/shotgun | `4d344d5a46aa` | 4 | 25 | 0 | 0 | 0 | 0 |
| SonarSource/SonarJS | `c9284e1bdbcc` | 18 | 38 | 0 | 2 | 0 | 0 |
| StarRocks/starrocks | `ee8c12fb381b` | 10 | 13 | 1 | 6 | 0 | 0 |
| stellarwp/kadence-blocks | `6baf9cda6c83` | 17 | 20 | 0 | 0 | 0 | 0 |
| storybookjs/storybook | `14718f35d45d` | 6 | 6 | 0 | 0 | 0 | 0 |
| superlinear-ai/substrate | `ad9b9f61cd4c` | 2 | 1 | 0 | 0 | 0 | 0 |
| toeverything/AFFiNE | `36978dbed616` | 11 | 20 | 0 | 2 | 0 | 0 |
| tomoyane/springboot-bestpractice | `40170d2067fc` | 1 | 2 | 0 | 0 | 0 | 0 |
| webstudio-is/webstudio | `1826be0193e9` | 16 | 22 | 0 | 4 | 1 | 0 |
| wesql/wescale | `e1b754ebba5e` | 26 | 26 | 0 | 0 | 0 | 0 |
| zhangyuang/ssr | `eb0d0fdc4d6e` | 1 | 27 | 0 | 0 | 0 | 0 |
| thomasnordquist/MQTT-Explorer | `35f31973c456` | 7 | 11 | 0 | 2 | 6 | 0 |
| elringus/sprite-dicing | `fd5a865525ae` | 5 | 4 | 0 | 1 | 1 | 0 |
| ipld/ipld | `74e124966de8` | 4 | 1 | 0 | 1 | 0 | 0 |
| Jpisnice/shadcn-ui-mcp-server | `30efb8a0bf8d` | 7 | 6 | 0 | 2 | 1 | 0 |
| puppetlabs/puppetlabs-lvm | `a562b282e9b9` | 6 | 4 | 2 | 2 | 2 | 0 |
| fuzzland/ityfuzz | `80e3b4417057` | 4 | 7 | 0 | 1 | 1 | 0 |
| nix-community/nixvim | `073d2ee99c5d` | 10 | 9 | 0 | 3 | 1 | 0 |
| vknet/vk | `91de3a44eafc` | 2 | 2 | 0 | 1 | 0 | 0 |
| freezy/VisualPinball.Engine | `f6ffc5aa6204` | 8 | 10 | 0 | 1 | 1 | 0 |
| tc39/ecma426 | `80faf66fcd70` | 2 | 3 | 0 | 2 | 0 | 0 |
| kharmanskyi/open-steps | `4add66dcf38f` | 1 | 3 | 0 | 0 | 0 | 0 |
| CTSRD-CHERI/cheribsd | `88f39900c329` | 3 | 2 | 0 | 1 | 0 | 0 |
| discord/discord-interactions-js | `25d26a31dd68` | 2 | 4 | 0 | 1 | 0 | 0 |
| TheOnlyZac/sly1 | `ba365e50953a` | 5 | 7 | 3 | 2 | 2 | 0 |
| data-uri/datauri | `eb5c3cc30aea` | 1 | 2 | 0 | 1 | 1 | 0 |
| Avarok-Cybersecurity/atlas | `eae65c07a0da` | 26 | 57 | 3 | 4 | 1 | 0 |
| binpash/pash | `42a8b87c8455` | 11 | 11 | 0 | 6 | 7 | 0 |
| vanessa-opensource/vanessa-runner | `bbd7968455f5` | 10 | 8 | 0 | 6 | 6 | 0 |
| hauleth/erlang-systemd | `2d6f75278bea` | 3 | 5 | 0 | 1 | 2 | 0 |
| Coffeelot/cw-racingapp | `b3cc5dd4c6ef` | 3 | 3 | 0 | 2 | 1 | 0 |
