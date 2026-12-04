# Go2Gno

**Write in Go. Build on Gno.**

Go2Gno is an independent, open-source migration workbench for Gno.land. Paste modern Go, inspect the converted Gno source, review every transformation and export the complete migrated package. The converter uses Go's parser, AST and type checker, not an LLM or blind search-and-replace.

This is the initial hackathon implementation, not a universal Go compiler or a contract security auditor. The included compatibility package has not been published to Onyx yet. The release includes the deployment script and a real official Gno validator integration, but requires Docker/Gno to execute that integration.

## Quick start

From the extracted archive on Linux x86-64:

```sh
chmod +x bin/go2gno-linux-amd64
./bin/go2gno-linux-amd64 serve -addr 127.0.0.1:8080
```

On Windows x86-64, install Go 1.23+ and open PowerShell in the extracted folder:

```powershell
go build -o go2gno.exe ./cmd/go2gno
.\go2gno.exe serve -addr 127.0.0.1:8080
```

Open <http://localhost:8080>. Conversion and export work without Docker, npm, or an API key. Install Go 1.23+ on the host for reliable standard-library type resolution; the binary alone can convert import-free snippets. GitHub imports require internet access. If the binary does not match your OS or CPU, build from source (Go 1.23+):

```sh
go build -o go2gno ./cmd/go2gno
./go2gno serve
```

The Go binary embeds the entire responsive, dependency-free HTML/CSS/JavaScript frontend. No separate frontend build or database is required. The initial proposed React/Monaco stack was simplified to remove dependency installation and improve portability; the code editor uses native text input with a synchronized syntax-highlight layer, line numbers and clickable diagnostics.

## Use the web app

- Paste or type Go in the left pane. Live conversion runs after a short debounce; turn it off for manual conversion. Ctrl/Cmd+Enter also triggers conversion.
- Pick an included example, upload `.go` files, a ZIP, or a folder. A public GitHub repository import uses its default branch via GitHub's archive API. It does not execute repository code or install dependencies.
- Use **Settings** to choose a valid `gno.land/p/<namespace>/<package>` path. Local imports are rewritten when a root `go.mod` is provided. Multiple packages are exported with `gnomod.toml` files and an empty `gnowork.toml`.
- Inspect clickable warnings and errors, select output files, copy the visible Gno code or download a ZIP containing all output files and `go2gno-report.json`.
- Choose **Validate** to run the real Gno lint/test pipeline. An unavailable validator, unsupported syntax or a failure never becomes a green Gno validation result. A successful conversion alone is not validation.

## Official validation

Install Docker on the machine that runs the server, then pull the official pinned image:

```sh
docker pull ghcr.io/gnolang/gno/gno:v1.8.0
./go2gno serve -addr 127.0.0.1:8080 -validator docker
```

The official image tag is pinned to the Gno v1.8.0 release; verify the version against the live target network before a submission. The API launches a short-lived, non-root, network-disabled container with dropped capabilities, read-only source mount/root filesystem, temporary writable storage, CPU/memory/PID limits and a total time limit. Docker must be running and accessible to the server user. The server does **not** fall back to executing uploaded code on the host. A Docker socket must not be exposed over TCP or passed to the public frontend. Docker images and package dependencies are not automatically downloaded in response to user input.

The service validates up to 12 packages sequentially. It runs `gno lint .` and `gno test .` in each package and displays actual tool output. Cross-package dependency resolution relies on Gno's workspace support; if the official toolchain cannot resolve a dependency in the offline container, validation fails explicitly. Lint/test passing does not prove behavioral equivalence, security, chain publication or mainnet compatibility.

For *trusted local source only*, you can use the installed `gno` binary from the CLI, without Docker:

```sh
./go2gno convert -out migrated -validate -validator local ./examples
```

Do not use the CLI local mode on unknown repositories. The web server does not allow local mode.

## CLI

```sh
./go2gno version
./go2gno convert -out migrated ./examples
./go2gno convert -out migrated-package -module gno.land/p/myname/mypackage ./my-go-project
./go2gno convert -out migrated-repo https://github.com/owner/repository
./go2gno convert -out checked -validate ./examples
```

Input can be a file, folder, ZIP or public GitHub URL. The output directory must not already exist. The CLI writes draft output and diagnostics even when migration is blocked, but exits nonzero on conversion errors or a requested validation that did not pass. Use `-module` to choose a target path and `-validate` to request official checks.

## Migration profile

The current profile is conservative. Supported rewrites include integer and string `min`/`max` (nested and multi-argument calls, constant folding, package-level named types), `clear` for supported maps and slices, and concrete specializations of `slices.Clone`, `Contains`, `Index`, `Reverse`, `Equal`, `IsSorted`, `Min`, `Max`, `Delete`, `Compact`, plus `maps.Clone`, `Copy`, `Equal`. Internal imports are relocated from a root Go module to a Gno package path. Generated helpers are local, deterministic, collision-resistant and require no third-party imports. The native `gno/compat` package additionally supplies reusable concrete implementations for downstream Gno developers.

