# Local verification

- `go test -count=1 ./...`: passed (62 tests and subtests; 0 failures).
- `go vet ./...`: passed.
- `node --check internal/webapp/static/app.js`: passed.
- `bash -n scripts/deploy-testnet.sh`: passed.
- Linux amd64 executable: built.
- Real GnoVM lint/test: not run; no Docker or Gno available in the creation environment.
- Live GitHub repository import: not tested; external DNS/network unavailable.
- Visual browser verification: blocked by browser policy; frontend source and HTTP endpoints checked, but interactive browser rendering not verified.
- Onyx deployment: not performed; user-owned funded testnet wallet required.

The trusted Go behavior tests verify a subset of migration semantics, not full Gno equivalence.

## v0.1.1 capacity update

- `go test -count=1 ./...`: 65 tests and subtests passed, zero failures.
- ZIP import and HTTP conversion of 500 synthetic source files, including one >3 MiB: passed.
- Reject 501 input files and source >10 MiB: passed (ZIP test); API rejects 501 files.
- Export 1002 files; reject excess outputs: passed.
- Admission gate rejects canceled requests and full waiting room without leaking slots: passed.
- `go vet ./...` and `node --check`: passed.
- No sustained production load test, live GitHub test, browser interaction test or GnoVM execution performed for this update.


## v0.2.0

- `go test -count=1 -json ./...`: 77 tests/subtests passed, zero failed.
- `go vet ./...`, `node --check`, shell syntax checks: passed.
- Differential Go behavior tests cover integer range, typed assignment, single evaluation, closure scope, cross-file sequential sync.Map, limited generics, and randomized sorting.
- ZIP preservation, bundled-module resolution, build tags, specific test exclusions, source/test counters, 500-file limits and bounded scheduling tests passed.
- Controlled replay of all 15 supplied converted archives with both binaries: completed. See QA_V02.md.
- strcase: 18 original functional tests passed in Go after automatic adaptation and explicit concurrency-test exclusion. This does not constitute a GnoVM test.
- Official Gno v1.8.1: configuration and CI updated. Docker/Gno absent locally, DNS blocked, release binary download failed. Actual Gno lint/test and Testnet publication not performed. Browser interaction and sustained VPS load not verified.

## v0.3.0

- `go test -count=1 -json ./...`: 87 tests/subtests passed, zero failed.
- `go test -race -count=1 ./...`: all packages passed.
- `go vet ./...`, `node --check internal/webapp/static/app.js`: passed.
- Regression: root package path, local imports, architecture selection, global mutation blocker, generic structs/constructors/methods, nested private functions, unsupported generic cases, `testing.TB`, opt-in build tags, writable validation scratch and log parsing.
- strcase replay from earlier source-shaped archive: 13 transformations, 8 warnings, 0 conversion errors, 18/18 Go behavioral tests/subtests (concurrency explicitly excluded).
- Official GnoVM v1.8.1 execution of v0.3.0: not run locally; Docker/Gno absent. See QA_V03.md for the tester's confirmed manual reference run.
- Native compatibility path aligned with `package compat`; deployment still pending.


## v0.4.0 build verification

- `go test -count=1 -json ./...`: 102 test/subtest pass events, 0 failures.
- `go test -race ./...`: passed.
- `go vet ./...`: passed.
- `node --check internal/webapp/static/app.js`: passed.
- `bash -n scripts/qa-v04.sh`: passed.
- Offline corpus replay and targeted behavioral tests: see `QA_V04.md` and `QA_V04_REPLAY.json`.
- Real network downloads, browser interaction and GnoVM validation not available here. Do not mark the release as GnoVM validated until the external runner confirms it.
