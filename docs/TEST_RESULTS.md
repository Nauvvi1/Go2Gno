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
