# LX-74b A2 holdout instrument sources

Source inventory for reproducing the A2 instrument from main. The aggregate reading records the run and final native receipt hashes. This inventory covers reviewed source, runtime bindings and synthetic controls. Private inputs, receipts and results stay in independent custody.

The SDK build attests exact LAND-170 `6304a2131145cc9a0406c2ead68f0b97222517dc`, with `GOWORK=off` and `-buildvcs=false`. The CUE v0.16.1 executable and LSP digests are pinned in `native_preflight.py`. The original native source envelope and additive T71 continuation are separate. Preserve relative imports and symlinks when placing them on main.

| Role | Source relative to lx-int | SHA-256 |
|---|---|---|
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/PUBLIC-SHA256.json` | `a20f684aec8cc5bf9f9f6fa77c4e136709c964b14cdee11537d4b2ecb89c1546` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/README.md` | `cbbb478bf29500d98a151028d23536439ee1a0c2a9199be49e818a118362f1db` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/a4-public-control-v3/a4-native-seeds.jsonl` | `fcce7dd05e70e23ef32c7678b74a818414738f558122a9e596dbaed9aa7c17c5` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/lexer.py` | `4549a551bdacf659726041fa388250ec795b7700b976a2fa62ed14f42d8f7216` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/native_floors.py` | `d12f34bcbcf6446cc0f677ed6e7497dca1e13b02f3e5ef8c292c5fd31fd38560` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/native_preflight.py` | `6b60127f8698d0083a3199d286623789a14e6bb1e8f08456cf25f7ff36aa10c4` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/public-floor-smoke-v5/NATIVE-ARTIFACT-SHA256.json` | `cfc760d500a3e0b48119f3644a8a8d6e5fcb74825813cb2f4c17e2979be5fa41` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/public-floor-smoke-v5/NATIVE-FLOORS.json` | `cbfbc38dc3162e2f50b2070692a7bb58b73c7ae06e971482200888bac2f09d53` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/public-smoke/wire/lsp.ndjson` | `c2736c95ccc2627aba6d691a1e15ce6edaeaf189bf63c839c188627134c0b6d4` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/public-smoke/wire/native-capture.json` | `a2b0fd9946516c89414531a26aa349d59bdea2fe5628683748584daba5ad3731` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/runtime/cue-v0.16.1` | `e409bdc550f462421f525b09fcaaffc42a30faadaeee5c3305073dd53bd26af1` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/runtime/native-lsp` | `f784d761b4702ea81a59c9fad8a3ec4f0a7031e4cfd61e5eca98c011d717c446` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/seed/grade.py` | `abd133e1533b82391fe0e11dd617169a517bbfc898491846a3b0578b5872138d` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/seed/lexer.py` | `4549a551bdacf659726041fa388250ec795b7700b976a2fa62ed14f42d8f7216` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/seed/near_miss_floor.py` | `b548f78b92a1c065e208db5c19443e4688f86c7c9de6fdf92eb6248830a327f0` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/seed/seed_edits.py` | `7aed414eb8e2c72641f97dbb61229434a2e0a61f2f3020a3bbce8ec523282ffe` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/seed/seed_pairs.py` | `acbc24617acfc984582be6df7e42bae2cec7d3d2004ae40e795009a4764b4a53` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/seed/seed_shape.py` | `a4042fd165eb2e64cbd2c9d9b0048fff83b98513f09603d3cd534d7f02fee8d0` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/seed/seed_short.py` | `38868c3829999e8af3ea543677cc37d832fe0b99831068e048ac2bca6dc0bc57` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/seed/shape_coverage.py` | `3474de05ddade516685a87e10c48b67458a6111871d70b80209a09e125c5b351` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/seed/spans.py` | `c1cb179a1b5db16efc6dc8ba4bdd1461e5a0661a0d759539f7538732901c08d7` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/seed/supplement_sites.py` | `6f8e3176743eb57bdb9ad438c1404e122b7727e67e93c7ca1c25f37a21c82d80` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/spans.py` | `c1cb179a1b5db16efc6dc8ba4bdd1461e5a0661a0d759539f7538732901c08d7` |
| Original native capture and floor sources | `workspace/tmp/f122-a2-public/test_preflight.py` | `3b1c5ccc10002a2b1084c5103b5997528b5b428d55c238ac83d8cf754b1d0e4c` |
| T73 retention and public controls | `workspace/tmp/f122-a2-public/t71-retention/T71-RETENTION.diff` | `c04b4be5e752fb6967c2bdaffa117ce1721b1a2756c0097a96ca09eb3a62aacc` |
| T73 retention and public controls | `workspace/tmp/f122-a2-public/t71-retention/lexer.py` | `4549a551bdacf659726041fa388250ec795b7700b976a2fa62ed14f42d8f7216` |
| T73 retention and public controls | `workspace/tmp/f122-a2-public/t71-retention/native_preflight.py` | `538d4233dbe076939694baf32d41d626ba924ba3dd1bf3c7976a5034343ee836` |
| T73 retention and public controls | `workspace/tmp/f122-a2-public/t71-retention/spans.py` | `c1cb179a1b5db16efc6dc8ba4bdd1461e5a0661a0d759539f7538732901c08d7` |
| T73 retention and public controls | `workspace/tmp/f122-a2-public/t71-retention/test_retention.py` | `a2b3c2383e73fc26beeb4c9ad7bac1e540c06fc6a4ed9827c16444d2cc792168` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/PUBLIC-SHA256.json` | `0570c058ac901ea4369dfce63adf8809c6062e52769830984987499765c0a546` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/README.md` | `96b82cf02d6ce730cbc7b62e619bb24a5b0d028bb2e2b55bea26c718df0d15a9` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/T71-ADDITION.diff` | `d9a7018f43801b560bd9095a7b955bb81a64f6bd9a7b2cc7bb976916b5dc1981` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/lexer.py` | `4549a551bdacf659726041fa388250ec795b7700b976a2fa62ed14f42d8f7216` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/native_floors.py` | `99ffb4eef571022d538590da4104cf55833fda7b42d29a53164bf5196ca6af35` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/native_preflight.py` | `ed7a39b67f70754adae0ccb01eceb7fd3dcf0c98163c2768ecbe7c93e40f6070` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/native_source_status.py` | `50474b6af6b6d51f8cdfe141eb9c6de9843d787852e54e1dde255d9c00c549db` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/grade.py` | `abd133e1533b82391fe0e11dd617169a517bbfc898491846a3b0578b5872138d` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/lexer.py` | `4549a551bdacf659726041fa388250ec795b7700b976a2fa62ed14f42d8f7216` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/native_preflight.py` | `ed7a39b67f70754adae0ccb01eceb7fd3dcf0c98163c2768ecbe7c93e40f6070` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/near_miss_floor.py` | `b548f78b92a1c065e208db5c19443e4688f86c7c9de6fdf92eb6248830a327f0` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/seed_edits.py` | `7aed414eb8e2c72641f97dbb61229434a2e0a61f2f3020a3bbce8ec523282ffe` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/seed_pairs.py` | `acbc24617acfc984582be6df7e42bae2cec7d3d2004ae40e795009a4764b4a53` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/seed_shape.py` | `a4042fd165eb2e64cbd2c9d9b0048fff83b98513f09603d3cd534d7f02fee8d0` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/seed_short.py` | `5c95f6238aa62076f246ac7a2395597b40bf346c2eff21529f72c853a4cbe58e` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/shape_coverage.py` | `3474de05ddade516685a87e10c48b67458a6111871d70b80209a09e125c5b351` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/spans.py` | `c1cb179a1b5db16efc6dc8ba4bdd1461e5a0661a0d759539f7538732901c08d7` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/supplement_sites.py` | `6f8e3176743eb57bdb9ad438c1404e122b7727e67e93c7ca1c25f37a21c82d80` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/seed/t71_binding.py` | `b8be08f8f0003121de424882beea41bf6c6a2f6ce81890b418c1a54752717bfe` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/spans.py` | `c1cb179a1b5db16efc6dc8ba4bdd1461e5a0661a0d759539f7538732901c08d7` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/t71_binding.py` | `b8be08f8f0003121de424882beea41bf6c6a2f6ce81890b418c1a54752717bfe` |
| T71 native continuation and verifier correction | `workspace/tmp/f122-a2-public/t71-continuation/test_t71_continuation.py` | `e89e508f801a91c7afcd5573f7037cd3ca776bf69a3799cd24bdb76654032b33` |
| One-shot SDK build and grade | `workspace/tmp/f122-a2-product-public/BUILD-BINDING.json` | `99aa351c92ec7e9c8b180b0929c337dbecea81bd0e7a321524d7c00682d20e15` |
| One-shot SDK build and grade | `workspace/tmp/f122-a2-product-public/PUBLIC-SHA256.txt` | `dcc00120a415ff585c251ad03bf2a4d1f10ba04f9e3f7148f0189fb2c1565b15` |
| One-shot SDK build and grade | `workspace/tmp/f122-a2-product-public/README.md` | `fe8ee18b0b606ca1f10147e4a6bb8865b94994cb7d831fc9a3d7dcb759aa1d26` |
| One-shot SDK build and grade | `workspace/tmp/f122-a2-product-public/campaign.py` | `88bb26d2c473b6ef3f767308a9c8df9abebf5b9c4f4ad8a9bdef5649bf08801f` |
| One-shot SDK build and grade | `workspace/tmp/f122-a2-product-public/product_adapter.go` | `a799776666c326c3ccd3f52a0a7a816260c6de05081d5d20bbb0a9e99f5b5cb0` |
| One-shot SDK build and grade | `workspace/tmp/f122-a2-product-public/test_campaign.py` | `e93557465466d938de6041a4e49469db75151fe0d1f3ad1f088d89c4f39bad1b` |