The converter keeps unsupported constructs visible and reports them. General generic declaration specialization, float min/max NaN and signed-zero behavior, complex numbers, uintptr, goroutines/channels, OS/network access, dot imports, Go compiler directives, Go 1.22 iterator/range features and unported third-party dependencies may require redesign. Some API behavior is chain-specific. The current analyzer does not resolve remote Go modules, apply arbitrary build tags, migrate cgo, infer realms/access control or convert executable services into on-chain applications automatically. Generic functions passed as values or explicitly instantiated require manual review. Input is restricted to Go source and go.mod (500 files, 10 MiB); resource assets and arbitrary Go workspace layouts are not migrated. `go.mod` is not executed and external dependency fetches are disabled during conversion.

### Compatibility package / Testnet

The `gno/compat` directory contains a pure Gno package and its Gno unit tests. It uses a demo namespace in source; deploy with your own namespace or `g1...` address, not the demo namespace. No private key belongs in this project. The tool works even before publication because it generates self-contained typed helpers; the reusable package is a complementary native artifact.

1. Install the official `gno` and `gnokey` tools and obtain a funded Onyx testnet account. See [installation](https://docs.gno.land/builders/install/) and [networks](https://docs.gno.land/resources/gnoland-networks/).
2. Test the compatibility package locally: `cd gno/compat && gno lint . && gno test .`.
3. Run `bash scripts/deploy-testnet.sh <gnokey-key-name> <your-namespace-or-g1-address>` from the repository root. The script runs Gno tests, displays the target, asks for explicit confirmation and uses `gnokey maketx addpkg` against `onyx-1`. The transaction may charge testnet fees and storage deposit. Adjust fee/gas if required by the network.
4. Check package activation using the command printed by the script. Add the actual package URL, transaction hash and activation evidence to the submission. Do not claim deployed status until verified.

Example after publishing (replace the namespace with your actual namespace):

```go
package example
import "gno.land/p/your_namespace/go2gno_compat"
func Clamp(v, lo, hi int) int { return compat.ClampInt(v, lo, hi) }
```

## Testing

```sh
go test -count=1 ./...
go vet ./...
node --check internal/webapp/static/app.js # optional JS syntax check
```

The tests cover AST transformations, unsupported syntax, type checking of generated Go-shaped source, a deterministic behavior fixture, local multi-package imports, path traversal, ZIP round trips, GitHub URL policy, validation status and HTTP API. The trusted Go behavior fixture is not a substitute for real GnoVM tests. GitHub Actions also defines an official Gno image integration run; it must pass in a connected environment before the contest submission.

## Deploy on one VPS

Build the executable or copy the matching binary and run as a dedicated service account. Bind to localhost behind your HTTPS reverse proxy. The conversion endpoint does not need a database or API key. Use rootless Docker if possible for public validation, a reverse-proxy rate limit and memory/CPU limits for the whole service, and do not enable public access before reviewing these safeguards. See `docs/DEPLOY.md`. User source is processed transiently in memory and validation temp directories, removed after use; source is not intentionally persisted by the application. Reverse proxy/access logging and OS/container infrastructure are operator-controlled.

## Roadmap

See [ROADMAP.md](ROADMAP.md) for the three- and six-month vision. Roadmap features are planned, not implemented promises. The ambition is to make the broader Go ecosystem accessible to Gno.land, while protecting determinism and preserving developer control.

## References

- [Official Go/Gno compatibility matrix](https://docs.gno.land/resources/go-gno-compatibility/)
- [Gno project configuration](https://docs.gno.land/resources/configuring-gno-projects/)
- [Gno testing](https://docs.gno.land/resources/gno-testing/)
- [gnokey deployment](https://docs.gno.land/users/interact-with-gnokey/)
- [Gno releases](https://github.com/gnolang/gno/releases)

Independent project; not an official Gno.land product. MIT license.

### Large projects (v0.1.1)

Import up to 500 input files and 10 MiB of source; ZIP downloads/uploads up to 32 MiB of input archive. Export permits 1002 files and 32 MiB of output (including report). Large projects (>50 files or >512 KiB) require explicit Convert. The server defaults to two concurrent API jobs across import, conversion, validation and export, with four additional waiting slots and a three-second admission timeout (HTTP 429 with Retry-After). Set `serve -workers 1` for a small VPS, or up to 4 after measuring memory. Cancellation is checked between conversion stages; a type-check already in progress is not forcibly interrupted. This is bounded concurrency on one server, not distributed load balancing or a strict per-request memory sandbox.
