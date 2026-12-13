LX-3c verdict: PASS

# LX-3c: a clean root skips the syntax-error query (candidate K2)

The reader reads the root's error cost from the parser's memory and runs the syntax-error query only when it
is set (build note LX-3c version 2, rulings F176 and F185). Bars N3c-B1 to N3c-B4 are met, N3c-B6 holds by rule,
and N3c-B5 is the full gate on the exact delivered commit (below). The cost bar was read on the campaign of F229-R4 a
and F232, after the earlier runs read disturbed or void; every run is listed under N3c-B4. Under the build note a
red gate lands nothing, so this line holds only on the commit that passes it.

## Commits

| What | Commit |
|---|---|
| Base the bars were read on | `26521f2cd` |
| Delivery base: public main, LAND-215 | `5e51f13b2` |
| The sizing record, its receipts and the cost timer, landed as LAND-196 (F177-R1) | `89e725869` to `26521f2cd` |
| LX-53b step 1, the reader and the door | `315142998` |
| LX-53b step 2, the view | `fe6725b21` |
| The first fixture freeze and the B2 and B2a counts, no flag read | `40204923e` |
| The F185 refreeze and the root layout, no flag read | `51e26d600` |
| Built: the flag, the call in `run()`, the hook, the test edits | `23d0ebdd1` |
| The bar instruments of N3c-B1, N3c-B2 and N3c-B2a | `af64ff750` |
| The built tree N3c-B4 timed (the four commits above and the first form of this record) | `cd1e61c6a` |

The delivery restacks the four commits from `40204923e` to `af64ff750` onto `5e51f13b2` as `42824023a`,
`f93291dbe`, `59485eb2d` and `1df347063`. Each patch is byte-identical to the one it restacks, and the cumulative
diff over its base is byte-identical to `26521f2cd..af64ff750`. Main changed none of their files between the two
bases. The one conflict was the plan row's position, beside LX-3a and LX-3t.

Go: go1.27.4, darwin/arm64, `-race -p 2`, GOMAXPROCS 4, on both trees.

## The change

- `(*tsengine.Tree).RootErrorFlag` reads the 4-byte root word at the tree pointer (`TSTree.root`, the first
  field), and for a heap root 46 bytes of `SubtreeHeapData`: flagged when the 32-bit `error_cost` at offset 32 is
  not zero, or bit 1 (`is_missing`) of the byte at offset 45 is set. An inline root, a closed parser and a failed
  read report flagged; the last two with the error. It makes no guest call.
- `(*tsErrorRun).run`, the read's one run of the error query (LX-53b N-D2a), reads the flag first. Clear with no
  error: the report is clean and the query does not run. Otherwise the query runs as before. `run()` on the base
  equals `tsextract.go:967-973` at `4b85860ab`.
- One engine-probe hook, `SetRootErrorFlagHook`, in `probe_hooks.go` only (tag `fathom_engineprobe`). It sees each
  flag read and may force it set. The product build carries the no-op twin.
- LX-53b's N-B1a reads, from this change: zero runs of the error query on a file whose flag is clear, exactly one
  on a file whose flag is set, never two. LX-53b's reading at `315142998` is unaffected: it was read on the tree
  before this change.
- The five named engine-probe tests are edited as N3c-D2.4 states. The door test's hidden-MISSING case is
  `pkg/lang/deps/testdata/needs/fixture/lib/e/e.go` read as Kotlin, one of the inputs the sizing probe listed
  outside C# (kotlin, error cost 610, no capture). It replaces the kotlin input F185-R6 withdrew.

## Fixtures

Frozen at 2026-12-12T08:04:31Z under F185 (the first freeze 02:37:05Z, superseded). The first flag read was at
08:11:52Z. No fixture changed after it. The digests of all 56 clean and error fixtures and the ordered inputs of
each entry point are in the table of N3c-B2a below. Refreezes, all ordered by F185 and made before any flag read:
elixir and tcl begin with a space, svelte with `\n<!-- c -->\n` (F185-R2); the hidden-MISSING fixture moved from
kotlin to csharp (F185-R6), the LX-3 case `JTokenIsValidWithMessages.cs` verbatim, MIT, Newtonsoft.Json 13.0.4
(`4e13299d`), provenance beside it.

## Bars

| Bar | Result | Figures |
|---|---|---|
| N3c-B1 output identity | met | 0 differences of 33,715 reads (9,382 pools, 24,333 LX-3), public and raw (22,636 raw door reads); skipped reads 9,178 pools (minimum 9,000), 4,336 LX-3 (minimum 4,000) |
| N3c-B2 unsound direction, real files | met | flag clear while `tsErrorCount > 0`: 0 of 7,536 distinct error trees (minimum 5,000) |
| N3c-B2a unsound direction, broken input | met | flag clear while `tsErrorCount > 0`: 0 over 25,437 inputs read, 11,200 with errors; 56 of 56 entry points reach 200 |
| N3c-B3 `TestRootErrorLayout` with the proofs of N3c-D4 f | met | green on 56 entry points, 112 fixture parses and the hidden-MISSING fixture; six proofs each fail |
| N3c-B4 cost | met | campaign run 2 (F232): a highest 0.9793 (LX-54j/headlessui, order A), no pool over 1.10; b 0.9355, 0.9286, 0.9299 in orders A, B and C; c, with no line, highest 1.0938 (LX-54j/headlessui), no pool over 1.10. Not disturbed under F227-R6 |
| N3c-B5 full gate | the delivered commit | the foreman's integration gate on the exact commit: the full gate with `engineprobe` and perfgate, and strict verify of every plan |
| N3c-B6 no holdout | by rule | per-blob reading limited on four blobs (F185-R3), below |

