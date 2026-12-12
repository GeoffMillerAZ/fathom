import json, hashlib, datetime
sha = lambda p: hashlib.sha256(open(p, 'rb').read()).hexdigest()
pins = {'redash': '42fdf9d4a0fdb83841130ab78f69899a224f281b', 'grommet': '3e0b94b42b043a441b8e5ac4e20f6797306e5364', 'excalidraw': 'a2ec2889babf7d2295469c6d90ebe77fae57df84'}
L = ['# LX-54j denominators, written before classification (T100-R3 step 2, T100-R4)', '',
     'Written ' + datetime.datetime.now(datetime.timezone.utc).strftime('%Y-%m-%dT%H:%M:%SZ') + '. Unit: a body = one native-ready entry (native.cjs list, no reason) in a selected file. Refused or unalignable bodies stay in each denominator as explicit unknowns. Nothing is pooled into the 1,377.', '',
     '| denominator | pin | files | bodies | of which bodyless | file manifest sha256 |', '|---|---|---:|---:|---:|---|',
     '| T50-R11 .tsx (react-bootstrap + headlessui) | see POOL.md | 289 | 1,377 | 2 | POOL.md ' + sha('POOL.md') + ' |']
for s, l in [('redash', 'jsx'), ('redash', 'tsx'), ('grommet', 'js+jsx'), ('grommet', 'tsx'), ('excalidraw', 'tsx')]:
    g = json.load(open(f'run/enum-{s}.json'))['summary'][l]
    m = f'manifests/{s}-{l}.json'
    L.append(f"| {s} .{l} | {pins[s]} | {g['files']} | {g['bodies']} | {g['bodyless']} | {m} {sha(m)} |")
L += ['', 'Per extension: .jsx = redash only (557). JSX-bearing .js = grommet only (1,495 bodies in 680 of 1,023 tracked .js; JSX presence by the native TypeScript tree). Added-subject .tsx stays per subject (402, 330, 1,026). Native file refusals at enumeration: 0 in every group.']
open('DENOMINATORS.md', 'w').write('\n'.join(L) + '\n')
