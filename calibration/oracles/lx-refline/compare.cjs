// F5 native occurrence comparison with F6 location availability. Inputs and native inclusion rules are the
// frozen LX-10 replay scopes. Keep diagnostics alongside the aggregate receipt.
const fs = require('node:fs');
const path = require('node:path');

const identifier = /^[\p{ID_Start}_$][\p{ID_Continue}$]*$/u;
const nativeClasses = new Set(['resolved', 'construct', 'object', 'dependent']);

function leaf(target) {
    const name = target.split(/\.|::/).at(-1);
    return identifier.test(name) ? name : undefined;
}

function bump(counts, key, n = 1) {
    counts[key] = (counts[key] || 0) + n;
}

function add(groups, key, value) {
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(value);
}

function symbols(result) {
    const owners = new Map();
    for (const [id, symbol] of result.symbols.entries()) {
        add(owners, symbol.key, {...symbol, id});
    }
    return owners;
}

// The public spans have no columns. On an inner declaration's first or
// last line, the native column alone cannot separate it from its enclosing owner.
function lexicalOwner(owners, line) {
    const all = [...owners.values()].flat();
    const enclosing = all.filter(o =>
        !o.name.endsWith('<module>') && o.line <= line && line <= o.end_line);
    const modules = all.filter(o => o.name.endsWith('<module>'));
    if (enclosing.length === 0) {
        return modules.length === 1 ? modules[0] : undefined;
    }
    const innermost = enclosing.filter(o => !enclosing.some(p =>
        p.line >= o.line && p.end_line <= o.end_line && (p.line > o.line || p.end_line < o.end_line)));
    if (innermost.length !== 1) return undefined;
    const [owner] = innermost;
    if ((line === owner.line || line === owner.end_line) && (enclosing.length > 1 || modules.length)) {
        return undefined;
    }
    return owner;
}

function nativeScip({subject, oracle, decoder, docPrefix}, publicFiles, counts) {
    const {scip} = require(path.resolve(decoder));
    const index = scip.Index.deserializeBinary(fs.readFileSync(oracle));
    const covered = new Set();
    const sites = [];
    for (const doc of index.documents) {
        const file = docPrefix + doc.relative_path;
        if (!publicFiles.has(file)) {
            bump(counts, 'native documents outside public files');
            bump(counts, 'native occurrences outside public files', doc.occurrences.length);
            continue;
        }
        covered.add(file);
        const lines = fs.readFileSync(path.join(subject, file), 'utf8').split('\n');
        for (const occur of doc.occurrences) {
            if (occur.symbol_roles & 1) {
                bump(counts, 'SCIP definition');
                continue;
            }
            const match = occur.symbol.match(/(?: |[\x23/.])([\p{ID_Start}_][\p{ID_Continue}_]*)\([^)]*\)\.$/u);
            if (!match) {
                bump(counts, 'SCIP non-method descriptor');
                continue;
            }
            const [row, column, end, last] = occur.range;
            if (!lines[row] || (last !== undefined && row !== end)) {
                bump(counts, 'SCIP unavailable single-line range');
                continue;
            }
            const bytes = doc.position_encoding === 1 || (doc.position_encoding === 0 && /\.(go|rs)$/.test(file));
            const tail = bytes ? Buffer.from(lines[row]).subarray(column).toString('utf8') : lines[row].slice(column);
            const name = match[1];
            if (!tail.startsWith(name)) {
                bump(counts, 'SCIP descriptor differs from written token');
                continue;
            }
            const after = tail.slice(name.length);
            if (!/^\s*\(/.test(after)) {
                const form = /^\s*</.test(after) ? 'generic or comparison'
                    : /^\s*!/.test(after) ? 'macro or non-null invocation'
                    : 'callable value or other non-simple form';
                bump(counts, 'SCIP excluded ' + form);
                continue;
            }
            sites.push({file, name, line: row + 1, col: column + 1, construct: 'SCIP simple method call'});
        }
    }
    return {covered, sites, version: 'see frozen SCIP adapter receipt'};
}

function sourceLines(subject, file, cache) {
    if (!cache.has(file)) cache.set(file, fs.readFileSync(path.join(subject, file), 'utf8').split('\n'));
    return cache.get(file);
}

