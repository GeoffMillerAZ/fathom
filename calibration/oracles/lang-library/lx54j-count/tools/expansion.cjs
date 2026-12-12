'use strict';

const native = require('./native.cjs');
const ts = native.ts;
const templateKinds = new Set([ts.SyntaxKind.TemplateExpression, ts.SyntaxKind.NoSubstitutionTemplateLiteral]);

function jsxExpansionSites(sf) {
  const sites = [];
  const add = (offset, kind) => sites.push({ offset, kind });
  function visit(node) {
    if (templateKinds.has(node.kind)) return;
    if (ts.isJsxAttribute(node)) add(node.getStart(sf), 'jsx-attribute');
    else if (ts.isJsxSpreadAttribute(node)) add(node.getStart(sf), 'jsx-spread-attribute');
    else if (ts.isJsxExpression(node) && node.expression) {
      const open = node.getChildren(sf).find(child => child.kind === ts.SyntaxKind.OpenBraceToken);
      if (!open) throw new Error('JSX expression has no opening brace token');
      add(open.end, 'jsx-expression');
    } else if (ts.isJsxOpeningElement(node) || ts.isJsxSelfClosingElement(node) ||
               ts.isJsxClosingElement(node) || ts.isJsxOpeningFragment(node) || ts.isJsxClosingFragment(node)) {
      const children = node.getChildren(sf);
      const end = children.findLast(child => child.kind === ts.SyntaxKind.GreaterThanToken);
      if (!end) throw new Error('JSX tag has no closing greater-than token');
      const prior = children[children.indexOf(end) - 1];
      add(ts.isJsxSelfClosingElement(node) && prior?.kind === ts.SyntaxKind.SlashToken ?
        prior.getStart(sf) : end.getStart(sf), 'jsx-tag-end');
    }
    ts.forEachChild(node, visit);
  }
  visit(sf);
  return sites.sort((a, b) => a.offset - b.offset || a.kind.localeCompare(b.kind));
}

function expansionSites(sf) {
  const commas = native.tokens(sf, sf).filter(token => token.kind === ts.SyntaxKind.CommaToken)
    .map(token => ({ offset: token.end, kind: 'comma' }));
  return [...commas, ...jsxExpansionSites(sf)]
    .sort((a, b) => a.offset - b.offset || a.kind.localeCompare(b.kind));
}

function expandSites(text, sites) {
  const counts = new Map();
  for (const site of sites) {
    if (!Number.isInteger(site.offset) || site.offset < 0 || site.offset > text.length) {
      throw new Error('invalid expansion offset');
    }
    counts.set(site.offset, (counts.get(site.offset) || 0) + 1);
  }
  let expanded = text;
  for (const [offset, count] of [...counts].sort((a, b) => b[0] - a[0])) {
    expanded = expanded.slice(0, offset) + '   '.repeat(count) + expanded.slice(offset);
  }
  return expanded;
}

module.exports = { jsxExpansionSites, expansionSites, expandSites };