### N3c-B1 Output identity

- Populations: every read of the pools (the T83 manifest with the named skip of F167, read like any other
  member: 9,382 reads) and every read case of the LX-3 frozen corpus (24,333), regenerated by the sizing
  instrument's own code (`lx3c-sizing/sizing.py`, `pool_inputs` and `lx3_inputs`, which check every digest).
  Input stream sha256 `fefffe40...298f`.
- Instrument: `TestLX3cB1Output` (`internal/extractor/lx3c_output_test.go`), skipped without its two environment
  variables. Per read it writes the public `Result` of `(*lang.Reader).Extract` and, for a tags dialect, the raw
  `ExtractDoor` output (symbols, `DoorOut` with syntax report and fingerprints, reason) with every part asked
  for, as digests and the fields a difference is read by. The file names only symbols on the base. It was laid
  over a clean worktree of the base `26521f2cd`, outside the repository tree, and run there with the same Go
  toolchain and environment; the base worktree was clean after.
- Result: the base and built output files are byte-identical, sha256 `1e47d819...aeb8d9` on both, 33,715 lines.
  Zero differences in public, raw and incomplete. No base-side `syntax-query-failed` or engine fault needed a
  second read.
- Skipped reads, on the built tree only, under the engine-probe tag, in a second run over the same inputs
  (`lx3c_skipcount_engineprobe_test.go`, the hook of N3c-D2.3): a public read in which a flag read returned clear
  with no error. 9,178 in the pools and 4,336 in LX-3, the sizing probe's figures. The engine-probe run's output
  file is byte-identical to the product build's.
- Runs: built 640 s, base 746 s, skip count 667 s, `-race -p 2`, 2026-12-12 09:22Z to 09:57Z. Earlier B1 runs
  at 08:46Z were stopped for a timing slot and are void.

### N3c-B2 The unsound direction, on real files

- Population as counted before the first flag read and accepted by F185-R6: the files of the pools and the corpus
  cases a tree-sitter entry point reads, each as the tree `ProbeParse` gives, deduplicated by entry point and
  bytes. 7,536 distinct trees with `tsErrorCount > 0` of 20,820; 7,522 of 19,449 without `tree_sitter_helm`. The
  minimum of 5,000 holds on either.
- Flag clear while `tsErrorCount > 0`: 0. Flag set with count 0: 20, all `tree_sitter_c_sharp`, the 20 hidden
  MISSING cases of the LX-3 corpus.
- Instrument: `TestLX3cB2Population` with `FATHOM_LX3C_B2_FLAG`, input stream sha256 `cc7a673b...ba5e`, 80 s.

### N3c-B2a The same, on broken input per entry point

- The draw rule of the note, fixed before the freeze; the ordered-input digest as F185-R6 reads it. Go go1.27.4.
- Every per-entry figure of the flag run (clean and error fixture digests, draws, inputs, error inputs, ordered
  inputs digest) equals the freeze record: the run drew the same inputs.
- Flag clear while `tsErrorCount > 0`: 0 over every input of every entry point. Flag set with count 0: 149.
- Floors: 56 of 56 entry points reach 200 error inputs, so all eleven named do. None is under 20.
- Instrument: `TestLX3cB2aDraws` with `FATHOM_LX3C_B2A_FLAG`, 23 s.

