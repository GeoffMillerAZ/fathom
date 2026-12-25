# LP2-195: declared versions of C#, PHP, Ruby, C and C++ trees

Reading of 2026-12-25 with `calibration/oracles/lang-library/lp2-195/oracle.py`, which pins the projects. Every version file of the named kinds was read, so nothing was sampled. The run took 69 seconds.

| Language | Projects | Files | Literal values | Agreed | Gaps |
| --- | --- | --- | --- | --- | --- |
| C# | Polly, Newtonsoft.Json, AutoMapper | 38 | 73 | 73 | 32 conditional, 2 inherited-config |
| PHP | symfony, laravel/framework, guzzle | 263 | 257 | 257 | 2 not-a-version-literal |
| Ruby | rails, rubocop, jekyll | 27 | 17 | 17 | none |
| C | curl, libuv, cJSON | 59 | 1 | 1 | none |
| C++ | fmt, Catch2, spdlog | 44 | 7 | 7 | 8 conditional |

Agreement is 355 of 355, or 1.000, over 431 files.

## Second readers

- C#: `dotnet msbuild -getProperty` (SDK 10.0.401).
- PHP: Ruby `JSON.parse`. Neither composer nor PHP was installed.
- Ruby: Ripper (Ruby 2.6.10). No gemspec or Gemfile was run.
- C and C++: `cmake -P` (4.4.3) on one `set` or `target_compile_features` command at a time. No project file was run.

## What this does not show

- The C mark rests on one value. The other two C projects write no standard setting that is read.
- The CMake check reads single commands, so it does not check which rows are conditional.
- msbuild was not asked for values the reader left out. PHP and Ruby had none missed.
- A `*.props` or `*.targets` file other than `Directory.Build.props` is not read.
