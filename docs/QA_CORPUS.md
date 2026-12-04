# Real-world migration corpus — v0.1 baseline

The ten supplied export archives were inspected. These are diagnostic reports, not GnoVM test results. Repository names are inferred from the file contents and the user's test sequence; original commit IDs were not included. `samber/lo` was not exported and is not included.

| Library | Gno source files | Changes | Errors | Warnings |
|---|---:|---:|---:|---:|
| strcase | 7 | 0 | 2 | 5 |
| pretty | 2 | 0 | 1 | 11 |
| go-humanize | 26 | 6 | 18 | 39 |
| slug | 4 | 0 | 2 | 7 |
| decimal | 8 | 0 | 30 | 50 |
| uuid | 23 | 0 | 26 | 33 |
| gjson | 2 | 0 | 46 | 9 |
| xxhash | 12 | 3 | 37 | 35 |
| golang-set | 15 | 1 | 548 | 110 |
| btree | 10 | 62 | 2330 | 112 |
| Total | 109 | 72 | 3040 | 401 |

All reports have `validation.status=not_requested`. Every archive has at least one reported error. Counts are diagnostic occurrences, not independent bugs. None contains a standalone LICENSE file.

## Next migration work (not implemented in v0.1.1)

- P0: preserve licenses, repository URL and exact revision; retain supported fixture files. Separate production files from incompatible tests, benchmarks, platform-specific files, assembly and tooling; explicitly report exclusions. Never silently delete tests.
- P0: validate standard library profiles against a pinned official Gno toolchain. Distinguish unsupported API from unknown API. Check `math/big` (14 import diagnostics across humanize and decimal), `reflect`, and testing APIs. Never remove an error just to obtain a successful status.
- P1: type-aware `sync.Map` adaptation when sequential semantics are demonstrably sufficient; analyze usage across files; unsupported concurrency stays blocked.
- P1: integer range conversion (149 occurrences), preserving evaluation count, scope, integer type and loop-variable behavior. Correctly distinguish range-over-function (63 occurrences).
- P1: dependency resolution with pinned versions, limits and explicit import mapping. No arbitrary build scripts or dependency code execution during import.
- P1: build constraints and pure-Go implementation selection, especially xxhash. Never combine mutually exclusive platform implementations blindly.
- P2: finite, type-aware generic specialization, including types and methods; 2317 GENERICS/GENERIC_INSTANCE/GENERIC_INSTANTIATION occurrences, concentrated in golang-set and btree. Avoid unbounded specialization and duplicate diagnostics.
- P2: reduce conservative false positives for map iteration, reserved identifiers and loop capture. Group repeated diagnostics in UI without hiding underlying issues.

## Capacity update v0.1.1

Import/convert up to 500 input files (including go.mod), 10 MiB source total, 32 MiB compressed import ZIP. Export up to 1002 files and 32 MiB uncompressed content including report. Shared admission gate: 2 concurrent jobs by default, configurable 1–4, 4 pending jobs, maximum wait 3 seconds. Large projects (>50 files or >512 KiB) require manual conversion. Cancellation is cooperative between converter stages. The diagnostic list renders in batches of 250. No distributed worker system is required for this version.

The capacity update does not implement the migration rules in the backlog above and does not change the baseline report counts.


**v0.2 update:** The five additional archives and controlled replay of all 15 are documented in [QA_V02.md](QA_V02.md). This page remains the historical v0.1 baseline.