| blob | entry point | clean sha256 | error sha256 | draws | inputs read | error inputs | flag clear, count > 0 | flag set, count 0 | ordered inputs sha256 |
|---|---|---|---|---|---|---|---|---|---|
| ada | tree_sitter_ada | 181c5d03f85732cab095c9d9d0ff310000c01e47af5f2decc8a802d7c0319a43 | b53d065c4f06a7a37883773e4e28d07de687572761163746eeeca6b46236f224 | 345 | 321 | 200 | 0 | 0 | 7fcfe34bc3db1366a82f904ba94014472139bdd23438d628ad896ceb7b6b1acc |
| astro | tree_sitter_astro | 7cdae4ce7d054e784a2e9b44dbc3b31e200c1c3099391485133dc0bb5431df1d | 94f5e5624b4b0927c382aee884fbab4c5418730adb9b87ae15b863fba15d407d | 698 | 630 | 200 | 0 | 0 | e4cec55a3b2d9ae70c9a0686f28a4b96206f10b20c722b257ed347cc43503e72 |
| bash | tree_sitter_bash | b7246912d158c656d9c956b713e5739b1dce2e1ad95a54cc058d4165d6440cf0 | be7442a736867c43ca7eddea2450c7f73bdaa9b604baf40356ee668ecaad82ae | 2379 | 1637 | 200 | 0 | 0 | 87dbf0afdfb1fd762ad64971cb0d97515db7188b52cea84fac290e7b1005e7d8 |
| bicep | tree_sitter_bicep | 20b17055342a9b2f32b997b45c2babe82d1c842fc3811b68dc4df129912efa45 | 0e063e97426312dac09e98093787624dcd871ff7146e6d54c2e91e5fe956182a | 421 | 377 | 200 | 0 | 0 | d1f0d71b6d6cf591b817305e0402cdab2da4324e4afa5c4e0ddf59ab2f89f970 |
| c | tree_sitter_c | 74a3980a86c0b0d331091972e17dba8a66f1da493b5837dbb26d1c0a235a088e | b964357a78ff8f43c997b4738f046544fc76ff1a2f7114a7e93883e6d4bc20dd | 426 | 395 | 200 | 0 | 3 | 1773471a568f15d803fcf42b9b422a81063073ced6c0e183038a9aee110e90c2 |
| cmake | tree_sitter_cmake | 388bc8bead07aae56b907a5695a9795c2dcf14f9d2395dafeeea60deea9df33c | 3c0621772209b42369d87b5394eb08c1a3a715399ea8b2cb36f5d951d850a848 | 587 | 515 | 200 | 0 | 0 | 4d26eae196a7f19e1eb9d1bacb9e3b261aebb8aab6df279e049cfb4f231ef6bd |
| commonlisp | tree_sitter_commonlisp | 0362ce92964001b097956dcf2b8ae00a7e113b360d07b28456471e9a4518aea5 | 36be72af1f9b397fcfb15fad5d6f16d1ae5deccbdc2746e9bc5ef0704a11b212 | 855 | 695 | 200 | 0 | 8 | 7aba66dd9730d1692262c68e8e8e475c470d753d28248500d22f4ba888c48b63 |
| cpp | tree_sitter_cpp | 9a55c1fe811e7e02f9488760fb0855d9fa69788ea0142591ec47f9331d4d3d4e | 43e336a705a5b578f3310eb0687480af70ce1349c4ea29f5c46b6719a4149f4c | 425 | 398 | 200 | 0 | 0 | e238ab377f375dd78d41f0024796f2fb354d2abfda7024c1e40c47cec34fffd3 |
| csharp | tree_sitter_c_sharp | 07602c6c80bdfd0aabb8ffe8f489f98787e6ccf89030e22cfa3777758d77dcd7 | 19e43480a67ed3a581520012fcacf00a7cb748e936c8e489821e318a6205d8e8 | 322 | 300 | 200 | 0 | 0 | a49b7df09dc43ff7f41416c0db2742aab35bfe1d5c065f43f9fea4cbb5439ded |
| css | tree_sitter_css | ac3cade7a29d1ad2aff8286877d52831db0cf5cf217a88ff39530c531aadf292 | df9a6c5478ef1949122051ddfb75f4f10622dd02ff1a43db8eea7219f9b98f1c | 500 | 434 | 200 | 0 | 0 | 9a8c3f2f85574fae4094cc0cc9a94819ccc5df454cf68cc07debccc30cba977c |
| cuda | tree_sitter_cuda | e1cc329b4c3751f991e9b360e116735b31a5ce955a85a9592e2929c238c440b4 | 17e5751108e69717ed6d9477a0e15aab17b8022116b807f6ea8dc047f06d8c71 | 411 | 377 | 200 | 0 | 1 | f43e54ea6087e0cde481a0882172df55c1f06ba83cfcf271dd92b43c12af97f3 |
| dart | tree_sitter_dart | 41d566dc82ef7fb10d14c0526bd8957ef659728d64cfddb18f7d946333a1cfc7 | d19a247ee63654eb966244dc1cac17e4c8d4992aaf5c4ccfa9102cc079d431ba | 382 | 361 | 200 | 0 | 0 | 818443bff07fe10a0c4b2a153b21f3f44bcacb80b765cba281b9001e4aa0fd22 |
| dockerfile | tree_sitter_dockerfile | 77e4f980ce00639a2796d27e1e4551f34e4f51d9f0e24138183ecee10d53b97e | 951e26b82ce0339ce1ddc1c4b50d79a57754f1c0b5d215b94ad3ad2829bf7d00 | 501 | 432 | 200 | 0 | 0 | bd6bf732bb14ec0947b967c3c3253539d805f1c1540c9d1d77d85cb9eb091166 |
| elisp | tree_sitter_elisp | 9817bc30367a8d8138a8c485c139dfe26665976185477fb6ad845c315b9326b4 | 0e328808595f5053e5872fd00057f1a8cdb7d3c46741a4eaf4c8e9327e9c8a87 | 887 | 796 | 200 | 0 | 0 | 14077567da39376ab4e6f68c2affe0e9c6c13431a1fc4b63bc34c32463d28b3d |
| elixir | tree_sitter_elixir | ae8ff26d33926ab18b825c6e9a110b21f445b02b6458648f4827196f71162083 | 7e856a346fd83dba7c8dc93b3bd085d9d1573ae93350175057c9ce9093ba3dab | 493 | 424 | 200 | 0 | 2 | 6070f31d95cf0654dca090700ca6f82a9ef8396ca21b2977d0d590e794dbb9ff |
| glsl | tree_sitter_glsl | 6f26ff96201482dc2a9188c2f22a34cc7d6a2e32f8478c2c20d023eeab3c7473 | 0095b7c78d04d933aea8f2d739f22c6811dee7412e724663978c8fcdaec34183 | 408 | 371 | 200 | 0 | 1 | 98ed9b15548a7ba91aea7237feb1d0bacff061b7bb65a28c1f89b766c7ba95a4 |
| gotemplate | tree_sitter_helm | 1b97083815a8136ec6c12c72e0f7c05070193568b07d094dbd2d86e8b9bf7714 | a7f9e989902163c26d45bc2b40ad0436092af9b708730cf22a90d605c3d35b30 | 490 | 427 | 200 | 0 | 0 | 0c565b05c100435028dd454a4cd8ac72ad51a4a3db11200d1b97db87c6bbcbd8 |
| graphql | tree_sitter_graphql | c7d796597827c520dfd18656b341068a091fbca1a1f67882b9de8f29f1405da9 | 8e7822f657fc8bd8e6b0fdcefad0ff49c7bcd3ea56c2f425ecd06fe05fddd8db | 366 | 344 | 200 | 0 | 0 | 940d6909d6d90aac2b5dc500becf4dc6f896eb06932f792152906a0995a300d7 |
| groovy | tree_sitter_groovy | 820a0b24787919eb7129e1e48bf2637be2fc600f4881af44193592ed16483645 | 638f0df1776f6551f709be7c33009cb17412ac127aa2009afeda4af8bcdded8d | 738 | 645 | 200 | 0 | 0 | e4ef89a4dac383ae615590f6fb92223fa8e82df3452f12242f58121b4f70db29 |
| hlsl | tree_sitter_hlsl | cf75df4db367193297b74707e8f9aab5e5705f148a78de5b3c2e5461ce7209e4 | 6c4c4742b1ab7225ce3bbcacc9733f82adbd51211db7c41b1b006e6c0faac344 | 493 | 447 | 200 | 0 | 0 | 058429bdfc8b8f58e8459d0a40aa571d37e7f036d100472407f00cb68fe3cda3 |
| html | tree_sitter_html | ca2cb096df9dbfd15879d3abfa0e6e538c3e50f24ddc51071335cef666ec1135 | a5fb31d66ae2779a05c1621b535cda8f08e1f86a9d7730d701cf4bc77a8eba2a | 554 | 499 | 200 | 0 | 2 | 84d08d43562b068fc72c63f1119cd7496938bcdec164e81bca3872b030ac0092 |
| java | tree_sitter_java | cfc700fc680f99482bbbd1f136d899af3edab2f051326e548d0fd332b0ebd753 | 71993b177fe9eeb5d9cb26bd4a6257579036dc4a77d4e45dcf412554dc4df3cb | 360 | 319 | 200 | 0 | 0 | b63bf7fbea94ff2fa36e7e85f258163d5e3002f110bd91fb006468c770bf89f5 |
| javascript | tree_sitter_javascript | 99662344531cf8cdd7aff886524f794565c015d3708e1add0ae893ae290863fc | 9cb436eb2294f44839af2e49b7cf6ff8097e96ffd694365bd4fa4323358f0495 | 324 | 313 | 200 | 0 | 0 | 7955a40a5225d2574552af7c324cd0164f9403d7c5791ed7fa5a1e169a04c399 |
| jinja2 | tree_sitter_jinja | 782fc3e4e2224aeef557f832af8fd6478c6f6827caf559ef12189244cc7c3c93 | 6b291fd54ba00d0ebd0119f939c208d73ac75c700d5fc2777e1d9d207fbcdd81 | 476 | 438 | 200 | 0 | 0 | df06b16dfbc5f186082756d1c033d8b77635d755110992cd843337c4e5724600 |
| kotlin | tree_sitter_kotlin | baec0d92ae7154f230d68dbffa5185e978bcfe8be7de55c6c92a4478095f51b9 | 422758d45b45f163c4f84a3b451a7d70fcf34fd962f92fe092665d3f1b54b3e8 | 409 | 368 | 200 | 0 | 5 | 7df85c8318cb74a6b56f7be903f6fc38421299facaf702252a0c17fc4b508f6f |
| lua | tree_sitter_lua | 1db468a4bb813887d36fbaa647481ac298546b529ebc4e9a83296890c58057e3 | 9a4bcf49e1e2cc375231b653f141008fa3fd4874d52e445770f670134f1cef98 | 402 | 364 | 200 | 0 | 0 | b865494d9c0c645a4c460f910eb5b57494762c9306018cd6d77c478c179509fd |
| luau | tree_sitter_luau | 74baeb449bbd8deee7718d5869a5fb1550ce237dc0052f4e57fbe37daae35613 | 753060364bbe00a5d5efde38bd706b16e0e5d70e24ab5b6608d955c9401f31f6 | 366 | 346 | 200 | 0 | 0 | 5b05b958dbc58fc970984d02859cf0d8980f2641532de56bf348fc5ba01e423e |
| makefile | tree_sitter_make | 1b8f36b5646e5aba771f1e4f1d177a696d3cb99f2c82820f73b4658e65d0e0e0 | 60b30e808010ede99f27ac8b34132009a36aef846405025a81557f1c3a08a468 | 771 | 669 | 200 | 0 | 69 | d7e49df21d76073fa37f997618e87e65101d806c78430c160121e5ee042b23de |
| matlab | tree_sitter_matlab | cf283cbf4f0b3029ea611458e516a218a222618baf3f55a8bfa15483689ecf5e | 691224d878f68f2079ba0117b002d27a62f010b26bd35803ecf94eeebcb51701 | 442 | 401 | 200 | 0 | 0 | 5e6189298b9ce5f8cb64fd1d793c711d4a583cb3ddbef8cb5d4d530ff5ff419c |
| meson | tree_sitter_meson | fbd0890807cef7a0254b1d87b45644cd99a129b618b5ea9e668f22c46dbd7f56 | 23e029b9ebf6be08839980d3f3e7c3a9595f230eddc297444cdd729ef434c116 | 527 | 490 | 200 | 0 | 0 | 2d01bf13d180ba54a14c9124a950b236050a8ad8955be5d373f313175eeecb6d |
| nix | tree_sitter_nix | f7c5b70c2ddd77516d04e1adbddd8b18b7508e72fc910a40bbdb581ab393d63d | 529477808b92ce560fa8be570014e5541202886478afb1766605264c094d51d9 | 422 | 374 | 200 | 0 | 0 | 098500e53cfb1ad9e7c180ad3a6324537cdc00cdeb140019594c4aa1a8eb2382 |
| objective-c | tree_sitter_objc | a0d0544265fbc35fb2799b953d1827a15b614166e10f116ec46290ec998c64cd | 21423fef9d63f3219c6eb1b41d45dab243a2f04857f6b977e1d00fbe77e9f5e2 | 404 | 379 | 200 | 0 | 0 | 3dadb82343af75e228ff4807e6897e891e495c81a8a5de307513705a9cef1326 |
| perl | tree_sitter_perl | 1069d48aa2c83df010540470b4fc5c2e5f4975887413a63c56ecdc4a1205f9db | 20ad5a25560aecbcb7d323a4b327f41de565a92c1642d93b73155b0b9c67d8b3 | 476 | 434 | 200 | 0 | 2 | 19111ff0c17491d3f88893a3fe485be102c940419de3b28aac0f39ff24b782b5 |
| php | tree_sitter_php | a45078c62e3407f781f7d9d6baba503fd2879b6263d8f27552fb3dafe3a97363 | c233a146800c8710ad4e66e44f00e490342d665a8033b879ce6e3e7848aafd5f | 373 | 323 | 200 | 0 | 0 | 254a0523838879b6b4a9dfca2744f8f1ff85dab338732a40865dc86685624131 |
| powershell | tree_sitter_powershell | 5aeaf8c014c6929c2c170f6019e518689ea3e13c2ff2437d2630c594f28f5e6b | de644456f01b181f1f47c6e7995c67d56fcd3c0b303bee8fd320ca83e115cf77 | 555 | 481 | 200 | 0 | 1 | c037631fecbf88591815af3abf5c143cc68d36fc88afe96ade18648be0b6f29d |
| prisma | tree_sitter_prisma | 96a34e6e60ec9ff6a62aafb5a7dba5477e33953e2c96aa581b1fa92f17349e12 | c2f59a8acba90b3b07c7bc28bbd9fcbaa1de7157b39f26590ef169197e4a63b6 | 425 | 388 | 200 | 0 | 0 | d341d5bf8342b31f6e21f7694fac535d45c8124e6db025ebae5c93984675680a |
| protobuf | tree_sitter_proto | 8f04c621998ccd419f365649543799accadfbf4e62756733917d44fd4a0172b1 | 36f83d3994fb1dfc5354b9e9c0b02fb3dd8744efad2e0a5a980b7b0e88241113 | 375 | 342 | 200 | 0 | 0 | 8a0e7fba6a5b8163e4e49ebf529375263ca54fc27c408417aea691252eab14b2 |
| python | tree_sitter_python | d1b08d1d314dccbf03144e5c9dd2460b5448475fed8356d7916712315b983203 | 1a74a679f4c3a103c671f3389e7042becc2200cce5f99d73e980b1d17f6f4406 | 831 | 716 | 200 | 0 | 1 | a78116deea3a1ff847f4b124fba5da78c704a4f4bd13342ad358203aa33c8464 |
| r | tree_sitter_r | a6e57bef89de60457dc8e9090513924065bff4a91e54c6c985b6d6b8d9d487fe | ead2efbbe055501e30bfdefe75631ab0e47bb58e1c3b72b9a04a5ad88bd6e79e | 682 | 526 | 200 | 0 | 0 | a90c3dc8523c43f6f110f0254f9b4e6b9a2d559745e91a1df6ccd1dafffd647e |
| ruby | tree_sitter_ruby | 1017b3f0846cc7e76db9fe89d445ccd8ff56e847dc6c78a3c42bd5d8b265483a | 2f8ce65b9fa0644c7a61af20c3f1bba433bf963ebb8e8b242191422f4a0d4074 | 511 | 438 | 200 | 0 | 0 | 7c250a349d9b6848233c5b1356bf25868ec580e72e1393230e9ef2550f817c7e |
| rust | tree_sitter_rust | e6612eb7f727cbe01549f6354ffb408592bdaf7e448b7b31cb709686d12a9d54 | baef6db5c5710dbb0355791a501cd3feecee4f56986eadf0b971fab436759f91 | 376 | 334 | 200 | 0 | 0 | 9f4af93d4216d3e0a4d974d695a01dc6510f656d1d37b64f12b54c5d74c92627 |
| scala | tree_sitter_scala | 4b3cc921066f4cd7a0550808e781cc34dab0a0549cb38700bd075d8e1187e384 | 0b9a6302deee5a51a49be6c59e317d227321898c5748d0a19f6f2248a0b5e14d | 394 | 368 | 200 | 0 | 0 | d43622c68f8defa4df970dcafa534046aa8d2204a9a7571c642ebd0621518559 |
| scss | tree_sitter_scss | fcc401b12c828259d0fa78c900153a986b76ba3bf9d37e6699fb5e660d24d516 | bbe905f51c7388cc57358d21e6ee45807d0bfcdfd4694d67eaf40fa4c2691357 | 463 | 438 | 200 | 0 | 5 | 6ab4d3a990a98bdeaf8c8dd1f2543904c65b9388c482c4ccf3a56aaf7ad7958d |
| solidity | tree_sitter_solidity | 726de611acb5ed4890c10cd54e7ebefe545d1b6c439c0616f04c5151765114e8 | cccb0cd00aac41f41ffc77fa46ac52fd17b1eca13dcb8d7b4ddc3525b6d7cb9e | 349 | 306 | 200 | 0 | 2 | 81c4b034e924bbc019d99cbf011ae9425a60f3da40f7a63f67ba75875aca2bad |
| sql | tree_sitter_sql | de5b0d022b512923c5c2cea187ee8763f66c287d07c8a403d47c0939db25eb78 | 046b5cc2d56e700e47edcd076af076bbdeba175c10fbe006003db94b8b8f6fe8 | 483 | 456 | 200 | 0 | 3 | 165655dea4b18bc417bafd08097c7ab3f986a4ceb9b2c993e670b3c17a4224ee |
| starlark | tree_sitter_starlark | e9551981d7a57f04a1038ee1c9255c908fc4e6f4abb650ab0c048c0e4fa98b0b | 4fc639782622ca19ad1952b770a308d2feca9dc2096a8d72a1bfd4928449e42f | 499 | 432 | 200 | 0 | 2 | 5d187bc49fad25ca7722ee923e2d48ade2384df6da3a61e97e55af93ab97c998 |
| svelte | tree_sitter_svelte | 0cc70c785f0ad120786c1fdf1572e654e9dd1b2dd99551283cbf60b8c036605c | 2a4623f34b95400c870d4c3fd2dd3d31958f4d286e8b0f14ce5149dd2715473e | 616 | 524 | 200 | 0 | 13 | 3d72fd5b5f98423e2f2db0c8f898cbf16d7c858e2cbb3c9d266b94ba76044799 |
| swift | tree_sitter_swift | 5a7a6ce1c9b8b93ae075937a841e26e2abcd24f86755988be912e94733fbc2a7 | f5cb7f8ae01c2eb89a52205dbb7a694f260f4dee635e89f23593cee3f90c8824 | 311 | 291 | 200 | 0 | 2 | 24f2330461d2743a1dc3607615555e41742dfee868aa10fa37abb3e81c1be252 |
| tcl | tree_sitter_tcl | b9b18b850f67987998d67d0d3df251f972f4f3596c4ce107ecdc510c0d3ce517 | 6614bdb2541d2bd05129fac640323e9fef18d26bacc9793228be390544055e61 | 608 | 552 | 200 | 0 | 1 | c49f9c1a45bf6e4552b6b4d69253bafb04625b870ad74e1b8a41dc56d74f07d3 |
| thrift | tree_sitter_thrift | 3b424f59a92fdeb6e8da1d61e9255964a30eeb64f551cef42ef4690883faa80e | 8639a3e5cc7d36261679202241244aedcc042f6925d2bf136cefefc0d066655c | 385 | 357 | 200 | 0 | 0 | bc3dc7f3a0449e5fd312fb68f1e69d2da3c86134441ce2ac9db14a358cc67b59 |
| typescript | tree_sitter_tsx | 8712195ab695b7b4064ceb55e899412977fa93421b685dd1b8a8f90b95619638 | d8cb7dd9d4024a883a74fcaa51ff8e7017b577e9105fb8448acc936b9d9cc9d7 | 587 | 562 | 200 | 0 | 0 | 45dbe538c32d41cde079882808cf23fc4f5b7c3074a6eceb8efd57db531666d3 |
| typescript | tree_sitter_typescript | 6e180b281ee51d9188746113fba90361d2187fbe3e13248079506192d2d27977 | d8cb7dd9d4024a883a74fcaa51ff8e7017b577e9105fb8448acc936b9d9cc9d7 | 315 | 306 | 200 | 0 | 0 | aa555f951ca55ac00d8dd713938a79ab2dd1ab6bb97637b05bd4399b915eb9df |
| vhdl | tree_sitter_vhdl | d07ad5ee5b471b99be576d28ce27b4c25e90b2da4db9f762cfed48d7934b5d57 | e89c037daad370c4b25a33eb591f28bd54059ceadfd333589b1c473e5fa249ef | 322 | 305 | 200 | 0 | 0 | 39f2b7bfd3c3dbc7621ab7d6516791ccf2d468bb1fc9c338296375874b07c857 |
| vim | tree_sitter_vim | cc45191ee6b68f6758523bf0a606876f766a122bb8a18399fd35f3197068327f | d05e9746e8e53559784630a4fabf9057c190463dc5272c2112a8af10902bf7f9 | 439 | 423 | 200 | 0 | 14 | f4ddc6ba2af58055737c168c949b3d16e7bc88a3b29d24b76cf69406a038456f |
| vue | tree_sitter_vue | 327903aa5bbde969e0c998fb13264d9d2678dc6c9dde4d6decdbf6db035c3d24 | 37a9a45f628dfb05f603f3cc53fdfaee88f27bb5724d470350cea539ac335ef3 | 566 | 519 | 200 | 0 | 12 | 74ba7707edb20f8b3ff83a51c411a58e9f02f173c1579aeae355444f94857df0 |
| wgsl | tree_sitter_wgsl | 480ec900d89375ac6b7ea12b9d49b31fafd988d3ba596991bb02c098046bf278 | 8e731dfa9a688a921acae1486937d6375b88362eb7600b2863da83701ea4f826 | 346 | 330 | 200 | 0 | 0 | ec9cc6706b5fe91c9af57ffd0c794bc8e40670f9ea02475030c2cd9bdb828a97 |

