# Architecture

This document explains how goconv is put together and why.

---

## Goals

- Keep a **single HTTP surface** so clients don't have to know which binary
  executes a given conversion.
- Return **durable file paths** rather than in-memory base64, so large
  conversions stay streaming and predictable.
- Make it easy to swap the execution strategy (host-native vs docker) and
  the conversion engine per format.
- Make the service **production-boring**: graceful shutdown, metrics, auth,
  retention, and no panics in happy paths.

## Layered view

```
cmd/server/          -> process entrypoint + config validation + wire
internal/server      -> Gin engine, middleware wiring, route registration
internal/router      -> thin /v1/* route definitions
internal/handler     -> HTTP-facing handlers (parsing, error translation)
internal/service     -> conversion engines, orchestration, retention
internal/middleware  -> CORS, auth, metrics, structured logging
pkg/server/http      -> reusable HTTP server wrapper (lifecycle, shutdown)
pkg/app              -> multi-server app runner (signals, graceful stop)
pkg/goconv           -> Go SDK (external clients)
api/v1               -> request/response DTOs and error codes
```

## Request lifecycle

```
client ─(multipart upload)─> Gin
  |  middleware chain:
  |    CORS → Metrics → TokenAuth → Logging
  v
handler.Convert
  • parses multipart directly from spooled tmp file
  • enforces limits.max_file_size
  • newJobDir(cfg) → "/.../storage/outputs/<uuid>"
  v
service.ConverterService.Convert(ctx, data, name, req, jobDir)
  • picks the sub-converter by (source, target)
  • delegates to writer / calc / impress / draw / pdf / pandoc
  • sub-converters write results into jobDir via service/stage.go helpers
  • returns *v1.ConvertResult{Path, Assets[], Meta}
  v
handler encodes v1.NewConvertResponse(result) as JSON
```

Everything under `service/` accepts a `outDir` parameter so the file lives
on disk at the earliest possible moment. There is no intermediate base64
encoding anywhere in the pipeline.

## Conversion engines

| Package | Binary | Used for |
| --- | --- | --- |
| `service/writer.go` | LibreOffice | Word-processor docs (docx/odt/...) |
| `service/calc.go` | LibreOffice | Spreadsheet dispatch |
| `service/impress.go` | LibreOffice | Slides |
| `service/draw.go` | LibreOffice | Drawings / vector → raster |
| `service/pandoc.go` | Pandoc | Markdown flows, html↔md, md→pdf chains |
| `service/pdf_render.go` | Poppler / Ghostscript | PDF → image, PDF → HTML |
| `service/pdf_manip.go` | Ghostscript | PDF merge / split / compress |
| `service/tabular_json.go` | native Go | JSON ↔ csv/tsv/xlsx (no external tool) |
| `service/thumbnail_resize.go` | LibreOffice + PDF tools | Fast first-page thumb |

Converter selection is deterministic and driven by the source + target
extensions. The matrix is surfaced by `GET /v1/formats` so clients can
validate inputs without guessing.

`service/category.go` owns the canonical format registry. Request validation,
dispatch strategy (direct or HTML bridge), category summaries, and the exact
`GET /v1/formats` response are all derived from that registry. This prevents
the API capability list and converter routing from drifting independently.

## File staging (`service/stage.go`)

A small set of helpers is used everywhere to keep output handling consistent:

- `ensureDir(path)` — idempotent `MkdirAll` with restrictive perms.
- `promoteFile(src, dst)` — `os.Rename`, falling back to copy when crossing
  filesystems (needed when `tmp_dir` and `output_dir` are on different
  volumes).
- `writeBytes(dir, name, data)` — writes a file atomically into `dir`.
- `uniquePath(dir, name)` — resolves collisions by appending `-1`, `-2` …
- `sanitizeOutputName(s)` — keeps Unicode letters/digits, collapses other
  runes to `-`, so filenames stay safe on any filesystem.
- `mustRemoveAll(dir)` — cleanup hook for temp directories.

## Concurrency

LibreOffice is the real bottleneck. A semaphore (`chan struct{}`) bounded by
`libreoffice.max_concurrency` serializes `soffice` invocations. When the
queue is saturated:

- `queue_mode=wait` blocks up to `queue_timeout`, then returns `503 QUEUE_FULL`.
- `queue_mode=reject` fails immediately with `503 QUEUE_FULL`.

Each soffice call uses an **isolated profile directory** under
`libreoffice.tmp_dir`, so concurrent jobs don't fight over profile locks.

## Error model

`service.ConvertError{Code, Msg, Stderr}` is mapped to HTTP:

| Code | Status |
| --- | --- |
| `INVALID_REQUEST` | 400 |
| `UNAUTHORIZED` | 401 |
| `UNSUPPORTED_FORMAT` | 415 |
| `FILE_TOO_LARGE` | 413 |
| `QUEUE_FULL` | 503 |
| `TIMEOUT` | 504 |
| `CONVERT_FAILED` | 500 |
| `INTERNAL` | 500 |

Handlers never `panic` on expected failures; anything unexpected flows into
the Gin recovery middleware and emits `INTERNAL`.

## Background work

`internal/service/retention.go` implements the `pkg/server.Server` interface,
so it is started and stopped alongside the HTTP server inside
`pkg/app/app.go`:

1. On `Start`, kick off the sweep loop.
2. On signal / shutdown, cancel the loop and wait for it to exit.
3. The loop runs one sweep immediately, then ticks on the configured
   interval.

No external scheduler is required.

## Observability

- **Metrics**: Prometheus middleware records request counts, latency
  histograms, and request sizes tagged by route template + method.
- **Logs**: zap-backed structured logger; every request is tagged with a
  `trace` UUID. Bodies are truncated to 4 KiB and only emitted for textual
  content types.
- **Health**: `healthz` is independent from external tools; `readyz` probes
  every binary using whatever runtime mode is configured.

## Why no base64 anymore

Early iterations bounced conversion results through base64 JSON payloads.
That made the API deceptively easy to use but collapsed under real load:

- Doubled memory usage on both server and client.
- Turned every conversion into an `io.ReadAll` hazard.
- Made it impossible to stream large files back through middleware.

The current design keeps binary data on disk from start to finish. The SDK,
the download endpoint, and the janitor work together so that clients can
still consume results over HTTP when they need to, while the common path
stays allocation-light.
