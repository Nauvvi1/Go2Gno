# Go2Gno v0.2.0 — corpus replay

## Method and limitations

All 15 supplied ZIP exports were inspected and replayed against both the v0.1.1 and v0.2.0 executables. These ZIPs contain generated `.gno` files, not pristine original repositories or their exact original `go.mod`, licenses, or revision IDs. For a controlled comparison, the same generated files were renamed to `.go` and given a synthetic module matching the historical migration path. No code from the large corpus was executed. This is a regression replay, not an original-repository benchmark, and does not prove GnoVM compatibility.

The v0.2.0 source-only column explicitly excludes tests; it must not be interpreted as an improvement of the full-project error count. Build selection uses linux/amd64, purego, cgo disabled. Excluded files are preserved as originals. New documented incompatibilities (e.g. production `fmt`, reflection-based encoding) can legitimately increase errors. The purpose is to report accurately, not maximize a success counter.

| Library | Historical errors | v0.1.1 replay errors | v0.2 full errors | v0.2 source-only errors | v0.2 full changes |
|---|---:|---:|---:|---:|---:|
| strcase | 2 | 2 | 1 | 0 | 1 |
| pretty | 1 | 1 | 5 | 1 | 0 |
| go-humanize | 18 | 18 | 14 | 8 | 3 |
| slug | 2 | 2 | 2 | 2 | 0 |
| decimal | 30 | 31 | 41 | 10 | 0 |
| uuid | 26 | 28 | 30 | 16 | 0 |
| gjson | 46 | 46 | 35 | 27 | 13 |
| xxhash | 37 | 37 | 14 | 3 | 2 |
| golang-set | 548 | 548 | 543 | 248 | 1 |
| btree | 2330 | 2308 | 2207 | 1510 | 139 |
| samber-lo | 7046 | 7046 | 6375 | 2061 | 169 |
| testify | 321 | 321 | 334 | 137 | 23 |
| cobra | 73 | 73 | 78 | 51 | 12 |
| resty | 558 | 558 | 633 | 212 | 24 |
| sprig | 86 | 86 | 89 | 65 | 0 |
| **Total** | **11124** | **11105** | **10401** | **4351** | **387** |

Full-replay warnings: 2034 → 1188. Full-replay transformations: 90 → 387. v0.2 full replay selected out 26 files under its build profile and reported 4351 production errors and 6050 test errors. v0.2 source-only excluded 202 files, including those filtered by build selection. Counts are diagnostic occurrences, not distinct bugs.

## strcase functional regression

The prior strcase export had zero transformations. v0.2.0 automatically adapted the private `sync.Map` across multiple files. With all tests included, one unsupported goroutine error remains. Using `-exclude-tests concurrency_test.go` preserves that original file and retains the original functional tests. Conversion then reports 1 change, 6 warnings, 0 errors. The converted source was temporarily renamed to `.go` and the remaining 18 original functional tests passed under Go 1.23.2. This is not GnoVM execution.

## Repeat with original upstream projects

`bash scripts/qa-corpus.sh` imports all 15 public repositories and writes reports and logs to a new `qa-runs` directory. Add a new output directory and `-validate` to request official Gno validation (Docker required). For valid before/after comparison, save the same original sources and revision for both versions; default branches can change. Network and GnoVM validation could not run in the current environment.

See `QA_V02_REPLAY.json` for the detailed replay metrics.
