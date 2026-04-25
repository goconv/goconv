# Deployment guide

This document covers production deployment, scaling, and operations for
goconv.

**Run goconv in Docker whenever you can.** The `goconv-tools` image bakes
LibreOffice, Pandoc, Poppler, Ghostscript, and CJK fonts in a pinned, tested
combination. The Go binary alone is useless without those dependencies, and
keeping them in a container gives you:

- reproducible, versioned tool installs,
- clean isolation from host libraries,
- an out-of-the-box healthcheck and resource envelope,
- one workflow on laptops, CI, staging, and production.

Reserve the host-native path for active Go-code development.

---

## Recommended: docker-compose

The repository ships a root-level `docker-compose.yml`. The fastest path from
clone to running service is:

```bash
git clone https://github.com/goconv/goconv.git
cd goconv

export GOCONV_TOKEN=change-me
make up
make logs
```

`make up` runs `make docker-local` (building `goconv-tools:latest` and
`goconv:latest`) and then `docker compose up -d`. The compose file:

- exposes `${GOCONV_PORT:-8000}`,
- mounts `./storage` for persistent outputs and logs,
- mounts `./config` read-only so you can tweak YAML without rebuilding,
- wires up a `/v1/healthz` healthcheck and resource limits
  (default `2 CPU`, `2 GiB` limit; `0.5 CPU`, `512 MiB` reservation).

Override anything through an `.env` file next to the compose file.

---

## Topology options

goconv is a single stateless binary. Typical deployments:

1. **Single instance + local volume** — simplest, fits small/medium loads.
2. **Multiple instances behind a load balancer** — horizontal scaling.
   Because outputs live on local disk, either:
   - Use a shared filesystem (NFS / EFS / etc.) for `storage.output_dir`, or
   - Use sticky sessions so the download endpoint routes back to the
     instance that produced the artifact.
3. **Kubernetes** — run as a `Deployment` with `PersistentVolumeClaim` for
   `storage/` and a CronJob-style retention sweep that's already built in.

The process itself has no database dependency. All runtime state is on disk.

## System requirements

The only host requirement is a recent Docker (Compose v2). Everything else —
LibreOffice (≥ 7.x), Pandoc (≥ 2.x), Poppler utilities (`pdftoppm`,
`pdftohtml`), Ghostscript, and Noto CJK fonts — is baked into the
`goconv-tools` image.

Installing these tools directly on the host is intentionally unsupported:
the version drift between host distros, CI, and production is too painful to
debug, and the goconv-tools image already standardises the combination.

## Docker

Two-stage build:

1. `Dockerfile.tools` → image with LibreOffice, Pandoc, Poppler, Ghostscript,
   fonts. Tag: `goconv-tools:latest`.
2. `Dockerfile` → application image `FROM goconv-tools:latest`. Tag:
   `goconv:latest`.

```bash
make docker-tools    # build goconv-tools:latest
make docker          # build goconv:latest (uses tools image)
# or both in one shot
make docker-local
```

Run:

```bash
docker run --rm -d --name goconv \
  -p 8000:8000 \
  -e GOCONV_TOKEN=change-me \
  -v /var/lib/goconv:/app/storage \
  goconv:latest
```

Mount `/app/storage` on persistent volume so conversion outputs and logs
survive restarts.

## Systemd (container-based)

If you're not using compose, wrap the container with systemd:

```
[Unit]
Description=goconv document conversion
After=network-online.target docker.service
Requires=docker.service

[Service]
Type=simple
ExecStartPre=-/usr/bin/docker rm -f goconv
ExecStart=/usr/bin/docker run --rm --name goconv \
  -p 8000:8000 \
  -e GOCONV_TOKEN=change-me \
  -v /var/lib/goconv:/app/storage \
  goconv:latest
ExecStop=/usr/bin/docker stop goconv
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
```

## Kubernetes (sketch)

Liveness and readiness probes:

```yaml
livenessProbe:
  httpGet: { path: /v1/healthz, port: 8000 }
  initialDelaySeconds: 3
  periodSeconds: 10
readinessProbe:
  httpGet: { path: /v1/readyz, port: 8000 }
  initialDelaySeconds: 5
  periodSeconds: 15
```

Recommended pod resource starting point (single document conversions):

```yaml
resources:
  requests:
    cpu:    "500m"
    memory: "1Gi"
  limits:
    cpu:    "2"
    memory: "2Gi"
```

Increase CPU/memory when `libreoffice.max_concurrency > 4` or when you
frequently convert large PDFs.

## Capacity planning

- Each LibreOffice conversion can momentarily consume several hundred MB.
- `libreoffice.max_concurrency` caps the number of simultaneous soffice
  processes, which is the dominant driver of RAM usage.
- `libreoffice.queue_mode=wait` smooths bursts; `reject` is better when an
  upstream retry strategy is smarter than queuing.
- Pandoc and Poppler utilities are cheap compared to LibreOffice.
- Ghostscript peaks when compressing large PDFs; budget accordingly.

## Storage and retention

All outputs go under `storage.output_dir`. The built-in janitor removes
directories older than `storage.retention.ttl` (default 24h) every
`storage.retention.sweep_interval` (default 15m).

For archival or multi-instance deployments:

- Point `storage.output_dir` at shared storage.
- Disable retention (`ttl: -1s`) if downstream systems take custody of the
  files and handle lifecycle themselves.
- The download endpoint (`GET /v1/outputs/:job/:file`) is stateless and
  reads from the same volume, so it will serve whatever is still on disk.

## Observability

- `GET /v1/metrics` exposes Prometheus metrics (see `docs/API.md`).
- Logs are structured via zap. The middleware avoids printing binary
  responses and truncates textual bodies at 4 KiB.
- Tracing: each request is tagged with a `trace` UUID in structured logs.

Recommended Prometheus rules to bootstrap alerting:

```yaml
- alert: GoconvHigh5xx
  expr: sum(rate(goconv_http_requests_total{status=~"5.."}[5m])) > 0.1
  for: 10m
- alert: GoconvConversionSlow
  expr: histogram_quantile(0.95,
         sum by (le, route) (rate(goconv_http_request_duration_seconds_bucket[5m]))
        ) > 60
  for: 15m
```

## Security

- Always set `auth.token` (or inject `GOCONV_TOKEN`) in production.
- Terminate TLS at a trusted edge (NGINX, Envoy, ALB). goconv itself speaks
  HTTP by design to stay focused on conversion.
- Lock down `cors.allowed_origins` to the exact front-end hostnames that need
  to reach the API; never ship `*` to production.
- The download endpoint strictly confines paths to `storage.output_dir` and
  rejects `/`, `\`, or `..` in `:file`. Don't run goconv under a privileged
  user.
- Inputs are executed by LibreOffice — do not expose goconv to anonymous
  public upload. Keep it behind an authenticated application or gateway.

## Graceful shutdown

SIGINT/SIGTERM triggers a shutdown that:

1. Stops the HTTP listener.
2. Waits up to `http.shutdown_timeout` for in-flight requests to finish.
3. Stops the retention janitor.
4. Returns from `main`.

Overlapping long-running conversions (e.g. huge PDFs) may still be killed
when the timeout elapses, so choose a value that matches your longest
expected call.

## Upgrades

- Upgrades are restarts. There's no schema or persistent state to migrate.
- During rolling upgrades, in-flight requests from the retiring replica are
  best-effort completed within `http.shutdown_timeout`.
- Always re-run `make swag` and commit `docs/swagger.*` when the public API
  surface changes.
