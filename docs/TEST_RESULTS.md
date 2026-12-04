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
