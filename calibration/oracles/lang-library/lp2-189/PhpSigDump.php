<?php
// php-parser answers where each method's header lies and where its first literal is.
// Usage: php PhpSigDump.php <php-parser/lib/PhpParser> <root> <filelist>. Prints one JSON object per method:
// path, name line, name, header (comments as one space, ending before the first literal), cut. The rows hold
// source text: keep the dump in a scratch folder.
declare(strict_types=1);

$lib = rtrim($argv[1], '/');
spl_autoload_register(function (string $c) use ($lib) {
    if (str_starts_with($c, 'PhpParser\\')) {
        require $lib . '/' . str_replace('\\', '/', substr($c, 10)) . '.php';
    }
});

use PhpParser\Node;

$parser = (new PhpParser\ParserFactory())->createForNewestSupportedVersion();
$finder = new PhpParser\NodeFinder();
foreach (file($argv[3], FILE_IGNORE_NEW_LINES) as $rel) {
    $src = file_get_contents($argv[2] . '/' . $rel);
    $errors = new PhpParser\ErrorHandler\Collecting();
    $ast = $parser->parse($src, $errors) ?? [];
    if ($errors->hasErrors()) {
        continue;
    }
    $tokens = $parser->getTokens();
    foreach ($finder->findInstanceOf($ast, Node\Stmt\ClassMethod::class) as $m) {
        $start = $m->getStartFilePos();
        // The body opens at the first "{" or ";" after the parameter list.
        $depth = 0;
        $seen = false;
        $end = null;
        for ($i = $m->name->getStartTokenPos() + 1; $i <= $m->getEndTokenPos(); $i++) {
            $t = $tokens[$i]->text;
            if ($t === '(') {
                $depth++;
                $seen = true;
            } elseif ($t === ')') {
                $depth--;
            } elseif ($seen && $depth === 0 && ($t === '{' || $t === ';')) {
                $end = $tokens[$i]->pos;
                break;
            }
        }
        $cut = false;
        foreach ($finder->find($m, fn (Node $n) => $n instanceof Node\Scalar\String_
            || $n instanceof Node\Scalar\InterpolatedString || $n instanceof Node\Expr\ShellExec) as $lit) {
            if ($lit->getStartFilePos() < $end) {
                $end = $lit->getStartFilePos();
                $cut = true;
            }
        }
        $header = '';
        foreach ($tokens as $t) {
            if ($t->pos >= $start && $t->pos < $end) {
                $header .= $t->is([T_COMMENT, T_DOC_COMMENT]) ? ' ' : substr($t->text, 0, $end - $t->pos);
            }
        }
        echo json_encode(['path' => $rel, 'line' => $m->name->getStartLine(), 'name' => $m->name->toString(),
            'header' => $header, 'cut' => $cut], JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_INVALID_UTF8_SUBSTITUTE), "\n";
    }
}
