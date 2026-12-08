# goconv

Language: **English** | [简体中文](./README.zh-CN.md)

[![Go Version](https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](./LICENSE)
[![Repository](https://img.shields.io/badge/GitHub-goconv%2Fgoconv-181717?logo=github)](https://github.com/goconv/goconv)

`goconv` is a headless document conversion service for backends, AI workflows,
and automation pipelines. It wraps **LibreOffice, Pandoc, Poppler, and
Ghostscript** behind a single HTTP API, persists results to disk, and returns
durable download URLs instead of huge base64 blobs.

Repository: <https://github.com/goconv/goconv>

---

Full documentation lives under [`docs/`](./docs/README.md):

- [API reference](./docs/API.md)
- [Configuration reference](./docs/CONFIGURATION.md)
- [Deployment guide](./docs/DEPLOYMENT.md)
- [Go SDK guide](./docs/SDK.md)
- [Architecture notes](./docs/ARCHITECTURE.md)

## Table of contents

- [Features](#features)
- [Architecture](#architecture)
- [Quick start](#quick-start)
- [API overview](#api-overview)
- [Output model](#output-model)
- [Request options](#request-options)
- [PDF utilities](#pdf-utilities)
- [Artifact downloads](#artifact-downloads)
- [Health, metrics, and logging](#health-metrics-and-logging)
- [Auth & CORS](#auth--cors)
- [Configuration reference](#configuration-reference)
- [Docker deployment](#docker-deployment)
- [Go SDK](#go-sdk)
- [Project layout](#project-layout)
- [Development](#development)
- [Troubleshooting](#troubleshooting)
- [Contributing](#contributing)
- [License](#license)

---

## Features

- **One API, many formats**: documents, spreadsheets, slides, drawings, PDFs,
  and common raster image flows.
- **Built for servers**: headless execution, isolated temp profiles,
  configurable concurrency / queueing / timeouts.
- **No more base64**: `/v1/convert` and friends write outputs to
  `storage.output_dir` and return a ready-to-`GET` HTTP download URL (the
  `url` field) in the JSON response.
- **Streaming uploads**: multipart bodies land directly on disk, avoiding
  `io.ReadAll` OOMs.
- **Production-ready**: startup config validation, graceful shutdown,
  Prometheus metrics, background retention sweeper, X-Internal-Token auth with
  constant-time comparison, configurable CORS.
- **Go SDK** in `pkg/goconv` with retries, timeouts, and an optional local
  soffice fallback.

## Architecture

```
┌──────────────┐   multipart    ┌───────────────────────────┐   exec    ┌─────────────────────┐
│  Client/SDK  │ ─────────────► │  goconv (Go + Gin)        │ ────────► │  soffice / pandoc   │
│              │ ◄──────────── │                           │ ◄──────── │  pdftoppm / gs ...  │
└──────────────┘   JSON (url)   │  ┌─────────────────────┐  │           └─────────────────────┘
                                │  │ middleware          │  │
                                │  │  CORS / Auth /      │  │
                                │  │  Metrics / Logging  │  │
                                │  ├─────────────────────┤  │
                                │  │ handler + router    │  │
                                │  ├─────────────────────┤  │
                                │  │ service             │  │
                                │  │  converter / pdf /  │  │
                                │  │  pandoc / thumb /   │  │
                                │  │  retention janitor  │  │
                                │  └─────────────────────┘  │
                                │          ▲                │
                                │          │   write        │
                                │  ┌───────┴─────────────┐  │
                                │  │ storage/outputs/    │  │
                                │  │   <job>/            │  │
                                │  │     main.pdf        │  │
                                │  │     asset-01.png …  │  │
                                │  └─────────────────────┘  │
                                └───────────────────────────┘
```

Request flow:

1. The client uploads via `multipart/form-data`; Gin streams the file to a
   temp spool to keep memory bounded.
2. The service layer picks the right engine per source/target (LibreOffice,
   Pandoc, Poppler, Ghostscript, or the built-in tabular JSON encoder).
3. Each request gets a dedicated `jobDir`
   (`storage/outputs/<uuid>/`); the primary output and any companion assets
   land under that directory.
4. The JSON response returns a `url` field (plus an `assets[].url` list when
   relevant) that clients can `GET` directly to download the artifact.
5. A background `RetentionJanitor` sweeps expired job directories.

## Quick start

> **Docker is the recommended way to run goconv.** The service depends on
> LibreOffice, Pandoc, Poppler, Ghostscript, and CJK fonts; the
> `goconv-tools` image bakes the whole toolchain in a pinned, reproducible
> way. Use the host-native path only when you need the fastest edit/run
> loop while hacking on the Go code.

### Option 1 — Docker Compose (recommended)

```bash
git clone https://github.com/goconv/goconv.git
cd goconv

export GOCONV_TOKEN=change-me      # optional: enable auth
make up                            # builds goconv-tools + goconv and runs docker compose up -d
```

`make up` is equivalent to:

```bash
make docker-local                  # build goconv-tools:latest and goconv:latest
docker compose up -d
```

The bundled `docker-compose.yml`:

- Exposes port `8000` (override with `GOCONV_PORT`).
- Mounts `./storage` for durable outputs and logs.
- Mounts `./config` read-only; the container defaults to `config/prod.yml`.
- Sets an HTTP healthcheck against `/v1/healthz` and sane resource limits.

Handy commands:

```bash
make logs           # follow logs
make down           # stop and remove containers
docker compose ps   # status
```

### Option 2 — plain docker run

```bash
make docker-local
docker run --rm -d --name goconv \
  -p 8000:8000 \
  -e GOCONV_TOKEN=change-me \
  -v $(pwd)/storage:/app/storage \
  goconv:latest
```

### Option 3 — host Go binary + containerised tools (for active development)

Useful when you're iterating on Go code and want the fastest edit/run loop.
The **only host dependency is Docker**; LibreOffice, Pandoc, Poppler, and
Ghostscript all run from the `goconv-tools` image.

```bash
make docker-tools           # build goconv-tools:latest (one-time / on upgrade)
make build                  # builds ./bin/server
./bin/server -conf config/local.yml
```

`config/local.yml` already sets `runtime.mode: docker`, so every tool call
is dispatched via `docker run goconv-tools`. You never have to install
LibreOffice or any other conversion binary on the host.

> **Host-native tools are intentionally unsupported.** Installing the
> conversion toolchain on the host produces drift against CI and prod; stick
> with the containerised tools image above.

### Smoke tests

```bash
curl http://127.0.0.1:8000/v1/healthz
curl http://127.0.0.1:8000/v1/readyz
curl http://127.0.0.1:8000/v1/formats | jq .
```

### First conversion

```bash
curl -X POST http://127.0.0.1:8000/v1/convert \
  -F "file=@document.docx" \
  -F "target_format=pdf" | jq .
```

Example response:

```json
{
  "format": "pdf",
  "url": "http://127.0.0.1:8000/v1/outputs/2c7e…/document.pdf",
  "content_type": "application/pdf",
  "meta": {
    "source_format": "docx",
    "quality": "lossless",
    "duration_ms": 1382
  }
}
```

> `url` is a ready-to-`GET` HTTP link hosted by the same goconv instance
> (`/v1/outputs/:job/:file`). Set `http.public_url` (e.g.
> `https://goconv.example.com`) when running behind a reverse proxy so clients
> get an externally resolvable absolute URL. When unset the handler rebuilds
> the base URL from the incoming request (honouring `X-Forwarded-Proto` and
> `X-Forwarded-Host`).

## API overview

Business endpoints live under `/v1` and require `X-Internal-Token` when auth is
enabled. `/v1/healthz`, `/v1/readyz`, and `/v1/metrics` are always exempt.

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/v1/healthz` | Liveness probe (no external deps) |
| `GET` | `/v1/readyz` | Checks soffice / pandoc / pdftoppm / pdftohtml / gs |
| `GET` | `/v1/formats` | Supported source/target matrix |
| `GET` | `/v1/metrics` | Prometheus metrics |
| `POST` | `/v1/convert` | General-purpose conversion |
| `POST` | `/v1/thumbnail` | First-page thumbnail |
| `POST` | `/v1/pdf/pages` | Render PDF pages to images |
| `POST` | `/v1/pdf/split` | Split a PDF by ranges |
| `POST` | `/v1/pdf/merge` | Merge multiple PDFs |
| `POST` | `/v1/pdf/compress` | Compress a PDF |

> Business endpoints embed the artifact `url` (and any `assets[].url`) in
> their JSON response. Clients just `GET` those URLs to download; there is
> no additional API to remember.

Swagger UI (local config):

- <http://127.0.0.1:8000/swagger/index.html>

### Supported conversions at a glance

`GET /v1/formats` is the authoritative source and now returns two views:

1. `categories[]`: coarse families and union capabilities
2. `formats[]`: the exact source -> target mapping to use for UI and validation

Use `formats[]` when you need the exact answer for a specific source format.
The grouped table below is a human-friendly summary of the same data.

| Source format(s) | Exact target formats | Notes |
| --- | --- | --- |
| Most writer inputs: `doc`, `docx`, `odt`, `rtf`, `txt`, `html`, `xhtml`, `epub` | `doc`, `docx`, `odt`, `rtf`, `txt`, `html`, `xhtml`, `md`, `pdf`, `epub`, `png`, `jpg`, `xls`, `xlsx`, `xlsm`, `ods`, `csv`, `tsv`, `ppt`, `pptx`, `odp` | For each source, remove the source format itself because same-format requests are rejected. |
| Markdown only: `md` | `docx`, `odt`, `rtf`, `txt`, `html`, `pdf`, `epub` | Markdown is a special Pandoc-backed path. No `md -> doc`, `md -> xhtml`, `md -> png`, or office-family bridge like `md -> xlsx`. |
| Most tabular inputs: `xls`, `xlsx`, `xlsm`, `ods`, `csv`, `tsv` | `xls`, `xlsx`, `xlsm`, `ods`, `csv`, `tsv`, `json`, `html`, `pdf`, `png`, `jpg`, `doc`, `docx`, `odt`, `rtf`, `txt`, `xhtml`, `md`, `epub`, `ppt`, `pptx`, `odp` | Includes cross-office bridges such as `xlsx -> docx` and `csv -> pptx`. Same-format requests are rejected. |
| JSON tabular input: `json` | `xls`, `xlsx`, `xlsm`, `ods`, `csv`, `tsv`, `html`, `pdf`, `png`, `jpg` | JSON does not bridge into Writer or Impress outputs. |
| Slides: `ppt`, `pptx`, `odp` | `ppt`, `pptx`, `odp`, `html`, `pdf`, `png`, `jpg`, `svg`, `doc`, `docx`, `odt`, `rtf`, `txt`, `xhtml`, `md`, `epub`, `xls`, `xlsx`, `xlsm`, `ods`, `csv`, `tsv` | Includes `pptx -> pdf`, `pptx -> svg`, `pptx -> xlsx`. Same-format requests are rejected. |
| Drawings / images: `odg`, `svg`, `png`, `jpg`, `jpeg` | `odg`, `svg`, `pdf`, `png`, `jpg`, `html` | Draw family only. Same-format requests are rejected; `jpeg` is accepted as a source alias and normalized to `jpg`. |
| PDF: `pdf` | `png`, `jpg`, `html` | PDF source is export-only in `/v1/convert`. Use `/v1/pdf/pages`, `/v1/pdf/split`, `/v1/pdf/merge`, `/v1/pdf/compress` for PDF-specific workflows. |

Practical rules:

- **Do not treat `categories[].sources x categories[].targets` as a full cartesian
  product.** Use `formats[]` for exact validation.
- **Writer / Calc / Impress are mutually reachable** for most office inputs via
  an internal HTML bridge, so conversions like `docx -> xlsx`, `xlsx -> docx`,
  and `pptx -> csv` are valid.
- **`html` / `xhtml` inputs are target-driven**: `html -> docx` goes through
  Writer, `html -> xlsx` through Calc, and `html -> pptx` through Impress.
- **`jpeg` is normalized to `jpg`** internally.

## Output model

`POST /v1/convert` and related endpoints do **not** return inline file content,
nor a server-local filesystem path. Instead they:

1. Allocate a job directory `storage/outputs/<uuid>/`.
2. Write the primary output there and return `url`, a fully-qualified HTTP
   download link served by `/v1/outputs/<job>/<file>`.
3. Persist companion assets (e.g. HTML images, split PDF parts) into the same
   directory and expose them as `assets[].url` download links.
4. A background janitor prunes directories older than the retention TTL.

Sample:

```json
{
  "format": "html",
  "url": "http://127.0.0.1:8000/v1/outputs/8f1c…/report.html",
  "content_type": "text/html; charset=utf-8",
  "assets": [
    { "name": "report_assets/image1.png",
      "content_type": "image/png",
      "url": "http://127.0.0.1:8000/v1/outputs/8f1c…/report_assets%2Fimage1.png" }
  ],
  "meta": { "source_format": "docx", "duration_ms": 2012 }
}
```

Every download link maps to a file rooted inside `storage.output_dir`; the
download endpoint enforces the same boundary. Set `http.public_url` to
override the URL host (recommended when running behind a reverse proxy);
without it the handler derives scheme/host from the incoming request.

## Request options

`POST /v1/convert` accepts multipart fields:

| Field | Required | Description |
| --- | --- | --- |
| `file` | yes | Source file |
| `target_format` | yes | Target extension (`pdf`, `docx`, `png`, …) |
| `source_format` | no | Override detected source format |
| `bundle_assets` | no | Return companion files in `assets` (default `true`) |
| `csv_options` | no | JSON options for CSV/TSV flows |
| `pdf_options` | no | JSON options for PDF flows |
| `image_options` | no | JSON options for raster output |
| `sheet` | no | JSON sheet selector for spreadsheets |

JSON option objects are parsed strictly (including unknown-field checks).
Invalid booleans, page ranges, CSV delimiter/quote values, and image modes are
returned as `INVALID_REQUEST`. For image targets, `image_options.width` and
`height` constrain the output while preserving its aspect ratio.

Examples:

```bash
# png -> pdf
curl -X POST http://127.0.0.1:8000/v1/convert \
  -F "file=@cover.png" -F "target_format=pdf"

# xlsx -> csv, split by sheet
curl -X POST http://127.0.0.1:8000/v1/convert \
  -F "file=@book.xlsx" -F "target_format=csv" \
  -F 'csv_options={"split_sheets":true}'

# xlsx <-> json
curl -X POST http://127.0.0.1:8000/v1/convert -F "file=@book.xlsx" -F "target_format=json"
curl -X POST http://127.0.0.1:8000/v1/convert -F "file=@book.json" -F "target_format=xlsx"
```

Errors are returned as:

```json
{ "code": "CONVERT_FAILED", "message": "...", "stderr": "..." }
```

Known codes: `INVALID_REQUEST`, `FILE_TOO_LARGE`, `UNSUPPORTED_FORMAT`,
`CONVERT_FAILED`, `TIMEOUT`, `QUEUE_FULL`, `INTERNAL`. HTTP statuses are
mapped accordingly.

## PDF utilities

```bash
# render pages 1 and 3 as PNG
curl -X POST http://127.0.0.1:8000/v1/pdf/pages \
  -F "file=@sample.pdf" -F "pages=1,3" -F "format=png"

# split by page ranges
curl -X POST http://127.0.0.1:8000/v1/pdf/split \
  -F "file=@sample.pdf" -F "ranges=1-3,5-7"

# merge multiple PDFs
curl -X POST http://127.0.0.1:8000/v1/pdf/merge \
  -F "files=@a.pdf" -F "files=@b.pdf"

# compress with Ghostscript
curl -X POST http://127.0.0.1:8000/v1/pdf/compress \
  -F "file=@sample.pdf" -F "quality=ebook"
```

- `/v1/pdf/pages` and `/v1/pdf/split` return `assets: [...]` plus a top-level
  `url` pointing at the first artifact.
- `/v1/pdf/merge` and `/v1/pdf/compress` return a single artifact object with
  a `url`.

## Artifact downloads

Clients simply `GET` the `url` (or any `assets[].url`) returned by the
conversion endpoint:

```bash
curl -OJ "http://127.0.0.1:8000/v1/outputs/2c7e…/document.pdf"
```

- Links stay valid until `storage.retention.ttl` expires, at which point the
  `RetentionJanitor` removes the job directory.
- The path is strictly constrained to `storage.output_dir`; traversal
  attempts are rejected.
- Responses include `Content-Disposition: attachment`.
- When `auth.token` is set, the download honours the same
  `X-Internal-Token` requirement. If you run goconv behind a reverse proxy,
  set `http.public_url` so the returned URLs resolve externally.

## Health, metrics, and logging

| Endpoint | Purpose |
| --- | --- |
| `GET /v1/healthz` | Returns `ok`; no external deps |
| `GET /v1/readyz` | Probes `soffice / pandoc / pdftoppm / pdftohtml / gs`; returns `503` if any is missing |
| `GET /v1/metrics` | Prometheus exposition |

Primary metrics (`goconv_http_*`):

| Metric | Type | Labels |
| --- | --- | --- |
| `goconv_http_requests_total` | Counter | `method`, `route`, `status` |
| `goconv_http_request_duration_seconds` | Histogram | `method`, `route` |
| `goconv_http_request_size_bytes` | Histogram | `method`, `route` |

Default Go runtime metrics (`go_*`, `process_*`) are also exported.

Logging middleware behaviour:

- Request and response bodies are sampled up to 4 KiB (with
  `...[truncated]` suffix).
- Bodies are only logged for textual `Content-Type`s (`text/*`,
  `application/json`, `application/xml`, `application/x-www-form-urlencoded`).
  Binary responses are skipped.
- `/v1/convert`, `/v1/thumbnail`, and `/v1/pdf/*` skip body logging by default
  (file upload / download endpoints).

## Auth & CORS

**Token auth**:

- Set `auth.token` (or `GOCONV_TOKEN`) to require `X-Internal-Token` on all
  non-health requests.
- Comparison uses `subtle.ConstantTimeCompare`.
- `/v1/healthz`, `/v1/readyz`, `/v1/metrics`, `/healthz`, `/readyz` always
  bypass auth.

**CORS** configuration:

```yaml
cors:
  allowed_origins: ["https://web.example.com"]
  allow_credentials: false
  allowed_methods: ["GET", "POST", "OPTIONS"]
  allowed_headers: ["Content-Type", "X-Internal-Token", "Authorization"]
```

- `allowed_origins: ["*"]` automatically disables credentials (per the CORS
  spec).
- Unlisted origins do not receive `Access-Control-Allow-Origin`.
- When `allowed_methods`/`allowed_headers` are empty, preflight values are
  echoed back from the incoming `Access-Control-Request-*` headers.

## Configuration reference

`config/local.yml` / `config/prod.yml`:

```yaml
http:
  host: 127.0.0.1
  port: 8000
  shutdown_timeout: 15s

cors:
  allowed_origins: ["*"]
  allow_credentials: false
  allowed_methods: []
  allowed_headers: []

runtime:
  mode: local                  # local | docker
  docker:
    bin: "docker"
    image: "goconv-tools:latest"
    extra_args: []

libreoffice:
  bin: ""
  max_concurrency: 4
  queue_mode: wait             # wait | reject
  queue_timeout: 30s
  exec_timeout: 120s
  tmp_dir: "./tmp"

pandoc:
  bin: ""
  exec_timeout: 60s

pdftools:
  pdftoppm_bin: ""
  pdftohtml_bin: ""
  ghostscript_bin: ""
  default_image_dpi: 150

limits:
  max_file_size: 104857600     # 100 MiB

features:
  enable_markdown: true
  enable_pdf_raster: true
  enable_pdf_manipulate: true
  enable_thumbnail: true

auth:
  token: ${GOCONV_TOKEN}

storage:
  output_dir: "./storage/outputs"
  retention:
    ttl: 24h                   # <= 0 disables the sweeper
    sweep_interval: 15m

log:
  log_level: debug
  mode: both                   # file | console | both
  encoding: console            # json | console
  log_file_name: "./storage/logs/server.log"
  max_backups: 30
  max_age: 7
  max_size: 1024
  compress: true
```

Startup validation enforces:

- `http.host` non-empty; `http.port` in `[1, 65535]`.
- `runtime.mode ∈ {"", local, docker}`; docker mode requires
  `runtime.docker.image` and `runtime.docker.bin`.
- `limits.max_file_size > 0`.
- In `env=prod`, an empty `auth.token` is a warning, not an error.

Validation failures cause the process to exit non-zero with every issue
logged.

### Runtime modes

- `runtime.mode=local`: goconv invokes host binaries directly.
- `runtime.mode=docker`: goconv itself runs on the host, but each tool
  invocation is wrapped in `docker run` using the configured image;
  `libreoffice.tmp_dir` must be writable and is mounted into the container.

### Resource controls

- `libreoffice.max_concurrency`: parallel soffice jobs.
- `libreoffice.queue_mode=wait`: queue when saturated; `reject` fails fast
  with `503 QUEUE_FULL`.
- `libreoffice.queue_timeout`: max time to wait for a free slot.
- `libreoffice.exec_timeout` / `pandoc.exec_timeout`: per-call timeouts.

### Retention

`storage.retention` drives the background `RetentionJanitor`:

- `ttl`: directories older than this are removed. `0` falls back to 24h;
  negative disables the sweeper.
- `sweep_interval`: how often to scan (default 15m).

The first sweep runs immediately after startup; subsequent sweeps follow the
interval.

## Docker deployment

Docker is the **recommended deployment**. Images are layered:

1. **`goconv-tools`**: LibreOffice, Pandoc, Poppler, Ghostscript, CJK fonts —
   large but stable.
2. **`goconv`**: application image `FROM goconv-tools` — ships only the Go
   binary and config, so rebuilds are fast.

### docker-compose (recommended)

A `docker-compose.yml` ships with the repository:

```bash
make up         # = make docker-local + docker compose up -d
make logs       # follow logs
make down       # stop & clean up
```

Supported environment variables:

- `GOCONV_TOKEN`: enables auth; clients must send `X-Internal-Token`.
- `GOCONV_PORT`: host port (default `8000`).
- `TZ`: container time zone (default `Asia/Shanghai`).

### Plain docker run

```bash
make docker-local
docker run --rm -d --name goconv \
  -p 8000:8000 \
  -e GOCONV_TOKEN=change-me \
  -v $(pwd)/storage:/app/storage \
  goconv:latest
```

### "Containerised goconv" vs `runtime.mode`

Two orthogonal decisions exist: *where goconv runs* and *how it invokes the
conversion tools*. The only supported combinations are:

| Scenario | goconv lives in | `runtime.mode` | Notes |
| --- | --- | --- | --- |
| **Production (recommended)** | `goconv:latest` container | `local` | The tools are already inside the image, so `local` just execs them |
| **Development** | host binary `./bin/server` | `docker` | Go code iterates on the host; each tool call runs via `docker run goconv-tools` |

That's it — there is no supported "install LibreOffice / Pandoc on the host"
path. `config/prod.yml` uses `runtime.mode: local` because it ships in the
container alongside the tools; `config/local.yml` uses `runtime.mode: docker`
because you're running the Go binary on the host and want the tool versions
that CI uses.

## Go SDK

The repository ships with a Go client at `pkg/goconv`:

```go
client := goconv.New(
    "http://127.0.0.1:8000",
    goconv.WithToken("secret"),
    goconv.WithTimeout(90*time.Second),
    goconv.WithRetries(2),
    goconv.WithRetryBackoff(300*time.Millisecond),
    goconv.WithLocalFallback(true), // optional local soffice fallback
)

file := goconv.File("report.docx", docxBytes)
result, err := client.Convert(ctx, goconv.NewConvertRequest(file, "pdf"))
if err != nil {
    panic(err)
}
fmt.Println(result.URL) // download URL served by /v1/outputs/<job>/<file>
body, _ := client.DownloadResult(ctx, result)
_ = body
```

Interface surface:

| Method | Description |
| --- | --- |
| `Convert(ctx, ConvertRequest) (*ConvertResult, error)` | General conversion |
| `Thumbnail(ctx, ThumbnailRequest) (*ConvertResult, error)` | First-page thumbnail |
| `PDFPages(ctx, PDFPagesRequest) ([]Asset, error)` | Render PDF pages |
| `PDFSplit(ctx, PDFSplitRequest) ([]Asset, error)` | Split PDF |
| `PDFMerge(ctx, PDFMergeRequest) (*Asset, error)` | Merge PDFs |
| `PDFCompress(ctx, PDFCompressRequest) (*Asset, error)` | Compress PDF |
| `Formats(ctx) (*FormatsInfo, error)` | Supported matrix |
| `HealthCheck(ctx) error` | Calls `/v1/healthz` |

Ergonomic helpers:

- `New(...)` returns the concrete `*goconv.HTTPClient`.
- `File(...)` / `FileFromPath(...)` build reusable `NamedFile` inputs.
- `NewConvertRequest(...)`, `NewThumbnailRequest(...)`, `NewPDFPagesRequest(...)`,
  `NewPDFMergeRequest(...)`, and `NewPDFCompressRequest(...)` provide compact
  builder-style request construction.
- `Download(...)`, `DownloadResult(...)`, and `DownloadAsset(...)` reuse the
  client's token and HTTP stack for artifact fetches.
- `FormatsInfo.TargetsFor(source)` and `FormatsInfo.Supports(source, target)`
  make SDK-side validation straightforward.

Options:

| Option | Description |
| --- | --- |
| `WithToken(string)` | Sets `X-Internal-Token` |
| `WithHTTPClient(*http.Client)` | Override the underlying client |
| `WithTimeout(time.Duration)` | Override the default timeout (150s) |
| `WithRetries(int)` | Retries for transient network errors (default 1) |
| `WithRetryBackoff(time.Duration)` | Delay between retries (default 200ms) |
| `WithLocalFallback(bool)` | Falls back to local soffice when remote is down |

Retry logic covers idempotent failures (connection reset, context deadline
exceeded, etc.) and rebuilds the multipart body on each attempt so retries
never send an empty payload.

## Project layout

```text
cmd/server/                 entrypoint, config validation, wire
internal/
  handler/                  HTTP handlers (convert / thumbnail / pdf / outputs / health / formats)
  router/                   route wiring
  server/                   Gin server assembly
  service/                  conversion engines and orchestration
  middleware/               CORS / auth / logging / metrics
api/v1/                     public data shapes (requests, responses, error codes)
pkg/
  app/                      process lifecycle
  config/                   viper wrapper
  goconv/                   Go SDK
  log/                      zap wrapper
  server/http/              HTTP server wrapper
config/                     local.yml / prod.yml
docs/                       swagger.json / swagger.yaml generated by swag
testdata/                   open test fixtures
storage/                    runtime outputs and logs (git-ignored)
```

## Development

Common Make targets:

| Target | Purpose |
| --- | --- |
| `make init` | Install wire / swag / staticcheck |
| `make build` | Build `./bin/server` |
| `make run` | `go run ./cmd/server` |
| `make test` | `go test -race -cover ./...` |
| `make lint` | `go vet` + `staticcheck` |
| `make fmt` | `gofmt -s -w .` |
| `make tidy` | `go mod tidy` |
| `make swag` | Regenerate Swagger |
| `make docker` / `make docker-tools` / `make docker-local` | Build images |
| `make docker-run` | Run the container |
| `make clean` | Remove `bin/`, coverage, `storage/outputs/*` |

Tests that would otherwise require native binaries use mock command runners or
fake binaries, so the full suite runs in CI without LibreOffice/Pandoc/etc.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| `/v1/readyz` returns `503` | With `runtime.mode=local` (container deploy): the `goconv:latest` image is stale — rebuild `goconv-tools`; with `runtime.mode=docker` (host dev): verify `docker run goconv-tools:latest soffice --version` works |
| Conversion hangs | Input size, engine `exec_timeout`, stray `soffice.bin` processes |
| `CONVERT_FAILED` mentions profile/temp | Verify `libreoffice.tmp_dir` is writable |
| Garbled CJK output | Install Noto CJK or another CJK font |
| `413 FILE_TOO_LARGE` | Raise `limits.max_file_size` |
| `503 QUEUE_FULL` | Increase `libreoffice.max_concurrency` or set `queue_mode=wait` |
| CORS blocked in browser | Add the front-end origin to `cors.allowed_origins` |
| `/v1/outputs/...` returns `404` | Confirm the `path` came from this instance and wasn't pruned by retention |

## Contributing

Issues and PRs are welcome:

- Any new conversion path should update `GET /v1/formats`, add tests, and
  refresh the README examples.
- External API changes (request/response shapes, paths, auth) should keep
  `docs/swagger.json` and the SDK in sync.
- Run `make fmt && make lint && make test` before submitting.

## License

MIT. See [LICENSE](./LICENSE).
