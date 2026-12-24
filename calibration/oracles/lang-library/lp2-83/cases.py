"""Hand-written shell inputs. record.py records what bash -n says of each."""

CASES = [
    # finding S1
    "x=$()", "x=$(\n)", "for a do :; done", "select a do break; done",
    'case x in\n  *"a"*"b") ;;\nesac', "x=${r#*{}", 'x="${r%%]*}"', "x=$((0x$h))",
    '[[ -n a &&\n  (b == *" d "*) ]]', "cat <<E\n\\$a = f('${b}')\nE",
    # finding S2
    "f() { }", "if true; then\nfi", "for x in a; do\ndone", "while true; do :; done; done",
    "then", "fi", "else", "esac", "}", "do :; done", "[[ -n ]]",
    # neighbours of S1 and S2
    "", "# only a comment", "elif", "done", "do", "in", "]]", "{", "{ }", "{ :; }", "{ :\n}", "{ : }", "( )", "()",
    "(:)", "( (:) )", "((:))", "((1+(2*3)))", "((echo a); echo b)", "x=$((echo a); echo b)", "echo $((1+2))",
    "echo $[1+2]", "if then fi", "if :; then :; else\nfi", "if :; then :; elif :; then :; else :; fi",
    "while do :; done", "until false; do break; done", "if :; then :; fi fi", "{ if :; then :; fi }",
    "( : ) }", "{ ( : ) }", "f() echo", "f() (:)", "f()\n{\n:\n}", "f() if :; then :; fi", "f() [[ a ]]",
    "function f { :; }", "function f() { :; }", "function f (echo)", "function f\n{ :; }", "a-b.c:d() { :; }",
    "f() { :; } >x", "x=1 f() { :; }", "echo f() { :; }",
    # loops
    "for x; do :; done", "for x in; do :; done", "for x in a b\ndo :; done", "for x\nin a\ndo :; done",
    "for x in a; { :; }", "for x in a do :; done", "for ((;;)); do :; done", "for ((i=0;i<3;i++)) { :; }",
    "for ((i=0;i<3)); do :; done", "for ((;;)) do :; done", "for in in in; do :; done", "for; do :; done",
    "while :; { :; }", "for do do :; done",
    # case
    "case x in esac", "case x\nin\nesac", "case x in a) ;; b) :; esac", "case x in (a|b) :;& c) ;;& esac",
    "case x in a) esac", "case x in esac) ;; esac", "case x in (esac) ;; esac", "case x in a) ;; ;; esac",
    "case x in a b) ;; esac", "case in in in) ;; esac", "x=$(case a in a) echo;; esac)", "case x in ) ;; esac",
    "case x in a) echo }; esac", "case x in\n@(a|b)) ;;\nesac",
    # conditions
    "[[ ]]", "[[ a ]]", "[[ a b ]]", "[[ -z $a ]]", "[[ ! -f x || (a < b) ]]", "[[ a =~ ^(x| y)+$ ]]",
    "[[ a =~ a|b ]]", "[[ a =~ ]]", "[[ a == @(x|y) ]]", "[[ a = b= ]]", "[[ a -eq ]]", "[[ a && ]]",
    "[[ a ]] ]]", "[[\na\n]]", "[[ a ==\nb ]]", "[[ -n\na ]]", "[ -n ]", "[[ $a -nt $b ]]", "[[ a; ]]",
    "[[ == ]]", "[[ -n == ]]", "[[ a == b c ]]", "[[ (a) && ! (b) ]]", "[[ a > b ]] >x",
    # words and expansions
    "x=$(then)", "x=$(fi)", "x=`then`", 'echo "$(echo ")")"', "echo '", 'echo "', "echo `", "echo $(", "echo ${",
    "echo )", "echo a(b)", "echo @(a)", "echo a=(1)", "a=(1 2\n# c\n [3]=4)", "a+=(x)", "a=(;)", "a=(|)",
    "declare -a a=(1)", "local a=(1)", "export a=(x)", "a[1 + 2]=3", "echo a[1", 'echo "${x:-\'}"',
    "echo \"${x#'}'}\"", "echo ${x:-'}'}", "echo ${x/a/\"}\"}", 'echo "${x:-"y"}"', "echo $'a\\'b'", 'echo $"a"',
    "echo ${#x[@]} ${!y*} $# $$ $", "diff <(sort a) >(cat)", "echo a#b # c (", "echo a \\\n b", "ec\\\nho a",
    "echo \\", "a |\n\nb", "a &&\n b", "a\n&& b", "a |", "a &&", "| a", "; a", "a ;; b", "a & ;", "a & b &",
    "a;\n;", "! a", "!", "! ! a", "a | ! b", "time", "time -p a | b", "! time a", "a &>x 2>&1 >>y <<<z",
    "{fd}>x echo", "2>x", ">", "echo >;", "> x if", "a=1 if", "x=1; then", "coproc a", "coproc n { :; }",
    "coproc { :; }", "echo if then fi done }", "\\then", "'fi'", 'eval "then"', "((x = a[0] > 1 ? 2 : 3))",
    "(( x ) )", "if ((1)) then :; fi", "if (:) then :; fi", "if [[ a ]] then :; fi", "while (( i-- )) do :; done",
    "if ! { a && { b; }; }; then\n  :\nfi", "a()(\n :\n)\nb() { :; }",
    # here-documents
    "cat <<E\nthen\nE", "cat <<'E'\n$(\nE", "cat <<-E\n\tfi\n\tE", "cat <<E", "cat <<E\nx", "cat << E | a\nx\nE",
    "cat <<A <<B\n)\nA\n(\nB", "x=$(cat <<E\n'\nE\n)", 'x="$(cat <<E\n)"\nE\n)"', "cat <<\nx",
    "if :; then cat <<E\nfi\nE\nfi", "cat <<E &&\nx\nE\n:",
    # declaring builtins
    "command declare a=(1)", "builtin declare a=(1)", "x=1 declare a=(1)", ">f declare a=(1)", "eval x a=(1)",
    "trap 'command rm x' 0", "type command", "command -v builtin",
    "else\\\n", "[[ a ]]\\\n", "{ ( : ) }\\\n", "if :; then :; fi\\\n", "eval< x a=(1)", "time&", "!& ! a",
    "if :; then cat <<E\nfi\\\nE\nfi", "cat <<E\na\\\nE\nE", "cat <<'E'\nfi\\\nE", "if :; then cat <<E\nx\\\\\nE\nfi",
]
