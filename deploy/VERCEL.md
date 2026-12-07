# Go2Gno v0.14 — full-stack deployment on Vercel

Repository: https://github.com/Nauvvi1/Go2Gno

## Architecture

This replaces the previous static-site/external-API configuration. `Dockerfile.vercel` packages the **existing** Go2Gno HTTP server, embedded HTML/CSS/JS and full Go toolchain; all HTTP routes are handled by that server. No external API URL or VPS is required. The converter, imports, ZIP handling and frontend are unchanged. Go 1.27.4 is selected to match the release QA recorded on macOS, including its JSON semantics. Local Docker validation and CLI-only trusted local validation remain unchanged.

The new web-server validator mode `sandbox` runs the existing Gno lint/test sequence in a disposable, network-denied Vercel Sandbox. The Gno binary and standard library come from the official v1.8.1 image (pinned manifest digest). A separate project-scoped Vercel Container Registry (VCR) image provides the toolchain. The server does **not** run uploaded code as a local host process or start Docker inside its own Function. The SDK runs server-side only. Each validation has one fresh sandbox, no persistence, no passed-in guest credentials, 1 vCPU (Sandbox allocates memory per vCPU), a bounded log, and the existing 75-second validation deadline, including setup and cleanup. The guest Go memory target is 512 MiB, a **soft** limit, not the original Docker hard memory cap. The default cloud server uses one API worker per instance; this is not a global rate limit.

## 1. Test the patch locally

From the repository root:

```sh
go build ./...
go test ./internal/validator ./internal/webapp ./internal/projectio
node --test deploy/sandbox/run.test.mjs
```

Optional but recommended: test the exact server image using Docker Desktop.

```sh
docker build --platform linux/amd64 -f Dockerfile.vercel -t go2gno-vercel:local .
docker run --rm -p 127.0.0.1:8080:8080 go2gno-vercel:local
```

In another terminal:

```sh
python3 deploy/smoke.py http://127.0.0.1:8080
```

Without Vercel credentials and an image configuration, the server intentionally reports `validator: false` and continues to convert code. Validation reports `unavailable`, never a fake PASS. The local Docker CLI remains available with the old `go run ./cmd/go2gno serve -validator docker` command.

## 2. Deploy the application image

In the existing Vercel project linked to `Nauvvi1/Go2Gno`:

- Framework preset: **Container**. The committed `vercel.json` declares this explicitly.
- Root directory: repository root (`.`).
- Disable the previous custom Build, Install and Output Directory overrides (they were for the static-only deployment).
- Set the project environment variable `PORT=8080` in Production (and Preview if used).
- Leave Fluid Compute enabled. A Function duration of at least 180 seconds is recommended if configurable on your plan, to accommodate conversion plus validation. A lower platform deadline can still interrupt requests.
- Keep Vercel OIDC enabled / automatically exposed system environment variables enabled. Do not paste credentials into source files.

Commit and push the changes. Vercel should detect `Dockerfile.vercel`, build the HTTP image and route requests to it. Do not run `deploy/configure-vercel.py` or use the old static build/output commands. They are obsolete for this deployment. A small public smoke test should pass even before configuring GnoVM:

```sh
python3 deploy/smoke.py https://go2gno.vercel.app
```

If the project settings keep choosing the old preset, switch it to Container explicitly in the dashboard, clear previous overrides and redeploy. Container runtime availability depends on your Vercel project/account (beta). If the platform requires the larger-function opt-in, enable it for this project according to the build error; the runtime includes the Go toolchain and can be larger than an ordinary serverless function.

## 3. Publish the isolated Gno toolchain image (once)

Docker Desktop is needed on your Mac only to build/push the image. No Docker daemon or VPS is needed in production. Link the CLI to the **existing** Vercel project:

```sh
npx --yes vercel@latest link
```

Choose the correct Vercel scope and existing `go2gno` project. Find the **Vercel team/account slug** and project slug in the dashboard (not necessarily your GitHub username). Then:

```sh
bash deploy/publish-sandbox.sh YOUR_VERCEL_TEAM_SLUG go2gno
```

The script authenticates Docker to VCR, builds `deploy/sandbox/Dockerfile` for linux/amd64, and pushes the image to `vcr.vercel.com/<team>/<project>/go2gno-gno:v1.8.1`. Wait for the VCR dashboard to report the image ready; Sandbox uses VCR's prepared image. This is a separate image from the application deployment. Do not change the default tag to an unreviewed image.

In Vercel project Settings -> Environment Variables, set:

```text
PORT=8080
GO2GNO_SANDBOX_IMAGE=go2gno-gno:v1.8.1
```

Use the project-relative VCR image reference above. With Vercel OIDC enabled, the Sandbox SDK uses the automatically provided `VERCEL_OIDC_TOKEN`; do not create or commit a token manually. If an account cannot expose OIDC at runtime, the adapter also supports the SDK's explicit `VERCEL_TOKEN`, `VERCEL_TEAM_ID`, `VERCEL_PROJECT_ID` variables, set securely in Vercel, but OIDC is preferred. Never give these variables to the browser or guest. Redeploy after setting environment variables.

## 4. Verify the public release

```sh
curl -fsS https://go2gno.vercel.app/api/health
python3 deploy/smoke.py https://go2gno.vercel.app --validate --github
```

The health response should contain `"status":"ok"`, `"validationMode":"sandbox"`, and `"validator":true`. This means configuration and local bridge detection succeeded, not that a cloud job has passed. The smoke script checks real conversion, ZIP import/export, optional GitHub import, a successful Gno test, and a deliberately failing Gno test. It requires actual test results (not just HTTP 200). Do not advertise production GnoVM support until these pass.

## Limits, security and operational notes

- Vercel Functions impose request/response payload limits (normally 4.5 MB); the existing larger local limits (10 MiB source / 32 MiB archives) are not guaranteed on Vercel. Large projects may get HTTP 413 or response-too-large errors. Chunked object-storage upload/download is not implemented in this deployment patch.
- VCR image availability, Vercel Sandbox quotas, OIDC, beta Container access and Function duration depend on your project/account. A Sandbox or image creation failure is `unavailable`, not a conversion success for validation. A genuine Gno test failure is `failed`; deadline expiry is `timeout`.
- Sandbox validation can incur charges. Configure project spend alerts/limits where available and WAF rate limiting on `/api/convert` and import routes before public contest traffic. One validation slot per instance does not prevent many autoscaled instances. No global distributed quota is included.
- The bridge sends migrated files only, not the Vercel credentials, and uses `persistent:false` and `networkPolicy:'deny-all'`. Source is transiently processed in Vercel's infrastructure; do not make a blanket claim that infrastructure retains nothing. Logs and errors are bounded. The guest has a different security/resource profile from the old Docker container; this is not an independent security audit.
- Production image build installs an exact direct Sandbox SDK version (5.2.0); transitive packages are resolved at build time (no generated npm lockfile in this patch). Docker/VCR and actual cloud authentication must be verified in the target project.

## References

- https://vercel.com/blog/dockerfile-on-vercel
- https://vercel.com/kb/guide/docker
- https://vercel.com/changelog/vercel-sandbox-now-support-custom-images
- https://vercel.com/changelog/introducing-vcr-vercel-container-registry
- https://vercel.com/docs/vercel-sandbox/sdk-reference
- https://vercel.com/docs/functions/limitations
- https://github.com/gnolang/gno/releases/tag/v1.8.1
