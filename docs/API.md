# goconv HTTP API

Base URL: `http(s)://<host>:<port>` — business endpoints are under `/v1`.

- Auth: `X-Internal-Token: <auth.token>` header is required when `auth.token`
  is configured. `/v1/healthz`, `/v1/readyz`, `/v1/metrics` are always exempt.
- Content type: all mutating endpoints accept `multipart/form-data`; responses
  are `application/json` unless noted otherwise.
- Errors: every non-2xx response has the shape
  `{ "code": "...", "message": "...", "stderr": "..." }`. `code` is one of
  `INVALID_REQUEST`, `FILE_TOO_LARGE`, `UNSUPPORTED_FORMAT`, `CONVERT_FAILED`,
  `TIMEOUT`, `QUEUE_FULL`, `UNAUTHORIZED`, `INTERNAL`.

Swagger UI is auto-generated under `/swagger/index.html`. The authoritative
machine-readable spec lives in `docs/swagger.json`.

---

## `GET /v1/healthz`

Liveness probe. Always returns:

```json
{ "status": "ok" }
```

## `GET /v1/readyz`

Readiness probe. Probes each tool binary (via `runtime.mode`):

```json
{
  "status": "ready",
  "checks": {
    "soffice":   "ok (local)",
    "pandoc":    "ok (local)",
    "pdftoppm":  "ok (local)",
    "pdftohtml": "ok (local)",
    "gs":        "ok (local)"
  }
}
```

Any failing probe flips `status` to `not ready` and returns HTTP `503`.

## `GET /v1/formats`

Returns the supported source → target matrix the service actually dispatches
on. The response is stable JSON used by both the SDK and the README examples.

Example response:

```json
{
  "categories": [
    {
      "name": "writer",
      "sources": ["doc", "docx", "odt", "rtf", "txt", "html", "xhtml", "md", "epub"],
      "targets": ["doc", "docx", "odt", "rtf", "txt", "html", "xhtml", "md", "pdf", "epub", "png", "jpg", "xls", "xlsx", "xlsm", "ods", "csv", "tsv", "ppt", "pptx", "odp"]
    }
  ],
  "formats": [
    {
      "source": "md",
      "category": "writer",
      "targets": ["docx", "odt", "rtf", "txt", "html", "pdf", "epub"]
    },
    {
      "source": "json",
      "category": "calc",
      "targets": ["xls", "xlsx", "xlsm", "ods", "csv", "tsv", "html", "pdf", "png", "jpg"]
    }
  ]
}
```

How to read it:

- Use **`formats[]` for exact validation**. Each entry is one source format and
  its real target list.
- Treat **`categories[]` as a coarse grouping / union view**, not as a strict
  cartesian product of `sources[] x targets[]`.
- **Writer, Calc, and Impress are mutually reachable for most office inputs**
  via an internal HTML bridge. That means cross-office conversions such as
  `docx -> xlsx`, `xlsx -> docx`, and `pptx -> csv` are supported.
- **Markdown (`md`) and tabular JSON (`json`) are special cases** and therefore
  appear with narrower target lists in `formats[]`.
- **Draw/image formats are not bridged into office families**. `png`, `jpg`,
  `jpeg`, `svg`, and `odg` stay within draw/image/pdf/html targets.
- **PDF input only converts to `png`, `jpg`, or `html`** in
  `/v1/convert`; use the dedicated `/v1/pdf/*` endpoints for split, merge,
  compression, and page rendering workflows.

## `GET /v1/metrics`

Prometheus text exposition. Emits:

- `goconv_http_requests_total{method, route, status}`
- `goconv_http_request_duration_seconds_bucket{method, route}`
- `goconv_http_request_size_bytes_bucket{method, route}`
- Standard `go_*` / `process_*` runtime metrics.

`route` always uses the Gin route template (e.g. `/v1/convert`), keeping
cardinality bounded.

## `POST /v1/convert`

General-purpose conversion.

Form fields:

| Field | Type | Required | Notes |
| --- | --- | --- | --- |
| `file` | file | yes | Source document |
| `target_format` | string | yes | e.g. `pdf`, `docx`, `png` |
| `source_format` | string | no | Override detected extension |
| `bundle_assets` | bool | no | Default `true` for HTML/XHTML |
| `csv_options` | JSON | no | See `api/v1.CSVOptions` |
| `pdf_options` | JSON | no | See `api/v1.PDFOptions` |
| `image_options` | JSON | no | See `api/v1.ImageOptions` |
| `sheet` | JSON | no | See `api/v1.SheetSelector` |

