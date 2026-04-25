# Configuration reference

`goconv` uses [Viper](https://github.com/spf13/viper). The `-conf` flag picks
a YAML file (default `config/local.yml`). Every key can also be overridden
with an environment variable — e.g. `auth.token` ↔ `GOCONV_TOKEN` via the
already-wired `${…}` interpolation in `config/prod.yml`.

The tables below list every key the service reads, the default value, and
what it controls.

---

## `http`

| Key | Default | Notes |
| --- | --- | --- |
| `http.host` | `127.0.0.1` | Bind address |
| `http.port` | `8000` | Listen port |
| `http.shutdown_timeout` | `15s` | Upper bound on graceful shutdown |

## `cors`

| Key | Default | Notes |
| --- | --- | --- |
| `cors.allowed_origins` | `["*"]` (local), `[]` (prod) | Explicit list or `*` |
| `cors.allow_credentials` | `false` | Ignored when `allowed_origins=[*]` |
| `cors.allowed_methods` | `[]` | When empty, preflight values are echoed back |
| `cors.allowed_headers` | `[]` | Same echo behaviour |

## `auth`

| Key | Default | Notes |
| --- | --- | --- |
| `auth.token` | `""` | When non-empty, every non-health call needs `X-Internal-Token` |

Comparison uses `subtle.ConstantTimeCompare`. An empty token disables the
middleware entirely.

## `runtime`

`runtime.mode` picks how external tools are invoked. Only these two
deployments are officially supported:

| Deployment | Recommended `runtime.mode` |
| --- | --- |
| goconv runs inside the `goconv:latest` container (prod) | `local` (tools are in the same image) |
| goconv runs as a host binary during development | `docker` (each tool call goes via `docker run goconv-tools`) |

Installing LibreOffice / Pandoc / Poppler / Ghostscript on the host to use
`runtime.mode=local` outside a container is intentionally not supported.

| Key | Default | Notes |
| --- | --- | --- |
| `runtime.mode` | `local` | `local` or `docker` |
| `runtime.docker.bin` | `docker` | Host docker binary (needed for `mode=docker`) |
| `runtime.docker.image` | — | Required when `mode=docker` |
| `runtime.docker.extra_args` | `[]` | Extra args forwarded to `docker run` |

## `libreoffice`

| Key | Default | Notes |
| --- | --- | --- |
| `libreoffice.bin` | `soffice` | Override the binary name used inside the container / `runtime.mode=docker` image |
| `libreoffice.max_concurrency` | `4` | Parallel soffice workers |
| `libreoffice.queue_mode` | `wait` | `wait` queues; `reject` returns `503 QUEUE_FULL` |
| `libreoffice.queue_timeout` | `30s` | Max wait in `wait` mode |
| `libreoffice.exec_timeout` | `120s` | Per-call timeout |
| `libreoffice.tmp_dir` | `./tmp` | Scratch / profile directory (must be writable) |

## `pandoc`

| Key | Default | Notes |
| --- | --- | --- |
| `pandoc.bin` | auto-discovered | Override path |
| `pandoc.exec_timeout` | `60s` | Per-call timeout |

## `pdftools`

| Key | Default | Notes |
| --- | --- | --- |
| `pdftools.pdftoppm_bin` | auto-discovered | |
| `pdftools.pdftohtml_bin` | auto-discovered | |
| `pdftools.ghostscript_bin` | auto-discovered | `gs` |
| `pdftools.default_image_dpi` | `150` | Default DPI for page rendering |

## `limits`

| Key | Default | Notes |
| --- | --- | --- |
| `limits.max_file_size` | `104857600` (100 MiB) | Upload ceiling; violators get `413 FILE_TOO_LARGE` |

## `features`

Feature flags that gate endpoints / dispatch paths:

| Key | Default |
| --- | --- |
| `features.enable_markdown` | `true` |
| `features.enable_pdf_raster` | `true` |
| `features.enable_pdf_manipulate` | `true` |
| `features.enable_thumbnail` | `true` |

## `storage`

| Key | Default | Notes |
| --- | --- | --- |
| `storage.output_dir` | `./storage/outputs` | Root for all conversion artifacts |
| `storage.retention.ttl` | `24h` | `<= 0` disables the janitor |
| `storage.retention.sweep_interval` | `15m` | How often the janitor runs |

The janitor removes any top-level directory whose `mtime` is older than
`ttl`. The first sweep runs immediately at startup.

## `log`

| Key | Default | Notes |
| --- | --- | --- |
| `log.log_level` | `debug` | `debug`/`info`/`warn`/`error` |
| `log.mode` | `both` | `file`, `console`, or `both` |
| `log.encoding` | `console` | `json` or `console` |
| `log.log_file_name` | `./storage/logs/server.log` | |
| `log.max_backups` | `30` | |
| `log.max_age` | `7` | Days |
| `log.max_size` | `1024` | MB per file |
| `log.compress` | `true` | gzip rotated files |

## Startup validation

On boot, goconv rejects obviously broken config:

- `http.host` must not be empty.
- `http.port` must be `1 <= port <= 65535`.
- `runtime.mode` must be empty, `local`, or `docker`. Docker mode additionally
  requires `runtime.docker.image` and `runtime.docker.bin`.
- `limits.max_file_size` must be `> 0`.
- When `env=prod`, an empty `auth.token` emits a warning (but is allowed).

Validation failures exit the process with status `1` after logging every
problem.