### N3c-B3 `TestRootErrorLayout`

- a. The core tag and commit (v0.26.11, `64402de2`) and the offsets 32 and 45 sit together in `rooterror.go`. The
  test fails when the lock's `core` differs.
- b, c. For all 56 entry points: the clean fixture is at least 300 bytes and five lines, reads flag clear and no
  error-query match; the error fixture reads flag set and a match. The structural canaries hold on both, the row
  canary (row word +8 plus row word +20 equals the row of `ts_node_end_point`, row word +20 above 0) on both. Root
  padding is above zero on 52 entry points and exactly zero, equal to the start, on the closed list of F185-R3:
  `tree_sitter_commonlisp`, `tree_sitter_r`, `tree_sitter_helm`, `tree_sitter_jinja`. A missing fixture fails.
- d. The hidden-MISSING fixture (csharp, verbatim LX-3 case) reads flag set and 0 matches.
- e. A closed parser reads flagged with an error.
- f. Each proof is a failing run of the test, the source restored after:
  - error-cost offset 36: every clean fixture reads flag set (56 failures);
  - error-cost offset 28: every clean fixture reads flag set (56 failures);
  - core tag constant `v0.26.12`: fails at the core check;
  - a lock row added in the test with no fixture: fails with no clean fixture;
  - `tree_sitter_commonlisp` taken off the list: fails, padding zero off the list (F185-R3);
  - `tree_sitter_python` put on the list: fails, padding above zero on the list (F185-R3).
