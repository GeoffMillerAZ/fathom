'use strict';
// T103-R7 control: real pinned TypeScript 6.0.3 + Prettier 3.6.2 on fixtures whose class is known by construction.
// LX54J_TOOL=<path to lx54j.cjs> runs the controls against another build of the tool (mutation check).
const fs = require('node:fs');
const path = require('node:path');
const { createHash } = require('node:crypto');
const toolPath = path.resolve(process.env.LX54J_TOOL || path.join(__dirname, 'lx54j.cjs'));
const { file, classify, ntokens, bodyTokens, native, ts, prettier, expansionSites, expandSites } = require(toolPath);
const sha = p => createHash('sha256').update(fs.readFileSync(p)).digest('hex');
console.log(`tool ${toolPath} sha256 ${sha(toolPath)}`);
console.log(`native ${sha(path.join(path.dirname(toolPath), 'native.cjs'))} typescript ${ts.version} prettier ${prettier.version}`);

// [name, source, expected, mode]; mode 'original' = LX54J_INPUT=original (Table A), else comma-expanded (Table B)
const cases = [
  ['text.tsx', 'export const A = <div>a     b</div>;\n', 'jsx-text'],
  ['struct.tsx', "export const A = <div className='x'>a</div>;\n", 'jsx-structure'],
  ['expr.tsx', 'export const A = <div>{f(1,2,)}</div>;\n', 'jsx-expression'],
  ['spread.tsx', 'export const A = <div {...f(1,2,)} />;\n', 'jsx-expression'],
  ['nested.tsx', 'export const A = <div>{c && <b>x     y</b>}</div>;\n', 'jsx-text'],
  ['nonjsx.tsx', "export function A() {\n  const x = 'a';\n  return <div>a</div>;\n}\n", 'non-jsx'],
  ['asi.tsx', 'export function A() {\n  return 1\n}\n', 'non-jsx'],
  ['mixed.tsx', "export function A() {\n  const x = 'a';\n  return <div>a     b</div>;\n}\n", 'mixed'],
  // J1/m3: the jsx-expression + non-jsx combination must stay mixed
  ['mixed-expr-nonjsx.tsx', "export function A() {\n  const x = 'a';\n  return <div>{f(1,2,)}</div>;\n}\n", 'mixed'],
  // J1/m1: pure insertions (no deleted token carries the change)
  ['insert-parens.tsx', 'export function A() {\n  return <div>\n      <span>a</span>\n    </div>;\n}\n', 'non-jsx'],
  ['insert-comma.tsx', 'export function A() {\n  return f(\n    aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa,\n    bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb\n  );\n}\n', 'non-jsx'],
  ['text.js', 'export const A = <div>a     b</div>;\n', 'jsx-text'],
  ['struct.jsx', "export const A = <div className='x'>a</div>;\n", 'jsx-structure'],
  // R4 expands every JSX tag boundary, so even this otherwise formatted body has an equal stream and changed span.
  ['unchanged.tsx', 'export const A = <div>a</div>;\n', 'equal-changed-span'],
  ['refused.tsx', 'export const A = <div>;\nexport const B = 1;\n', 'unknown'],
  // J2: original-bytes mode (Table A). The formatted source is unchanged under original input,
  // and span-changed under comma expansion, so the mode is proven to be in effect.
  ['mode-original.tsx', 'export const A = <div>{f(1, 2)}</div>;\n', 'equal-unchanged-span', 'original'],
  ['mode-expanded.tsx', 'export const A = <div>{f(1, 2)}</div>;\n', 'equal-changed-span'],
  ['mixed-expr-nonjsx-original.tsx', "export function A() {\n  const x = 'a';\n  return <div>{f(1,2,)}</div>;\n}\n", 'mixed', 'original'],
  ['insert-parens-original.tsx', 'export function A() {\n  return <div>\n      <span>a</span>\n    </div>;\n}\n', 'non-jsx', 'original'],
];
(async () => {
  let fail = 0, n = 0;
  const check = (name, want, got, extra = '') => { n++; const ok = got === want; if (!ok) fail++; console.log(`${ok ? 'PASS' : 'FAIL'} ${name} want=${want} got=${got}${extra}`); };
  for (const [name, src, want, mode] of cases) {
    if (mode === 'original') process.env.LX54J_INPUT = 'original'; else delete process.env.LX54J_INPUT;
    const res = await file(name, Buffer.from(src), null, { classify: true });
    const row = res.rows.find(r => r.name === 'A') || res.rows[0];
    const got = row ? (row.verdict === 'changed-stream' ? row.cls : row.verdict) : 'no-row';
    check(name + (mode ? ` [${mode}]` : ''), want, got, `${row?.perRun ? ' runs=' + row.perRun.join(',') : ''}${row?.cause ? ' cause=' + row.cause : ''}`);
  }
  delete process.env.LX54J_INPUT;

  // T105-R6: authored JSX text includes its full byte gap, including whitespace-only nodes.
  const jsxTexts = (src, tokenize) => {
    const sf = native.parse('control.tsx', Buffer.from(src)).sf;
    if (!sf) throw new Error('JSX text fixture failed to parse');
    return tokenize(sf, sf).filter(token => token.kind === 'jsx-text').map(token => token.text);
  };
  const textCases = [
    ['mixed JSX text keeps leading and trailing whitespace', 'const X = () => <div> \tleft  <b /> right \n</div>;', [' \tleft  ', ' right \n']],
    ['whitespace-only JSX text between siblings is retained', 'const X = () => <><A/>   <B/></>;', ['   ']],
    ['sole whitespace-only JSX child is retained', 'const X = () => <div>   </div>;', ['   ']],
    ['adjacent JSX tags with an empty gap have no text atom', 'const X = () => <><A/><B/></>;', []],
  ];
  for (const [name, source, want] of textCases) {
    check(`R6 native.tokens: ${name}`, JSON.stringify(want), JSON.stringify(jsxTexts(source, native.tokens)));
    check(`R6 stream: ${name}`, JSON.stringify(want), JSON.stringify(jsxTexts(source, ntokens)));
  }
  const commaText = 'const X = () => <div> left,right </div>;';
  const commaSF = native.parse('control.tsx', Buffer.from(commaText)).sf;
  const commaAt = commaText.indexOf(',');
  check('R6 expansion guard does not treat JSX-text comma as syntax', 'false', String(
    native.tokens(commaSF, commaSF).some(token => token.kind === ts.SyntaxKind.CommaToken && token.start === commaAt)));

  // T105-R4: every JSX expansion site is exercised alone and preserves token and formatter bytes.
  const expansionSource = 'const View = () => (<>\n  <section id="x" title="y" {...props}>\n    {value}\n    <span />\n  </section>\n</>);\n';
  const expansionFile = 'control.tsx';
  const expansionFixture = await prettier.format(expansionSource, { parser: 'typescript', filepath: expansionFile });
  const expansionSF = native.parse(expansionFile, Buffer.from(expansionFixture)).sf;
  const jsxSites = expansionSites(expansionSF).filter(site => site.kind.startsWith('jsx-'));
  check('R4 JSX expansion fixture exposes nine sites', '9', String(jsxSites.length));
  for (let i = 0; i < jsxSites.length; i++) {
    const expanded = expandSites(expansionFixture, [jsxSites[i]]);
    const expandedSF = native.parse(expansionFile, Buffer.from(expanded)).sf;
    const before = native.tokens(expansionSF, expansionSF).map(native.visible);
    const after = expandedSF && native.tokens(expandedSF, expandedSF).map(native.visible);
    check(`R4 site ${i + 1} (${jsxSites[i].kind}) preserves visible tokens`, JSON.stringify(before), JSON.stringify(after));
    check(`R4 site ${i + 1} (${jsxSites[i].kind}) preserves Prettier bytes`, expansionFixture,
      await prettier.format(expanded, { parser: 'typescript', filepath: expansionFile }));
  }
  const templateSource = 'const X = () => <div>{`a,b ${f(x,y)}`}</div>;';
  const templateSF = native.parse('control.tsx', Buffer.from(templateSource)).sf;
  const templateTokens = native.tokens(templateSF, templateSF).filter(token => token.kind === 'template');
  const templateSites = expansionSites(templateSF).filter(site => templateTokens.some(token =>
    site.offset > token.start && site.offset <= token.end));
  check('R4 template-literal positions are never expanded', '[]', JSON.stringify(templateSites));
  const emptyExpressionSF = native.parse('control.tsx', Buffer.from('const X = () => <div>{}</div>;')).sf;
  check('R4 empty JSX expression has no expansion site', 'false', String(expansionSites(emptyExpressionSF)
    .some(site => site.kind === 'jsx-expression')));
  const siteResult = await file('jsx-site.tsx', Buffer.from('function View(){return <i/>;}\n'), null,
    { classify: true });
  const siteRow = siteResult.rows.find(row => row.name === 'View');
  check('R5 equal body stream with changed outer JSX bytes is a JSX-site pair', 'true', String(siteRow?.jsxSitePair));

  // J1/m2: a change in only the `...` of a JSX expression container is jsx-structure (delimiters are
  // structure; the reading taken in the count). Prettier 3.6.2 makes no brace- or spread-only change on
  // any form probed ({}, {/* c */}, {<b />}, a={<b />}, a={"x"}, {...(c)}), so this control pairs two real
  // TypeScript 6.0.3 trees directly, through the same bodyTokens + classify path the count uses.
  const pair = (a, b) => {
    const sa = native.parse('p.tsx', a).sf, sb = native.parse('p.tsx', b).sf;
    const ea = native.list(sa).find(e => e.name === 'A'), eb = native.list(sb).find(e => e.name === 'A');
    return classify(bodyTokens(ea, sa), sa, bodyTokens(eb, sb), sb);
  };
  const sp = pair('export const A = <div>{...c}</div>;\n', 'export const A = <div>{c}</div>;\n');
  check('spread-dots-only (tree pair)', 'jsx-structure', sp.cls, ' runs=' + (sp.perRun || []).join(','));
  const br = pair('export const A = <div a={"x"} />;\n', 'export const A = <div a="x" />;\n');
  check('attribute-braces-only (tree pair)', 'jsx-structure', br.cls, ' runs=' + (br.perRun || []).join(','));

  // unmapped: a changed run whose token carries no native node cannot be assigned
  const sf = ts.createSourceFile('u.tsx', 'x', ts.ScriptTarget.Latest, true, ts.ScriptKind.TSX);
  const u = classify([{ kind: ts.SyntaxKind.Identifier, text: 'x', node: undefined }], sf,
    [{ kind: ts.SyntaxKind.Identifier, text: 'y', node: undefined }], sf).cls;
  check('synthetic-unmapped', 'unmapped', u);
  const t = ntokens(sf, sf);
  check('identical-streams-no-run', 'unmapped', classify(t, sf, t, sf).cls, ' (no-changed-run)');

  // T105-R6 supersedes the former J4 known limit: all text atoms use the complete authored byte gap.
  const atoms = src => { const s = native.parse('p.tsx', src).sf; return ntokens(s, s).filter(x => x.kind === 'jsx-text').length; };
  check('R6 <div> </div> whitespace-only single child atom', '1', String(atoms('export const A = <div> </div>;\n')));
  check('R6 <div>\\n</div> whitespace-only single child atom', '1', String(atoms('export const A = <div>\n</div>;\n')));
  check('contrast: <div> <b/> </div> whitespace siblings atoms', '2', String(atoms('export const A = <div> <b/> </div>;\n')));

  console.log(fail ? `CONTROLS FAILED ${fail} of ${n}` : `CONTROLS PASSED ${n} of ${n}`);
  process.exitCode = fail ? 1 : 0;
})();
