# LP2-189: native method header dumps

Bench-only programs. Each takes a project root and a file list and prints one JSON object per method. The rows
hold source text, so keep every dump in a scratch folder.

    # <ktc> holds the jars that ../../kotlin-psi/README.md lists
    java -cp '<ktc>/*' KotlinSigDump.java <root> name.list > name.jsonl
    php PhpSigDump.php <PHP-Parser>/lib/PhpParser <root> name.list > name.jsonl
    ruby ripper_sig_dump.rb <root> name.list > name.jsonl

`name.list` is `git -C <root> ls-files '*.kt'` (or `'*.php'`, `'*.rb'`). Then:

    FATHOM_SIG_TRUTH=<dir>/name.jsonl FATHOM_SIG_ROOT=<root> \
      go test ./pkg/lang -run TestRubyAndPHPSignaturesCorpus -v -count=1

`FATHOM_SIG_SHOW=1` also prints each difference, which holds source text.

The reading is `docs/bench/readings/library-platform/lp2-189-ruby-php-signatures.md`.
