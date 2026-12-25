"""Hand-written scripts that only define functions, so bash may source them."""

CASES = [
    "a() (\n  :\n)\nb() { :; }",
    "function a ( : )\nfunction b () ( : )\nfunction c\n{\n  :\n}",
    "a() {\n  x=${r%%]*}\n}\nb() {\n  :\n}",
    'a() {\n  x="${r%%]*}"\n  y=${r#*{}\n}\nb() { :; }',
    "a()\n{\n  for x do :; done\n  select y do break; done\n}\nb() { :; }",
    "a() {\n  if ! { x && { y; }; }; then\n    :\n  fi\n}",
    "a() if x; then :; fi\nb() for x in y; do :; done\nc() [[ -n x ]]\nd() case x in y) ;; esac",
    "a() { :; } >x\nb() ( : ) 2>&1 # note\nc() { :; }; d() { :; }",
    "a() {\n  cat <<E\n}\nE\n}\nb() {\n  x=$()\n  y=$((0x$h))\n}",
    "::log() { :; }\na-b.c() (\n  :\n)",
    "a() {\n  b() { :; }\n}\nc() { :; }",
]
