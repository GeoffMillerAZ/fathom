# LP2-160 moved view grades

A view now grades over the facts that apply to its dialect. It skips a not-applicable fact. A view with no applicable fact reads not-applicable.

`outline`, `find` and `annotate` take the derived grade. A newly proven or partial grade in any other view is capped unmeasured, because no reading covers that view there. This file is the reading each such cap cites. It grades nothing as measured.

The capped cells are:

- `delta`: cloudformation, docker-compose, dockerfile, github-actions, helm, kubernetes, kustomize, terraform
- `facts`: docker-compose, github-actions, go, javascript, python, rust
- `needs`: docker-compose, github-actions, kubernetes, kustomize
- `pathrefs`: go, javascript, kubernetes, python, rust, typescript
- `sbom`: c, cpp, csharp, go, java, javascript, python, rust, typescript
- `treedelta`: dockerfile

CSS and Go templates joined the generated table, so they lost the view fallback for `occurrences`. Their new cap keeps that grade unmeasured and cites the LX-55a reading.

## Every moved grade

| dialect | view | before | after |
| --- | --- | --- | --- |
| c | facts | not-applicable | unmeasured |
| c | pathrefs | not-applicable | unmeasured |
| c | sbom | not-applicable | unmeasured |
| c | treedelta | not-applicable | unmeasured |
| cloudformation | annotate | not-applicable | unmeasured |
| cloudformation | delta | not-applicable | unmeasured |
| cloudformation | find | not-applicable | unmeasured |
| cloudformation | outline | not-applicable | unmeasured |
| cloudformation | treedelta | not-applicable | unmeasured |
| cpp | facts | not-applicable | unmeasured |
| cpp | pathrefs | not-applicable | unmeasured |
| cpp | sbom | not-applicable | unmeasured |
| cpp | treedelta | not-applicable | unmeasured |
| csharp | facts | not-applicable | unmeasured |
| csharp | pathrefs | not-applicable | unmeasured |
| csharp | sbom | not-applicable | unmeasured |
| csharp | treedelta | not-applicable | unmeasured |
| docker-compose | annotate | not-applicable | proven |
| docker-compose | delta | not-applicable | unmeasured |
| docker-compose | facts | not-applicable | unmeasured |
| docker-compose | find | not-applicable | proven |
| docker-compose | needs | not-applicable | unmeasured |
| docker-compose | outline | not-applicable | proven |
| docker-compose | rollup | not-applicable | unmeasured |
| docker-compose | treedelta | not-applicable | unmeasured |
| dockerfile | annotate | not-applicable | proven |
| dockerfile | delta | not-applicable | unmeasured |
| dockerfile | facts | not-applicable | ceiling |
| dockerfile | find | not-applicable | proven |
| dockerfile | outline | not-applicable | proven |
| dockerfile | treedelta | not-applicable | unmeasured |
| github-actions | annotate | not-applicable | proven |
| github-actions | delta | not-applicable | unmeasured |
| github-actions | facts | not-applicable | unmeasured |
| github-actions | find | not-applicable | proven |
| github-actions | needs | not-applicable | unmeasured |
| github-actions | outline | not-applicable | proven |
| github-actions | rollup | not-applicable | unmeasured |
| github-actions | treedelta | not-applicable | unmeasured |
| go | facts | not-applicable | unmeasured |
| go | pathrefs | not-applicable | unmeasured |
| go | sbom | not-applicable | unmeasured |
| go | treedelta | not-applicable | unmeasured |
| helm | annotate | not-applicable | unmeasured |
| helm | delta | not-applicable | unmeasured |
| helm | facts | not-applicable | ceiling |
| helm | find | not-applicable | unmeasured |
| helm | outline | not-applicable | unmeasured |
| helm | treedelta | not-applicable | ceiling |
| html | annotate | unmeasured | proven |
| html | find | unmeasured | proven |
| html | outline | unmeasured | proven |
| java | facts | not-applicable | unmeasured |
| java | pathrefs | not-applicable | unmeasured |
| java | sbom | not-applicable | unmeasured |
| java | treedelta | not-applicable | unmeasured |
| javascript | facts | not-applicable | unmeasured |
| javascript | pathrefs | not-applicable | unmeasured |
| javascript | sbom | not-applicable | unmeasured |
| javascript | treedelta | not-applicable | unmeasured |
| kubernetes | annotate | not-applicable | unmeasured |
| kubernetes | delta | not-applicable | unmeasured |
| kubernetes | facts | not-applicable | unmeasured |
| kubernetes | find | not-applicable | unmeasured |
| kubernetes | needs | not-applicable | unmeasured |
| kubernetes | neighbors | not-applicable | unmeasured |
| kubernetes | outline | not-applicable | unmeasured |
| kubernetes | pathrefs | not-applicable | unmeasured |
| kubernetes | rollup | not-applicable | unmeasured |
| kubernetes | treedelta | not-applicable | unmeasured |
| kustomize | annotate | not-applicable | unmeasured |
| kustomize | delta | not-applicable | unmeasured |
| kustomize | facts | not-applicable | unmeasured |
| kustomize | find | not-applicable | unmeasured |
| kustomize | needs | not-applicable | unmeasured |
| kustomize | outline | not-applicable | unmeasured |
| kustomize | rollup | not-applicable | unmeasured |
| kustomize | treedelta | not-applicable | unmeasured |
| python | facts | not-applicable | unmeasured |
| python | pathrefs | not-applicable | unmeasured |
| python | sbom | not-applicable | unmeasured |
| python | treedelta | not-applicable | unmeasured |
| rust | facts | not-applicable | unmeasured |
| rust | pathrefs | not-applicable | unmeasured |
| rust | sbom | not-applicable | unmeasured |
| rust | treedelta | not-applicable | unmeasured |
| terraform | delta | not-applicable | unmeasured |
| terraform | treedelta | not-applicable | ceiling |
| typescript | facts | not-applicable | ceiling |
| typescript | pathrefs | not-applicable | unmeasured |
| typescript | sbom | not-applicable | unmeasured |
| typescript | treedelta | not-applicable | unmeasured |