Option payloads are decoded strictly: malformed JSON, unknown fields, an
invalid boolean, multi-character CSV delimiter/quote values, conflicting sheet
name/index selectors, and invalid image page modes are rejected as
`INVALID_REQUEST` instead of being ignored. `image_options.width` and
`image_options.height` are maximum output bounds and preserve aspect ratio;
`image_options.format`, when present, must match the image `target_format`.
Page selections use `1,3,5-7` syntax, reject malformed tokens, de-duplicate
pages, and are capped at 1,000 pages per request.

Response:

```json
{
  "format": "pdf",
  "url": "http://127.0.0.1:8000/v1/outputs/<job>/<name>.pdf",
  "content_type": "application/pdf",
  "assets": [],
  "meta": {
    "source_format": "docx",
    "quality": "lossless",
    "duration_ms": 1382
  }
}
```

`url` is a ready-to-`GET` HTTP download link backed by
`GET /v1/outputs/:job/:file`. When `http.public_url` is configured, it is
used verbatim as the base; otherwise the server rebuilds it from the
incoming request (taking `X-Forwarded-Proto` / `X-Forwarded-Host` into
account).

When the pipeline produces companion files (e.g. HTML image assets, split
PDFs, per-sheet exports) they appear in `assets[]` as
`{name, content_type, url}`.

## `POST /v1/thumbnail`

Generates a first-page thumbnail.

Form fields:

| Field | Required | Notes |
| --- | --- | --- |
| `file` | yes | Source document or PDF |
| `width` | no | Pixel width (default implementation picks a sensible size) |
| `height` | no | Pixel height |
| `format` | no | `png` (default) or `jpg` |

Response follows the same `ConvertResult` shape; `format` will be the image
type.

## `POST /v1/pdf/pages`

Render specific PDF pages to images.

| Field | Required | Notes |
| --- | --- | --- |
| `file` | yes | Source PDF |
| `pages` | yes | Comma-separated page list, e.g. `1,3,5-7` |
| `format` | no | `png` / `jpg` |
| `dpi` | no | Default `pdftools.default_image_dpi` |

Returns `{ "url": "http://.../v1/outputs/<job>/<first-file>", "assets": [{name, content_type, url}, ...] }`.

## `POST /v1/pdf/split`

Splits a PDF by page ranges.

| Field | Required | Notes |
| --- | --- | --- |
| `file` | yes | Source PDF |
| `ranges` | yes | Comma-separated, e.g. `1-3,5,7-10` |

Returns `{ "assets": [...] }`.

## `POST /v1/pdf/merge`

Merges multiple PDFs into one.

| Field | Required | Notes |
| --- | --- | --- |
| `files` | yes | Multiple `files` entries preserved in order |

Returns `{ "format": "pdf", "content_type": "application/pdf", "url": "http://.../v1/outputs/<job>/merged.pdf" }`.

## `POST /v1/pdf/compress`

Compresses a PDF via Ghostscript.

| Field | Required | Notes |
| --- | --- | --- |
| `file` | yes | Source PDF |
| `quality` | no | `screen` / `ebook` / `printer` / `prepress` |

Returns a single asset.

## Artifact downloads

Business endpoints embed a fully-qualified `url` in their JSON response (and
`assets[].url` when multiple files are produced). Clients just `GET` that URL
to download — there is no separate download API to call or path to build by
hand.

```bash
curl -OJ "http://127.0.0.1:8000/v1/outputs/2c7e…/document.pdf" \
     -H "X-Internal-Token: secret"
```

Under the hood the URL is served by the internal
`GET /v1/outputs/:job/:file` route, which is strictly sandboxed to
`storage.output_dir`:

- `:job` is the per-request directory name created during conversion; `:file`
  is the artifact filename. `..` and path separators are rejected.
- Responses carry `Content-Disposition: attachment`.
- Paths that escape `storage.output_dir` return `400 INVALID_REQUEST`;
  unknown artifacts return `404`.
- When `auth.token` is configured, the same `X-Internal-Token` header is
  required for downloads.
