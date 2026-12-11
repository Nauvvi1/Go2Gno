# Go2Gno

**Write in Go. Build on Gno.**

Go2Gno is an open-source migration tool that converts modern Go code into Gno, helping developers bring existing Go libraries and business logic to Gno.land. It uses Go's AST and type checker for deterministic, type-aware transformations without relying on an LLM.

**[Live App](https://go2gno.sbs) · [Video Demo](https://youtu.be/oC1bSmYSpHM) · [Onyx Testnet](https://onyx.testnets.gno.land/r/g1dq5gpv34he3k2awa4gtyunqw9llgfms5p94gnr/go2gno/demo_v3)**

## Features

- Live Go-to-Gno conversion with side-by-side source editors.
- Generic specialization and standard library compatibility helpers.
- Multi-file and multi-package migration with import rewriting.
- Public GitHub repository, ZIP and local file imports.
- Actionable diagnostics and automatic generation of Gno module files.
- Real GnoVM linting and test execution in isolated environments.
- ZIP export with migrated source and a conversion report.

## How it works

```text
Go source -> AST & type analysis -> Transformations -> Gno source -> GnoVM validation
```

The web interface and CLI share the same Go conversion engine. The frontend is embedded in the Go binary; no separate frontend build or database is required.

## Validation

Recorded v0.14.0 QA results using the official Gno toolchain:

| Test suite | Result |
| --- | ---: |
| Functional regression cases | 5,115 / 5,115 passed |
| Go vs. Gno output comparison | 430 / 430 matched |

These results cover the tested corpus, not arbitrary Go projects. Unsupported constructs and dependencies are reported explicitly. Passing validation does not guarantee behavioral equivalence or smart contract security.

## On-chain deployment

The reusable compatibility package and a working demonstration realm are deployed on the Gno.land Onyx testnet:

- [Compatibility package](https://onyx.testnets.gno.land/p/g1dq5gpv34he3k2awa4gtyunqw9llgfms5p94gnr/go2gno/compat)
- [Live demo realm](https://onyx.testnets.gno.land/r/g1dq5gpv34he3k2awa4gtyunqw9llgfms5p94gnr/go2gno/demo_v3)

## Run locally

Requires Go 1.23 or later.

```bash
git clone https://github.com/Nauvvi1/Go2Gno.git
cd Go2Gno
go run ./cmd/go2gno serve -validator off
```

Open [localhost:8080](http://localhost:8080). To enable local GnoVM validation, install Docker and run:

```bash
docker pull ghcr.io/gnolang/gno/gno:v1.8.1
go run ./cmd/go2gno serve -validator docker
```

## CLI

```bash
go run ./cmd/go2gno convert -out migrated ./my-go-project
```

## Development

```bash
go test ./...
go vet ./...
```

See [ROADMAP.md](ROADMAP.md) for future development plans.
