# Go2Gno v0.4.0 — corpus-driven migration update

## Evidence and limits

The supplied QA archive contains v0.3 migration **outputs**, not pristine Go inputs. We reconstructed Go-shaped drafts by renaming active `.gno` files, restoring original `go.mod` files and excluded Go files, and reversing known rewritten local imports. This preserves neither all source bytes nor all old build constraints. For the xxhash experiment, two original `!appengine` constraints were restored from the pinned upstream commit `ab37246` (https://github.com/cespare/xxhash). No untrusted upstream Go code is executed by the application; the local QA behavior runs were deliberately conducted on the inspected, trusted archived pretty/xxhash fixtures and the authored advanced fixture. Both v0.3 and v0.4 were run on the same reconstructed input for each default-profile comparison.

Docker/Gno and direct network access are unavailable in the build environment. The results here are offline conversion and Go behavioral checks, **not new GnoVM passes**, and the network dependency downloader is tested with checksum-verified synthetic ZIPs. The user previously confirmed actual GnoVM runs for strcase (v0.3 automatic conversion with one concurrency test excluded) and xxhash (manually scoped pure-Go port). v0.4 revalidation of both remains necessary.

## Offline replay, default profile

| Library | v0.3 errors | v0.4 errors | v0.4 source errors | v0.4 test errors |
|---|---:|---:|---:|---:|
| pretty | 5 | 4 | 0 | 4 |
| slug | 2 | 2 | 2 | 0 |
| go-humanize | 15 | 14 | 8 | 6 |
| decimal | 41 | 40 | 9 | 31 |
| golang-set | 543 | 543 | 248 | 295 |
| btree | 2202 | 2202 | 1510 | 692 |
| samber/lo | 6396 | 6396 | 2082 | 4314 |

Default mode deliberately preserves unresolved public generic APIs. Counts are diagnostic occurrences, not unique defects or a percentage of working code. The different btree replay count from the original QA report is caused by reconstruction and must not be used as an original-source comparison.

## Targeted profiles (not equivalent to full-project migration)

- **pretty:** 0 conversion errors in the core plus one authored functional smoke test (three assertions: compaction, sorting, escaped key sorting), passed in Go. The upstream test file is excluded and preserved; it relies on arbitrary JSON operations, reflect and Go-specific random APIs. GnoVM is still needed.
- **xxhash:** selected root package, `appengine,purego`, explicit exclusions of `TestAllocs` and its `testAllocs` helper. 0 conversion errors; 152 test/subtest PASS lines in Go. The original source tests and excluded files are preserved. No new GnoVM run in this environment.
- **golang-set:** explicit `-closed-world -prune-unused-generics` profile on the same recovered input. 543 -> 222 total errors, 446 -> 0 generic-rule error occurrences, 32 transformations, 159 production and 63 test errors. Two uninstantiated generic declarations were explicitly omitted and their original files retained. This changes the public API and is not a full library port. Remaining channels, goroutines, synchronization, unsupported imports and iterator APIs are genuine blockers.
- **advanced fixture:** nested generic types, generic methods, literal fmt and string JSON decoding; 0 conversion errors, all three authored Go behavior tests passed. GnoVM pending.
- **slug:** pinned dependency resolver implemented and tested against local synthetic archives; live import of `github.com/gosimple/unidecode@v1.0.1` and Gno workspace validation have not been performed.
- **btree:** the captured module declares Go 1.26 and contains unsupported `unsafe`, `sync/atomic` and iterator functions. The current build environment uses Go 1.23.2. A newer compiler is required for reliable analysis of this source; it does not make unsupported Gno APIs valid.
- **samber/lo:** root dependency errors and large interconnected generic API remain. The new bounded downloader may help with pinned dependencies; cross-package generic ABI rewriting and complete generic API migration are not implemented.
- **decimal / go-humanize:** literal fmt conversions are real; `math/big`, database drivers, reflection, complex dynamic formatting and Go runtime APIs remain blockers. No fixed-width integer substitution is attempted for arbitrary-precision financial computations.

## Reproducible run on the developer's Mac

```sh
bash scripts/qa-v04.sh
```

The script imports pinned revisions from the supplied v0.3 archive, saves original source ZIPs, executes full-project validation and separately labelled targeted validation with the official `ghcr.io/gnolang/gno/gno:v1.8.1` Docker image, and writes `summary.csv` plus all logs and reports under `qa-runs/v04-*`. It runs sequentially. A blocked or unavailable run is never marked passed. A successful lint/test run with zero tests does not establish functional equivalence. The new smoke tests are explicitly distinguished from upstream tests.

The output ZIPs are source artifacts, not deployed contracts. Realm authorization, gas budgets, package licensing and on-chain deployment still require review.