- g. Time in the ordinary test step under `-race -p 2`, GOMAXPROCS 4: TestRootErrorLayout 62.7 s, the whole tsengine package 219 s (10:02Z on 2026-12-12); the first measure, before the flag, 66 to 78 s over five runs.

What the list costs (F185-R3): on the four listed blobs the padding word cannot be told from any zero word, and
"padding plus size equals the end byte" reduces to the size word alone. Each blob holds its own copy of the core
and nothing on main checks a blob against the core pin, so the other 52 say nothing about these four. The row
canary, the size and symbol canaries and the flag agreement are what bind the layout on them. N3c-B6's "held per
blob" reads with this limit. The leading shapes tried on the four are in the freeze record of the lane: 31, 21,
31 and 31 shapes, each with the grammar's own comments, all padding zero.

### N3c-B4 Cost: met

Lines (LX-NOTE-3c v2):
- a. Every pool at most 1.10, at the highest of three orders, built `cd1e61c6a` over base `26521f2cd`.
- b. All pools together, total processor time built over base, at most 0.99 in each order.
- c. Built over `c17fbd141` per pool, with no line. Any pool over 1.10 is named.

Method:
- The cost timer of LAND-196: `cost.py` `b2e014e6` and driver `main.go` `7c482379`, unchanged.
- The 24 T83 pools: `subjects.json` `752aad01`, the pools manifest.
- The sizing's orders file `fa136da6`, with orders A, B and C, its warm-up files and the named skip of F167-R2.
- Every process through the lane's Go lock at GOMAXPROCS 4.
- Binaries prebuilt outside the slot, under six seals.
- The verdict script `b4_verdict.py` (`b0645b04`) reads bars a, b and c from the nine records through
  `cost.py ratios`. Its `verdict.json` is the ratios file: per-pool ratios against base and against `c17fbd141`.