function publicForm(line, name) {
    const forms = new Set();
    const tokens = line.matchAll(/[\p{ID_Start}_$][\p{ID_Continue}$]*/gu);
    for (const token of tokens) {
        if (token[0] !== name) continue;
        const before = line.slice(0, token.index);
        const after = line.slice(token.index + name.length);
        if (/\bnew\s+(?:[\w$]+\s*\.\s*)*$/.test(before)) forms.add('named construction');
        else if (/^\s*!\s*\(/.test(after)) forms.add('macro or non-null invocation');
        else if (/^\s*!\s*[{\[]/.test(after)) forms.add('macro invocation');
        else if (/^\s*</.test(after)) forms.add('generic name or comparison');
        else if (/^\s*\(/.test(after)) forms.add('explicit invocation');
        else forms.add('bare name expression');
    }
    if (!forms.size) return 'public spelling unavailable on reported line';
    if (forms.size > 1) return 'public spelling shared by different line constructs';
    return [...forms][0];
}

function nativeCompiler({subject, oracle}, publicFiles, counts) {
    const report = JSON.parse(fs.readFileSync(oracle, 'utf8'));
    const covered = new Set();
    const sites = [];
    const sources = new Map();
    for (const item of report.call_sites) {
        if (!publicFiles.has(item.path)) {
            bump(counts, 'native sites outside public files: ' + item.class);
            continue;
        }
        const name = leaf(item.name);
        if (!nativeClasses.has(item.class) || !name) {
            bump(counts, 'native excluded class or spelling: ' + item.class);
            continue;
        }
        covered.add(item.path);
        const line = sourceLines(subject, item.path, sources)[item.line - 1];
        if (!line || !(item.col > 0)) {
            bump(counts, 'native unavailable coordinate: ' + item.class);
            continue;
        }
        const at = Buffer.from(line).subarray(item.col - 1).toString('utf8');
        if (!at.startsWith(name) || /^[\p{ID_Continue}$]/u.test(at.slice(name.length))) {
            bump(counts, 'native coordinate does not show reported spelling: ' + item.class);
            continue;
        }
        sites.push({file: item.path, name, line: item.line, col: item.col, construct: item.class});
    }
    for (const file of Object.keys(report.active_lines || {})) {
        if (publicFiles.has(file) && !covered.has(file)) {
            bump(counts, 'compiled public file without an eligible native site');
        }
    }
    return {covered, sites, version: report.version, activeLines: report.active_lines};
}

function compare(opts) {
    const publicFiles = new Map();
    for (const raw of fs.readFileSync(opts.publicRead, 'utf8').trimEnd().split('\n')) {
        const file = JSON.parse(raw);
        if (!file.result.incomplete) publicFiles.set(file.path, file.result);
    }
    const absent = new Map();
    if (opts.presence) {
        const records = fs.readFileSync(opts.presence, 'utf8').trimEnd().split('\n').map(JSON.parse);
        const receipt = records.pop();
        if (receipt.misses) throw new Error('source presence proof failed');
        for (const site of records) {
            if (site.kind === 'no_line') add(absent, JSON.stringify([site.path, site.edge]), site);
        }
    }
    const exclusions = {};
    const locationAvailability = {};
    const locationRows = [];
    function accountUnreported(file, edge, reason) {
        for (const site of absent.get(JSON.stringify([file, edge])) || []) {
            bump(locationAvailability, reason);
            locationRows.push({...site, nativeScope: reason});
        }
    }
    const native = opts.kind === 'scip'
        ? nativeScip(opts, publicFiles, exclusions) : nativeCompiler(opts, publicFiles, exclusions);
    const truth = new Map();
    const candidate = new Map();
    const ownersByFile = new Map();
    const seen = new Set();
    const sources = new Map();
    const unknownNativeOwners = new Set();

    for (const file of native.covered) {
        const result = publicFiles.get(file);
        const owners = symbols(result);
        ownersByFile.set(file, owners);
        for (const [edge, ref] of result.references.entries()) {
            const name = leaf(ref.to);
            const definitions = owners.get(ref.from);
            const lines = ref.lines || [];
            if (!name || ref.to.includes('#.')) {
                bump(exclusions, 'public unavailable name or Go constructor alias', lines.length);
                accountUnreported(file, edge, 'no comparable written callee key');
            } else if (definitions?.length !== 1) {
                bump(exclusions, 'public ambiguous or missing owner', lines.length);
                accountUnreported(file, edge, 'no comparable public owner');
            } else {
                const owner = definitions[0];
                add(candidate, JSON.stringify([file, owner.id, name]), {edge, target: ref.to, lines, owner});
            }
        }
    }
    for (const site of native.sites) {
        const {file, name, line, col, construct} = site;
        const pos = JSON.stringify([file, line, col, name]);
        if (seen.has(pos)) {
            bump(exclusions, 'native repeated coordinate: ' + construct);
            continue;
        }
        seen.add(pos);
        const owners = ownersByFile.get(file);
        const owner = lexicalOwner(owners, line);
        if (!owner || owners.get(owner.key).length !== 1) {
            unknownNativeOwners.add(JSON.stringify([file, name]));
            bump(exclusions, 'native ambiguous or missing lexical owner: ' + construct);
            continue;
        }
        add(truth, JSON.stringify([file, owner.id, name]), site);
    }

    const counts = {matched: 0, publicPaired: 0, nativePaired: 0, comparableEdges: 0};
    const comparable = new Map();
    const residue = {};
    const rows = [];
    function miss(file, name, edge, site, construct, reason) {
        bump(residue, construct + ': ' + reason);
        rows.push({file, name, owner: edge.owner.key, declarationLine: edge.owner.line,
            target: edge.target, line: site.line, col: site.col, construct, reason});
        comparable.set(file, false);
    }
    for (const [key, expected] of truth) {
        const edges = candidate.get(key);
        if (!edges) {
            for (const site of expected) bump(exclusions, 'native-only edge: ' + site.construct);
            continue;
        }
        if (edges.length !== 1) {
            bump(exclusions, 'native ambiguous callee across emitted edges', expected.length);
            bump(exclusions, 'public ambiguous callee across emitted edges', edges.reduce((n, e) => n + e.lines.length, 0));
            const [file] = JSON.parse(key);
            for (const edge of edges) accountUnreported(file, edge.edge, 'ambiguous callee across emitted edges');
            continue;
        }
        const [edge] = edges;
        const [file, , name] = JSON.parse(key);
        accountUnreported(file, edge.edge, 'comparable edge, recovery not reported');
        counts.comparableEdges++;
        counts.nativePaired += expected.length;
        counts.publicPaired += edge.lines.length;
        if (!comparable.has(file)) comparable.set(file, true);
        const byLine = new Map();
        for (const site of expected.sort((a, b) => a.col - b.col)) add(byLine, site.line, site);
        const originalLines = new Set(byLine.keys());
        for (const line of edge.lines) {
            const sites = byLine.get(line);
            if (sites?.length) {
                sites.shift();
                counts.matched++;
            } else {
                const kinds = new Set(expected.filter(s => s.line === line).map(s => s.construct));
                const text = sourceLines(opts.subject, file, sources)[line - 1] || '';
                const construct = kinds.size === 1 ? [...kinds][0] : publicForm(text, name);
                const active = native.activeLines?.[file];
                let reason = 'public occurrence has no native site on line';
                if (originalLines.has(line)) reason = 'public multiplicity exceeds native on line';
                else if (active && !active.some(([first, last]) => first <= line && line <= last)) {
                    reason = 'public line inactive in every compiled configuration';
                }
                miss(file, name, edge, {line}, construct, reason);
            }
        }
        const publicLines = new Set(edge.lines);
        for (const sites of byLine.values()) {
            for (const site of sites) {
                const reason = publicLines.has(site.line)
                    ? 'native multiplicity exceeds public on line' : 'native occurrence has no public site on line';
                miss(file, name, edge, site, site.construct, reason);
            }
        }
    }
    for (const [key, edges] of candidate) {
        if (!truth.has(key)) {
            const [file, , name] = JSON.parse(key);
            const reason = unknownNativeOwners.has(JSON.stringify([file, name]))
                ? 'public sites with uncertain native owner' : 'syntax-only edge sites';
            for (const edge of edges) {
                bump(exclusions, reason, edge.lines.length);
                accountUnreported(file, edge.edge, unknownNativeOwners.has(JSON.stringify([file, name]))
                    ? 'no comparable native owner' : 'no native occurrence for emitted callee and owner');
            }
        }
    }
    for (const [file, result] of publicFiles) {
        if (!native.covered.has(file)) {
            bump(exclusions, 'public files outside native scope');
            for (const [edge, ref] of result.references.entries()) {
                bump(exclusions, 'public sites outside native scope', (ref.lines || []).length);
                accountUnreported(file, edge, 'file outside selected native scope');
            }
        }
    }
    if (locationRows.length !== [...absent.values()].reduce((n, sites) => n + sites.length, 0)) {
        throw new Error('unaccounted source-verified no-line occurrences');
    }
    return {publicFiles: publicFiles.size, nativeFiles: native.covered.size, comparableFiles: comparable.size,
        exactComparableFiles: [...comparable.values()].filter(Boolean).length,
        nativeFilesWithoutComparableEdges: native.covered.size - comparable.size,
        ...counts, precision: counts.publicPaired ? counts.matched / counts.publicPaired : null,
        recall: counts.nativePaired ? counts.matched / counts.nativePaired : null,
        version: native.version, exclusions, residue, locationAvailability, locationRows, rows};
}

if (require.main === module) {
    const [kind, subject, publicRead, oracle, decoder, docPrefix = '', presence] = process.argv.slice(2);
    if (!['scip', 'clang', 'roslyn'].includes(kind)) throw new Error('expected scip, clang or roslyn');
    const {rows, locationRows, ...receipt} = compare({kind, subject, publicRead, oracle, decoder, docPrefix, presence});
    for (const row of rows) console.log(JSON.stringify(row));
    for (const row of locationRows) console.log(JSON.stringify(row));
    console.log(JSON.stringify(receipt));
}
module.exports = {compare, lexicalOwner};
