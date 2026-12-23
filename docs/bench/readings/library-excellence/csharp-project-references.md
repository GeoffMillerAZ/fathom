# C# project references (2026-12-23)

A development reading of the `project_reference` edges read from `.csproj`
files. No holdout was run.

## Judge

`dotnet msbuild PROJECT -getItem:ProjectReference` from .NET SDK 8.0.134,
with no global property set. Each item's full path was compared with the
edges `fathom-lang extract` states for the same file.

## Subjects

| Repository | Commit |
|---|---|
| DapperLib/Dapper | 03e41f4fdb7f11c961bf30ce3455725cafa94190 |
| App-vNext/Polly | 2f2627dd1dc7e28d3112aef375ad55f4152c45fb |
| serilog/serilog | f951c20cbccf2154eb09920437bd95e8b37f75c0 |
| jellyfin/jellyfin | 536ed7d02f10c604a5bd3277ce6faddf54bdd922 |
| dotnet/eShop | f75cb1d7f56b6a65dbe0eb578a3e8317a542d6bd |

## Result, 178 projects, 346 native items

| | before | after |
|---|---:|---:|
| definite edges | 298 | 293 |
| edges the judge confirms | 293 | 293 |
| definite edges the judge does not have | 5 | 0 |
| native items with no edge | 53 | 53 |
| of those, in a file that says something was not read | 0 | 53 |

The five wrong edges were wildcards read as paths and conditional items read
as unconditional. The missing items are written in a wildcard or added by an
imported file, which this per-file reader does not follow.

## Limits

- The judge evaluates with no target framework set, so a conditional item it
  lacks can exist under one. The reader states such an item as `conditional`.
- Every project file carries the note about imports, whether or not an import
  adds anything.
