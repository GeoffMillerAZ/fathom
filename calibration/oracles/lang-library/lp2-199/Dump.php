<?php
// Dump.php prints, for each listed PHP file, its declarations with the tokens of
// PhpToken::tokenize, and the file's whole token text digest. The rows are
// digests, so no source text leaves the run.
//
//	php Dump.php <PHP-Parser>/lib/PhpParser LIST RESULT

[, $lib, $list, $result] = $argv;
spl_autoload_register(function ($class) use ($lib) {
    if (str_starts_with($class, 'PhpParser\\')) {
        require $lib . '/' . str_replace('\\', '/', substr($class, 10)) . '.php';
    }
});

use PhpParser\Node;
use PhpParser\Node\Stmt;

// The tokens that begin at or after $from and before $to, without white space
// and comments. White space inside one cast or "yield from" token, and around
// an opening or closing tag, is layout.
function tokens(array $all, int $from, int $to): string
{
    $out = [];
    foreach ($all as $t) {
        if ($t->pos < $from || $t->pos >= $to || $t->is([T_WHITESPACE, T_COMMENT, T_DOC_COMMENT])) {
            continue;
        }
        $text = $t->text;
        $name = $t->getTokenName();
        if (str_ends_with($name, '_CAST') || $name === 'T_YIELD_FROM') {
            $text = preg_replace('/\s+/', $name === 'T_YIELD_FROM' ? ' ' : '', $text);
        } elseif ($t->is([T_OPEN_TAG, T_CLOSE_TAG, T_OPEN_TAG_WITH_ECHO])) {
            $text = trim($text);
        }
        $out[] = $t->id . ':' . $text;
    }
    return implode("\0", $out);
}

function span(array $all, Node $n): string
{
    return tokens($all, $n->getStartFilePos(), $n->getEndFilePos() + 1);
}

// The tokens of $n up to the first brace of its body.
function headerOf(array $all, Node $n): string
{
    $from = $n->getStartFilePos();
    $body = $n->stmts ?? null;
    if ($n instanceof Stmt\ClassLike || $n instanceof Stmt\Function_ || $n instanceof Stmt\ClassMethod) {
        $name = $n->name ?? null;
        $at = $name ? $name->getEndFilePos() + 1 : $from;
        foreach (['params', 'returnType', 'extends', 'implements', 'scalarType'] as $f) {
            foreach (is_array($n->$f ?? null) ? $n->$f : [$n->$f ?? null] as $c) {
                if ($c instanceof Node) {
                    $at = max($at, $c->getEndFilePos() + 1);
                }
            }
        }
        foreach ($all as $t) {
            if ($t->pos >= $at && ($t->text === '{' || $t->text === ';')) {
                return tokens($all, $from, $t->pos);
            }
        }
    }
    return tokens($all, $from, $n->getEndFilePos() + 1);
}

