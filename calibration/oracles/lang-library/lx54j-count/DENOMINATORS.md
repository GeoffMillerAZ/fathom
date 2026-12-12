# LX-54j denominators, written before classification (T100-R3 step 2, T100-R4)

Written 2026-12-12T03:46:28Z. Unit: a body = one native-ready entry (native.cjs list, no reason) in a selected file. Refused or unalignable bodies stay in each denominator as explicit unknowns. Nothing is pooled into the 1,377.

| denominator | pin | files | bodies | of which bodyless | file manifest sha256 |
|---|---|---:|---:|---:|---|
| T50-R11 .tsx (react-bootstrap + headlessui) | see POOL.md | 289 | 1,377 | 2 | POOL.md 4bb7e98224bae2ee2f5429ded4b4ee11873245288d2920b1e081eed52b74328d |
| redash .jsx | 42fdf9d4a0fdb83841130ab78f69899a224f281b | 180 | 557 | 0 | manifests/redash-jsx.json 6ad121908e36c499017feae529042982e7fc71ec6549b1064168b30328eb441f |
| redash .tsx | 42fdf9d4a0fdb83841130ab78f69899a224f281b | 117 | 402 | 0 | manifests/redash-tsx.json 87b1de25387a3237e1838c342010bfd2f0bb44a14f478a22d3b3fbac520b3334 |
| grommet .js+jsx | 3e0b94b42b043a441b8e5ac4e20f6797306e5364 | 680 | 1495 | 0 | manifests/grommet-js+jsx.json ad70672363cb5ab59eb195c1a953bab864c0ee15e1a84f954284620cb77e14dd |
| grommet .tsx | 3e0b94b42b043a441b8e5ac4e20f6797306e5364 | 168 | 330 | 0 | manifests/grommet-tsx.json 7d3c256c6d50653fd6af0f66e9cff4bb815b2e098b980a61b2f1aafa11fed3db |
| excalidraw .tsx | a2ec2889babf7d2295469c6d90ebe77fae57df84 | 257 | 1026 | 1 | manifests/excalidraw-tsx.json d990caa05108470607622cec788aeeb82cc404b8cd4063a07c34fad9ddc6aaa6 |

Per extension: .jsx = redash only (557). JSX-bearing .js = grommet only (1,495 bodies in 680 of 1,023 tracked .js; JSX presence by the native TypeScript tree). Added-subject .tsx stays per subject (402, 330, 1,026). Native file refusals at enumeration: 0 in every group.
