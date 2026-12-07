# Go2Gno — Vercel + VPS deployment

Repository: https://github.com/Nauvvi1/Go2Gno

This configuration is for the existing v0.14 static UI at `internal/webapp/static` and a separate Go2Gno HTTP server. No framework migration or Node dependencies are required. The source and existing service file are not replaced.

## 1. Copy the files into the repository

Copy the archive contents (including hidden files) to the project root, not into a nested directory. Merge `.gitignore` if you already created one. `vercel.json` has a deliberately invalid placeholder API origin: the static site can deploy before the VPS is configured, but API functionality will not work until the origin is set.

## 2. VPS backend

Use a dedicated Ubuntu instance if enabling public Docker validation. Install Go compatible with `go.mod` (prefer the version used for your successful QA), Git, Docker, and a TLS reverse proxy such as Caddy. Review the existing server and `scripts/go2gno.service` before enabling public access. Docker access is privileged; do not mount the Docker socket inside containers running submitted code. Confirm the validator uses bounded, isolated, unprivileged containers with networking disabled, execution deadlines and resource caps. Set rate/concurrency limits for import/conversion/validation, and audit GitHub import URL restrictions before making the API public. This package does not change or audit those existing controls.

```sh
git clone https://github.com/Nauvvi1/Go2Gno.git
cd Go2Gno
go build -o /tmp/go2gno-server ./cmd/go2gno
/tmp/go2gno-server serve -h
docker pull ghcr.io/gnolang/gno/gno:v1.8.1
/tmp/go2gno-server serve -addr 127.0.0.1:8080 -validator docker -workers 2
```

Run the server as an appropriately isolated service account, not as root. The CLI flags above match the earlier project release usage; check `serve -h` in the current checkout. The command is a foreground test; for permanent operation adapt the existing `scripts/go2gno.service` to the built binary, working directory, account and loopback address. Do not copy a service unit without checking these fields. Use `-workers 1` for a small VPS if needed.

Set a public DNS A/AAAA record for the API hostname and configure HTTPS. `deploy/Caddyfile.example` is an optional Caddy site block; replace the placeholder and merge it into the existing configuration. Do not expose port 8080 publicly. Validate the reverse proxy configuration before reloading. On a shared VPS, preserve existing sites, firewall and TLS configurations. HTTPS must be reachable from Vercel; no self-signed certificate.

Verify the backend from outside the VPS:

```sh
curl -fsS https://YOUR_REAL_BACKEND_HOST/api/health
python3 deploy/smoke.py https://YOUR_REAL_BACKEND_HOST --api-only --validate
```

## 3. Configure and import on Vercel

On your Mac, in the project root:

```sh
python3 deploy/configure-vercel.py https://YOUR_REAL_BACKEND_HOST
bash deploy/vercel-build.sh
git add vercel.json .vercelignore .gitignore deploy/
git commit -m "chore: configure Vercel frontend and VPS API routing"
git push origin main
```

Go to https://vercel.com/new, select GitHub repository `Nauvvi1/Go2Gno`, choose framework preset **Other**, root directory `.` (repository root), then Deploy. The checked-in `vercel.json` sets no dependency installation, a simple asset check as build command and `internal/webapp/static` as output directory. No environment variables or API secrets are needed for this deployment configuration. The backend origin is a public address, not a credential. If Vercel requests values explicitly, use those in `vercel.json`.

The frontend retains its same-origin `/api/...` calls; the rewrite preserves the API path. Static assets work at root and at `/static/...`.

## 4. Public smoke test

```sh
python3 deploy/smoke.py https://YOUR_VERCEL_HOST --validate
```

Also test ZIP import/export and GitHub import through the actual browser; no live deployment was tested when preparing these files. If the placeholder was deployed first, commit the correct API URL and redeploy. An HTTP 502 or `ROUTER_EXTERNAL_TARGET_ERROR` generally means the upstream is unreachable or too slow. Vercel's external proxy timeout is 120 seconds per its limits documentation; long conversions/validation may need a later asynchronous job API, not an increase to serverless function duration. Avoid caching API responses that contain uploaded source code. Review public abuse controls and resource limits before opening the demo to arbitrary traffic.

Vercel documentation: https://vercel.com/docs/routing/rewrites and https://vercel.com/docs/project-configuration/vercel-json and https://vercel.com/docs/limits.