| Driver | SHA-256 | Role |
|---|---|---|
| `b4.sh` | `87983332` | sealed driver, as re-sealed by F228-R2: one line of its sampler (first seal `542e7e29`) |
| `d1.sh` | `93ccd765` | diagnostic N3c-D1 (F229-R3 a), baseline binary only, ungraded |
| `c1.sh` | `dbb05496` | campaign driver (F232-R2): `b4.sh` plus one ungraded baseline process in order B before the nine, written outside the directory the verdict reads |

Disturbance (F227-R6, fixed before any reading): a run reads `disturbed` when either test trips.
- Test a: the three orders' all-pools figure differs by more than 0.02.
- Test b: the three baseline totals, or the three built totals, differ by more than 2 percent.

A disturbed run grades no bar.

The runs, in order. Every run used the same binaries and pools.

| # | Run (ruling) | Time (UTC) | Outcome | Test a | Test b, baseline | Test b, built |
|---|---|---|---|---|---|---|
| 1 | `b4.sh`, first seal (F227) | 12-12 21:12 | void: the sampler exited 141 before any timing process (F228-R1) | none | none | none |
| 2 | `b4.sh` run 1 (F228) | 12-12 21:35 to 21:45 | disturbed | 0.0216 | 2.567% | 0.454% |
| 3 | `b4.sh` repeat (F227-R6) | 12-12 22:45 to 22:55 | disturbed; `not reached` for the sealed driver (F229-R1) | 0.0199 | 2.286% | 0.305% |
| 4 | `d1.sh` diagnostic (F229-R3) | 12-13 01:27 to 01:35 | ungraded; reading a, a first-process effect (F232-R1) | none | none | none |
| 5 | `c1.sh` run 1 (F232) | 12-13 02:23 to 02:34 | disturbed | 0.0193 | 2.405% | 0.800% |
| 6 | `c1.sh` run 2 (F232-R3 d) | 12-13 03:06 to 03:17 | graded: met | 0.0069 | 0.635% | 0.161% |

