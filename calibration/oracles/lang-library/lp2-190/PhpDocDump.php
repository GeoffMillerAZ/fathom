<?php
// php-parser answers which doc comment each declaration has (Node::getDocComment).
// Usage: php PhpDocDump.php <php-parser/lib/PhpParser> <root> <filelist>. Prints path, name line, name, doc first
// line, doc last line, parse errors of the file (0 or 1), tab separated; 0 0 is no doc.
declare(strict_types=1);

$lib = rtrim($argv[1], '/');
spl_autoload_register(function (string $c) use ($lib) {
    if (str_starts_with($c, 'PhpParser\\')) {
        require $lib . '/' . str_replace('\\', '/', substr($c, 10)) . '.php';
    }
});

use PhpParser\Node;
use PhpParser\Node\Stmt;

$parser = (new PhpParser\ParserFactory())->createForNewestSupportedVersion();
$finder = new PhpParser\NodeFinder();
foreach (file($argv[3], FILE_IGNORE_NEW_LINES) as $rel) {
    $errors = new PhpParser\ErrorHandler\Collecting();
    $ast = $parser->parse(file_get_contents($argv[2] . '/' . $rel), $errors) ?? [];
    $bad = $errors->hasErrors() ? 1 : 0;
    $out = function (Node $at, string $name, Node $of) use ($rel, $bad) {
        $doc = $of->getDocComment();
        $s = $doc ? $doc->getStartLine() : 0;
        $e = $doc ? $doc->getEndLine() : 0;
        echo "$rel\t{$at->getStartLine()}\t$name\t$s\t$e\t$bad\n";
    };
    foreach ($finder->find($ast, fn (Node $n) => true) as $n) {
        if ($n instanceof Stmt\Namespace_ && $n->name) {
            $out($n->name, $n->name->getLast(), $n);
        } elseif (($n instanceof Stmt\ClassLike || $n instanceof Stmt\Function_ || $n instanceof Stmt\ClassMethod
                || $n instanceof Stmt\EnumCase) && $n->name) {
            $out($n->name, $n->name->toString(), $n);
        } elseif ($n instanceof Stmt\ClassConst || $n instanceof Stmt\Const_) {
            foreach ($n->consts as $i => $c) {
                $out($c->name, $c->name->toString(), $i === 0 ? $n : $c);
            }
        } elseif ($n instanceof Stmt\Property) {
            foreach ($n->props as $i => $p) {
                $out($p->name, '$' . $p->name->toString(), $i === 0 ? $n : $p);
            }
        } elseif ($n instanceof Node\Param && $n->flags !== 0) {
            $out($n->var, '$' . $n->var->name, $n);
        }
    }
}
