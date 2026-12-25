"""Hand-written CUE sources for record.py. Every one is written for this test."""

VALID = [
    "package app\n\n#Def: {\n\tname?: string\n\tport!: int\n\t_h: 1\n\t\"a-b\": 2\n\t\"plain\": 3\n}\n",
    "a: 1\nb: {c: d: 2}\ne: [for x in [1, 2] {x + 1}]\n",
    "import \"strings\"\n\nx: strings.ToUpper(\"a\")\ny: \"n-\\(x)\"\n",
    "let v = 1\nif v > 0 {\n\tout?: v\n}\n[string]: _\n",
    "a: 1\na: \"x\"\n",
    "s: \"\"\"\n\tline\n\t\"\"\"\nb: 'bytes'\n",
    "#A: {x: int, ...}\nb: #A & {x: 1} @tag(b)\n",
]

BROKEN = {
    "brace": ["a: {\n\tb: 1\n", "#D: {c: {d: 1}\n", "a: [{b: 1]\n"],
    "colon": ["a:: 1\n", "a: {\n\tb:: \"x\"\n}\n", "a: b:: 2\n"],
    "string": ["a: \"open\nb: 1\n", "a: {b: \"open}\n", "a: 'open\n"],
    "operator": ["a: 1 +\n", "a: 1 * * )\n", "a: && \n}\n"],
}