- Heavy work on the host was held for 30 minutes before runs 4 to 6 (F229-R3 b, F232-R3 a), and each ran under
  load as found. The foreman's samples are filed with each run.
- The quiet reading before each `c1.sh` run describes the host before the warm-up (F232-R6).
- In runs 2, 3 and 5 test b tripped on the baseline totals alone. The built totals stayed within 0.801 percent.
- The diagnostic read the first process 1.649 percent under the later order B mean, and the means of orders A, B
  and C within 0.306 percent.
- The warm-up of run 5 read 65.802 processor seconds and that of run 6 read 65.787. The driver's verdict line
  printed MET in runs 2, 3 and 5. None of those is a grade (F229-R1).

Run 6, graded:

| Order | Base CPU (ms) | Built CPU (ms) | Built over base |
|---|---|---|---|
| A | 66,416.739 | 62,130.301 | 0.9355 |
| B | 66,838.409 | 62,065.708 | 0.9286 |
| C | 66,705.429 | 62,030.608 | 0.9299 |

- a. The highest pool, at the highest of three orders, is 0.9793 (LX-54j/headlessui, order A). No pool is over
  1.10. Met.
- b. 0.9355, 0.9286 and 0.9299, each at most 0.99. Met.
- c. Built over `c17fbd141`, the highest is 1.0938 (LX-54j/headlessui). No pool is over 1.10, so none comes to the
  architect. LX-53b's own accepted cost is inside that figure.