function walk(array &$rows, array $all, array $stmts, array $scope, array $heads): void
{
    foreach ($stmts as $n) {
        if (!$n instanceof Node) {
            continue;
        }
        $add = function (string $kind, string $name, Node $at, string $own) use (&$rows, &$heads, $scope) {
            // A symbol's line is its name's, after any attribute.
            $line = (($at->name ?? null) instanceof Node ? $at->name : $at)->getStartLine();
            $rows[] = [$name, $line, $own, implode("\1", $heads), $kind . ' ' . implode('.', [...$scope, $name])];
        };
        if ($n instanceof Stmt\Namespace_) {
            $name = $n->name ? $n->name->toString() : '';
            $braced = $n->getAttribute('kind') === Stmt\Namespace_::KIND_BRACED;
            $head = 'namespace ' . $name;
            $short = $name === '' ? '' : substr(strrchr('\\' . $name, '\\'), 1);
            $rows[] = [$n->name ? $name : '', $n->getStartLine(), $braced ? span($all, $n) : $head, implode("\1", $heads), 'namespace ' . $name, $short];
            walk($rows, $all, $n->stmts, [$name], [...$heads, $head]);
            continue;
        }
        if ($n instanceof Stmt\Use_ || $n instanceof Stmt\GroupUse) {
            $heads[] = span($all, $n);
            continue;
        }
        if ($n instanceof Stmt\Declare_) {
            $directives = implode(' ', array_map(fn ($d) => span($all, $d), $n->declares));
            $heads[] = 'declare ' . $directives;
            walk($rows, $all, $n->stmts ?? [], $scope, $heads);
            continue;
        }
        if ($n instanceof Stmt\ClassLike && $n->name) {
            $add('class', $n->name->toString(), $n, span($all, $n));
            walk($rows, $all, $n->stmts, [...$scope, $n->name->toString()], [...$heads, headerOf($all, $n)]);
            continue;
        }
        if ($n instanceof Stmt\ClassLike) {
            // An anonymous class has no name, and its header is still a head.
            walk($rows, $all, $n->stmts, $scope, [...$heads, headerOf($all, $n)]);
            continue;
        }
        if ($n instanceof Stmt\Function_ || $n instanceof Stmt\ClassMethod) {
            $add('function', $n->name->toString(), $n, span($all, $n));
            $inner = [...$heads, headerOf($all, $n)];
            foreach ($n->params as $p) {
                if ($p->flags !== 0 || ($p->hooks ?? [])) {
                    $rows[] = [$p->var->name, $p->getStartLine(), span($all, $p), implode("\1", $inner),
                        'property ' . implode('.', [...$scope, $p->var->name])];
                }
            }
            walk($rows, $all, $n->stmts ?? [], [...$scope, $n->name->toString()], $inner);
            continue;
        }
        if ($n instanceof Stmt\Property || $n instanceof Stmt\ClassConst || $n instanceof Stmt\Const_) {
            $items = $n instanceof Stmt\Property ? $n->props : $n->consts;
            // Modifiers, type and attributes, then the element.
            $prefix = tokens($all, $n->getStartFilePos(), $items[0]->getStartFilePos());
            foreach ($items as $item) {
                $add($n instanceof Stmt\Property ? 'property' : 'const', $item->name->toString(), $item, $prefix . "\0" . span($all, $item));
            }
        }
        if ($n instanceof Stmt\EnumCase) {
            $add('case', $n->name->toString(), $n, span($all, $n));
        }
        $children = [];
        foreach ($n->getSubNodeNames() as $sub) {
            foreach (is_array($n->$sub) ? $n->$sub : [$n->$sub] as $c) {
                if ($c instanceof Node) {
                    $children[] = $c;
                }
            }
        }
        walk($rows, $all, $children, $scope, $heads);
    }
}

$parser = (new PhpParser\ParserFactory())->createForNewestSupportedVersion();
$out = fopen($result, 'w');
$ranges = [];
foreach (is_file("$list.ranges") ? file("$list.ranges", FILE_IGNORE_NEW_LINES) : [] as $line) {
    [$path, $from, $to] = explode("\t", $line);
    $ranges[$path][] = [(int) $from, (int) $to];
}
foreach (file($list, FILE_IGNORE_NEW_LINES) as $path) {
    $code = file_get_contents($path);
    try {
        $stmts = $parser->parse($code) ?? [];
        $all = PhpToken::tokenize($code, TOKEN_PARSE);
    } catch (Throwable $e) {
        fwrite($out, "F\t$path\ttrue\t\n");
        continue;
    }
    fwrite($out, "F\t$path\tfalse\t" . sha1(tokens($all, 0, strlen($code))) . "\n");
    $rows = [];
    walk($rows, $all, $stmts, [], []);
    foreach ($rows as $r) {
        // A sixth column names a namespace by its last part.
        $name = $r[5] ?? $r[0];
        fwrite($out, "D\t$name\t$r[1]\t" . sha1($r[2]) . "\t" . sha1($r[3]) . "\t$r[4]\n");
    }
    // The tokens of each byte range a value covers, as LIST.ranges names them.
    foreach ($ranges[$path] ?? [] as [$from, $to]) {
        fwrite($out, "R\t$from\t$to\t" . sha1(tokens($all, $from, $to)) . "\n");
    }
}
