# VPS setup

Go2Gno serves a static frontend and API on a single port. Run as an unprivileged user on a Linux VPS. Default port 8080, localhost only. Ensure Go 1.23+ for source builds and Docker for validation.

```sh
go build -trimpath -o go2gno ./cmd/go2gno
sudo install -m 755 go2gno /usr/local/bin/go2gno
sudo useradd --system --create-home --shell /usr/sbin/nologin go2gno
```

For a private demo, start with validation disabled, then configure a rootless Docker daemon or an appropriately isolated runner for the service user. Docker group membership on a rootful daemon is effectively root access; do not casually grant it to a public service. The validation process starts Docker containers on the same host, not inside the application container.

Copy `scripts/go2gno.service` to `/etc/systemd/system/go2gno.service`. Edit its validator mode after Docker setup, and test with the service identity. Pull the pinned official image with the same Docker daemon. Then:

```sh
sudo systemctl daemon-reload
sudo systemctl enable --now go2gno
curl http://127.0.0.1:8080/api/health
```

Point a TLS reverse proxy to `127.0.0.1:8080`; preserve the public Host header, cap request bodies at 192 MiB (or per endpoint: 32 MiB ZIP, 64 MiB conversion JSON, 192 MiB export JSON), rate-limit expensive endpoints, and allow up to 240 seconds for validation responses. The server's same-origin checks expect the browser Origin to match the preserved Host. Review deployment security before accepting untrusted public traffic. Validate that the official image starts with the documented flags, and run tests on your deployment host. Rootless Docker installations may need `DOCKER_HOST` configured for the service user. Keep the validation image patched and pinned to the network's compatible release.

The health endpoint indicates whether the configured runner executable exists, not whether the daemon/image is operational; verify by using the Validate button on a trusted sample. If a VM command fails, actual stderr/stdout appears in the application. No private keys or Testnet wallet credentials are needed on the web server.