- The warm-up (order B, ungraded, in no test) read 65,786,754,000 ns.

### N3c-B5 The full gate: on the delivered commit

Read by the foreman's integration gate on the exact delivered commit: the full gate with the `engineprobe` step and
perfgate, and strict verify of every plan. Under the build note, a red gate lands nothing.

Before delivery the lane read, on the bars' built tree with `-race -p 2`:
- the engine-probe step as the gate runs it;
- vet with and without the engine-probe tag;
- the packages internal/extractor/tsengine (219 s), internal/extractor (411 s) and pkg/lang (436 s).

The lane did not read perfgate, the tenancy lint or any other gate step.

### N3c-B6 No holdout

The claim is that a parser state implies a query result, not a claim about a corpus. The runtime is one source,
measured on all 56 entry points and held per blob by N3c-D4 b, within the limit of F185-R3 above.

## The chain behind the gate (N3c-D3), and its tier

The gate relies on one direction: flag clear means the error query has no capture. The chain, read from the
runtime source at v0.26.11 by a worker of the lane (K2 fact sheet F4):

- i. Every ERROR node and every error_repeat node costs at least 500, at any width.
- ii. A lexer ERROR leaf costs 0. It is always inside an error_repeat or an ERROR node.
- iii. A parent skips the cost of an error_repeat child. An error_repeat sits only inside an ERROR or an
  error_repeat, or is the root with its own cost.
- iv. A MISSING leaf costs 610 through `ts_subtree_error_cost`, inline or on the heap.
- v. Rebalancing after the parse sums the same leaves again.
- vi. No tree is edited or reused, no included ranges are set, and a cancelled parse returns no tree.

Tier: read by a worker. A cold reviewer found no counter-case from memory of the source and could not open it.
The soundness of the gate rests on the lane's reading of the runtime source at the pinned core and on
measurement. Nobody has proven it (F176-R5). Links ii, iii and v have no other guard than the measurements of
the sizing and the bars N3c-B2 and N3c-B2a.

The other direction is not relied on: a hidden MISSING terminal sets the flag with nothing for the query to
match. Then the query runs and reports what it reports today (LX-53t).

## Registered, not built

- LX-3d: K3, the error patterns joined to the tags query. Triggers, any one: a stop under N3c-B2 or N3c-B2a, an
  upstream change to how the error cost is computed or to what `ts_node_has_error` means, a re-pin that moves an
  offset this reader uses.
- LX-3e: a count of what the same flag would save at the pre-parse step, which runs the error query once per file
  for five dialects.

## Receipts

`lx-3c-clean-root/`: `b1-compare.json` (the base and built line comparison), `b1-skips.json` (the skipped reads),
`b2-flag.json` and `b2a-flag.json` (the flag runs), with `SHA256SUMS`. The B1 output files are not kept: they are
byte-identical, sha256 `1e47d81996b31fa003fa247e21302dfc3d8eb54ed8dedd8ae72b3bfe21aeb8d9`, and either tree
regenerates them from the input stream (sha256 `fefffe4008b0b4a6f9aadc3491d663a88acd95d8c447560f43abcfa8d6ad298f`).

`lx-3c-clean-root/b4/`, with its own `SHA256SUMS`, holds the receipts of the graded run 6:
- The nine records (`1-base-A.json` to `9-c17-C.json`) and the warm-up record (`0-base-B-warmup.json`). These are
  byte-identical to the run's files.
- `verdict.json`. Its quiet samples carry the home directory as `~` (ADR-011): run sha256 `566e7762`, committed
  `8a998f52`.

The records of runs 1 to 5, the run log and the foreman's samples stay in the lane's custody directories:
`out-void-run1`, `out-disturbed-run1`, `out`, `out-d1` and `out-c1-disturbed-run1` with its warm-up.
