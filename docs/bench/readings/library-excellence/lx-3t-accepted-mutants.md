LX-3t verdict: DECIDED

F226 makes an accepted-mutant error a bar to `proven`. Python's `check` reads `partial`. The replay still detects 1,499 of 1,518 native-rejected Python mutants. Python findings are advisory and do not fail `check -strict`.

## Frozen reading

Python figures in this reading were measured on the stock embedded blob with raw SHA-256 `ef1216ec19691690d3d237759d5ab8c3521e362423eef44f5e5234f7cb507ffc`.

F217 replayed 6,860 cases in Python, C# and Java on public `c735bccaf`. Every case identity, input digest and reader grade matched the measured F165 receipt and the committed compact grades. Grade `mad` identifies a mutant that the native tool accepted and where the raw reader reported an error. The native grades were frozen. The count used public pins and the product's embedded grammars.

| Dialect | Accepted originals with an error | Accepted mutants with an error | Mutants with a clean or unobserved original | Disposition |
| --- | ---: | ---: | ---: | --- |
| Python | 0 | 23 | 23 clean | Partial. The 23 confirmed alarms are new. |
| C# | 0 | 76 | 68 clean, 8 unobserved | Partial. The mode reading is below. |
| Java | 2 | 4 | 0 | Partial. The mutant cases inherit diagnostic positions from one original. |
| TypeScript | 7 | 17 | 0 | Ceiling. The 17 mutant alarms are inherited. |
| Dockerfile | 42 | 304 | 1 clean | Ceiling. Of 303 mutants on erroneous originals, 245 retain a mapped node. |
| Other measured dialects | 0 | 0 | 0 | Existing states. |

## Python paths

The 23 cases come from 23 clean originals at the FastAPI pin `864b569cf8453654fc3bc2c64108c0f644e2918c`. Each mutant doubles the assignment or default `=` into `==` in a written annotation. CPython 3.13 permits the comparison expression there. The pinned reader recovers at three paths. The examples show the edited form.

| Recovery path | Cases | Example |
| --- | ---: | --- |
| `expression_statement / assignment / ERROR` | 15 | `tracker: Union[str, None] == None` |
| `function_definition / parameters / ERROR` | 7 | `def f(name: Annotated[str, Body()] == None): ...` |
| `parameters / typed_parameter / ERROR` | 1 | `def f(q: List[str] == Query(default=[])): ...` |

The latest upstream tree-sitter Python release is the shipped `v0.25.0`. The F226-R5 desk count used the pinned tree's named and anonymous leaves, excluding extras. A written `==` leaf inside the error matches all 23 cases and touches zero native-rejected detections in this population. The first token after and last token before each error each match zero. This is evidence from the population that exposed the paths. LX-3u remains deferred pending a ruling on the count and a later population drawn after any rule is fixed.

## Native-mode limits

C#'s frozen Roslyn Preview syntax adapter starts with no configured preprocessor symbols. Of 76 accepted C# mutants with reader errors, 59 edits owe acceptance to inactive code. Ten convert assignments into forbidden standalone comparisons that the syntax-only adapter accepts. Seven active edits remain unconfirmed at the released language level: three extra `>`, two extra `<`, one doubled `*`, and one `++=`. Eight of the 76 have an unobserved original, across four originals. These observations are mode evidence. The bar excludes a case only through an architect-approved committed list; this reading adds no list.

Java's four mutant alarms retain the annotated varargs recovery positions from Guava `Preconditions.java`. Java SE 21 permits the affected formal parameter syntax. Whole-file compilation of the mutants is unconfirmed. The Dockerfile mutant on a clean original is the golden truncated to `FROM ubu`. Of the 303 Dockerfile mutants with an erroneous original, 231 retain only mapped nodes, 14 retain mapped and new nodes, and 58 have only new nodes. TypeScript and Dockerfile keep their existing withholding.

## Decided bar

The more-than-one-percent withholding rule still counts false alarms on accepted originals. `Proven` also requires zero `mad` cases after any architect-approved committed exclusions. A future exclusion must identify the dialect, compact case ordinal, full case identity, tool mode and reproducible evidence. Unconfirmed cases remain in the count. Mutants neither fill a minimum nor enlarge the allowance. Marking Python `partial` preserves the findings and the measured detections while making strict exit advisory for those findings. Review E3 continues to admit Go and JavaScript. The extraction behavior is unchanged.
