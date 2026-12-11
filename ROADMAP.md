# Go2Gno — Technical Documentation & Roadmap

[Live App](https://go2gno.sbs) · [Video Demo](https://youtu.be/oC1bSmYSpHM) · [Onyx Testnet](https://onyx.testnets.gno.land/r/g1dq5gpv34he3k2awa4gtyunqw9llgfms5p94gnr/go2gno/demo_v3)

## Current release — v0.14.0

Go2Gno migrates Go libraries and business logic to Gno.land using deterministic AST and type-aware transformations. The web application and CLI share the same conversion engine. No AI model is required for conversion.

### Architecture

```text
Go files / ZIP / GitHub
        ↓
Parsing & type analysis
        ↓
Syntax transformations & compatibility adapters
        ↓
Gno packages + module files + diagnostics
        ↓
Optional GnoVM linting & testing
        ↓
Project export
```

| Component | Responsibility |
| --- | --- |
| `cmd/go2gno/` | CLI and HTTP server entry point |
| `internal/converter/` | AST transformations, type specialization, diagnostics and module generation |
| `internal/compatbig/`, `internal/compatstdlib/` | Compatibility implementations for selected Go APIs |
| `internal/projectio/` | Project imports, dependencies and ZIP handling |
| `internal/webapp/` | Embedded web interface and HTTP API |
| `internal/validator/` | Gno lint/test integration |
| `deploy/` | Vercel deployment and isolated cloud validation |
| `gno/` | On-chain compatibility package and demo realm |
| `scripts/` | QA and development utilities |

### Migration workflow

1. Paste Go code or import files, a ZIP archive or a public GitHub repository.
2. Convert and review transformations, warnings and errors.
3. Run **Validate** to execute the official Gno v1.8.1 lint/test pipeline.
4. Export the migrated source, module files and `go2gno-report.json`.
5. Review the result before publishing to a Gno network.

Architecture modes: `auto` selects a migration target; `pure` targets reusable packages; `realm` targets stateful applications that still require ownership and access-control review.

## Developer reference

See [README.md](README.md) for installation and basic usage. Run commands from the repository root with Go 1.23+.

```bash
# Local web application without a validator
go run ./cmd/go2gno serve -validator off

# Convert a local project and validate with Docker
docker pull ghcr.io/gnolang/gno/gno:v1.8.1
go run ./cmd/go2gno convert -out migrated -validate -validator docker ./my-go-project

# List available CLI options
go run ./cmd/go2gno convert -h
```

### HTTP API

| Method | Endpoint | Purpose |
| --- | --- | --- |
| GET | `/api/health` | Service and validator status |
| POST | `/api/convert` | Convert source; optionally run validation |
| POST | `/api/import/github` | Import a public GitHub repository |
| POST | `/api/import/zip` | Import a ZIP project |
| POST | `/api/import/deps` | Import supported external dependency packages |
| POST | `/api/export` | Export a migrated project as ZIP |

Conversion request example:

```json
{
  "files": [
    {"name": "utils.go", "content": "package utils\nfunc Max(a, b int) int { return max(a, b) }"}
  ],
  "architecture": "auto",
  "validate": true
}
```

The response contains generated files, diagnostics, transformation counts, module information and validation results. Conversion success and GnoVM validation are separate outcomes.

### Deployment

Production runs on Vercel. Cloud validation uses disposable, network-denied Vercel Sandboxes with the pinned Gno v1.8.1 toolchain. Local Docker validation remains available. Uploaded code is not executed directly on the web server. Deployment credentials remain server-side.

- [Compatibility package](https://onyx.testnets.gno.land/p/g1dq5gpv34he3k2awa4gtyunqw9llgfms5p94gnr/go2gno/compat)
- [Demo realm](https://onyx.testnets.gno.land/r/g1dq5gpv34he3k2awa4gtyunqw9llgfms5p94gnr/go2gno/demo_v3)

## Quality assurance

Recorded v0.14 QA results:

| Suite | Result |
| --- | ---: |
| GnoVM regression tests | 5,115 / 5,115 passed |
| Fixed Go/Gno differential corpus | 430 / 430 exact output matches |
| Negative migration cases | 100 / 100 rejected as expected |

These are results for defined test corpora, not a universal Go compatibility rate. Test suites may overlap. Reproduce the local checks with `go test ./...` and `go vet ./...`; use `bash scripts/qa-v14.sh` for the extended matrix with Docker.

## Current limitations

- Generic specialization is limited to supported declarations and resolvable concrete types; generated APIs may differ from Go APIs.
- Unsupported standard library calls, OS/network access, concurrency and unresolved dependencies may require manual migration.
- A pure package or realm draft is not an audited smart contract. Cross-realm state ownership and authorization require review.
- Validation checks compilation and included tests; it does not prove complete behavioral equivalence or security.
- Cloud payload, execution and resource limits can restrict large projects.

## Development roadmap

Prototype targets are relative to funding and project kickoff, not fixed release commitments.

| Phase | Target | Deliverables |
| --- | --- | --- |
| 1 — AI migration agents | Weeks 2–4 | Diagnostic-driven patch proposals, specialized repair and test agents, GnoVM feedback, human approval of semantic changes |
| 2 — Behavioral verification | Weeks 2–4 | Automated Go/Gno differential execution, state-transition comparison, reproducible counterexamples and separate equivalence reports |
| 3 — Learning from failures | Weeks 4–6 | ML-assisted ranking of candidate repairs and regression tests; evaluation on a held-out corpus |
| 4 — Library migration pipeline | Weeks 4–8 | Dependency-aware migration, upstream test execution, differential checks, gas profiling, license preservation and reproducible artifacts |

### Acceptance criteria

- Every proposed migration patch is inspectable and reproducible.
- Unsupported behavior remains explicit; no silent test exclusion or false validation success.
- Library migration reports retain original test outcomes, dependency versions, gas measurements and licensing information.
- New AI/ML features are evaluated against the deterministic baseline before being enabled by default.

AI/ML features are planned, not shipped. The deterministic converter remains the source of truth. No autonomous signing or deployment; no proprietary source is used for model training without explicit opt-in.

## References

- [Go/Gno compatibility](https://docs.gno.land/resources/go-gno-compatibility/)
- [Gno project configuration](https://docs.gno.land/resources/configuring-gno-projects/)
- [Gno testing](https://docs.gno.land/resources/gno-testing/)
- [Gno v1.8.1](https://github.com/gnolang/gno/releases/tag/v1.8.1)
- [MIT License](LICENSE)
