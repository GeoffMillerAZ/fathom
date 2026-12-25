# LP2-190: native documentation dumps

Bench-only programs. Each takes a project root and a file list and prints one row per declaration. The rows
hold names and positions. The Ruby rows also hold comment text to compare with, so keep every dump in a
scratch folder.

    # <ktc> holds the jars that ../../kotlin-psi/README.md lists
    java -cp '<ktc>/*' KotlinDocDump.java <root> name.list > name.tsv
    php PhpDocDump.php <PHP-Parser>/lib/PhpParser <root> name.list > name.tsv
    ruby rdoc_dump.rb <root> name.list > name.tsv

`name.list` is `git -C <root> ls-files '*.kt'` (or `'*.php'`, `'*.rb'`). Keep it beside the dump. Then:

    FATHOM_DOC_TRUTH=<dir>/name.tsv FATHOM_DOC_ROOT=<root> \
      go test ./pkg/lang -run TestKotlinPHPRubyDocSpansCorpus -v -count=1

The reading is `docs/bench/readings/library-platform/lp2-190-doc-spans.md`.
