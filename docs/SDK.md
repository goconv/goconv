# Go SDK (`pkg/goconv`)

A thin HTTP client for the goconv service with optional local fallback.

## Install

```bash
go get github.com/goconv/goconv/pkg/goconv
```

```go
import "github.com/goconv/goconv/pkg/goconv"
```

## Creating a client

```go
client := goconv.New(
    "http://127.0.0.1:8000",
    goconv.WithToken(os.Getenv("GOCONV_TOKEN")),
    goconv.WithTimeout(90*time.Second),
    goconv.WithRetries(2),
    goconv.WithRetryBackoff(300*time.Millisecond),
    goconv.WithLocalFallback(true),
)
```

`New(...)` returns `*goconv.HTTPClient`, which includes download helpers such as
`Download`, `DownloadResult`, and `DownloadAsset`.

### Options

| Option | Default | Purpose |
| --- | --- | --- |
| `WithToken(string)` | `""` | Sets `X-Internal-Token` |
| `WithHTTPClient(*http.Client)` | — | Override the underlying `http.Client` |
| `WithTimeout(time.Duration)` | `150s` | Request timeout applied to the shared client |
| `WithRetries(int)` | `1` | Additional attempts after a transient network error |
| `WithRetryBackoff(time.Duration)` | `200ms` | Sleep between retries |
| `WithLocalFallback(bool)` | `false` | Falls back to local `soffice` when the remote is unreachable |

Retries only apply to transient connection failures (connection reset,
`context deadline exceeded`, etc.). The SDK rebuilds each multipart body on
retry so requests never send an empty payload.

## HTTP client methods

```go
type HTTPClient struct { /* ... */ }

func (c *HTTPClient) Convert(ctx context.Context, req ConvertRequest) (*ConvertResult, error)
func (c *HTTPClient) Thumbnail(ctx context.Context, req ThumbnailRequest) (*ConvertResult, error)
func (c *HTTPClient) PDFPages(ctx context.Context, req PDFPagesRequest) ([]Asset, error)
func (c *HTTPClient) PDFSplit(ctx context.Context, req PDFSplitRequest) ([]Asset, error)
func (c *HTTPClient) PDFMerge(ctx context.Context, req PDFMergeRequest) (*Asset, error)
func (c *HTTPClient) PDFCompress(ctx context.Context, req PDFCompressRequest) (*Asset, error)
func (c *HTTPClient) Formats(ctx context.Context) (*FormatsInfo, error)
func (c *HTTPClient) HealthCheck(ctx context.Context) error
func (c *HTTPClient) Download(ctx context.Context, url string) ([]byte, error)
func (c *HTTPClient) DownloadResult(ctx context.Context, result *ConvertResult) ([]byte, error)
func (c *HTTPClient) DownloadAsset(ctx context.Context, asset Asset) ([]byte, error)
```

## Data shapes

`ConvertResult` and `Asset` carry **download URLs**, not bytes:

```go
type ConvertResult struct {
    Format      string  `json:"format"`
    URL         string  `json:"url,omitempty"`
    ContentType string  `json:"content_type"`
    Assets      []Asset `json:"assets,omitempty"`
    Meta        Meta    `json:"meta"`
}

type Asset struct {
    Name        string `json:"name"`
    ContentType string `json:"content_type"`
    URL         string `json:"url,omitempty"`
}
```

Each `URL` points at the goconv instance's `/v1/outputs/<job>/<file>`
endpoint, so clients can `GET` it directly. The token set with
`WithToken(...)` is reused for those downloads as well.

When `WithLocalFallback(true)` is active and the remote service is
unreachable, the fallback converter emits a `file://` URL pointing at the
local soffice output so callers can tell the two sources apart.

## Conversion example

```go
file, err := goconv.FileFromPath("report.docx")
if err != nil { panic(err) }

req := goconv.NewConvertRequest(file, "pdf").
    WithBundleAssets(true).
    WithPDFOptions(goconv.PDFOptions{Quality: "ebook"})

res, err := client.Convert(ctx, req)
if err != nil {
    // Inspect structured errors:
    var apiErr *goconv.ErrorResponse
    if errors.As(err, &apiErr) {
        fmt.Println(apiErr.Code, apiErr.Message)
    }
    return err
}
fmt.Println("download URL:", res.URL)

// Fetch the bytes if needed:
body, _ := client.DownloadResult(ctx, res)
_ = body
```

## PDF operations

```go
pdf := goconv.File("book.pdf", pdfBytes)

pages, err := client.PDFPages(ctx, goconv.NewPDFPagesRequest(pdf, "1,3,5-7").WithFormat("png"))

merged, err := client.PDFMerge(ctx, goconv.NewPDFMergeRequest(
    goconv.File("a.pdf", a),
    goconv.File("b.pdf", b),
))
if err != nil { panic(err) }
fmt.Println(merged.URL)
```

The request builders are thin convenience layers over the exported structs, so
you can still instantiate the structs directly when that reads better.

## Ergonomic helpers

The SDK includes small builder-style helpers that keep call sites compact while
remaining plain Go structs underneath:

- `File(name, data)` / `FileFromPath(path)` build reusable `NamedFile` inputs
- `NewConvertRequest(...).WithSourceFormat(...).WithSheetName(...)`
- `NewThumbnailRequest(...).WithFormat(...).WithSize(...)`
- `NewPDFPagesRequest(...).WithFormat(...).WithDPI(...)`
- `NewPDFMergeRequest(...).WithOrder(...)`
- `NewPDFCompressRequest(...).WithQuality(...)`

For dynamic UIs and validation, `FormatsInfo` also exposes:

- `TargetsFor(source string) []string`
- `Supports(source, target string) bool`

## Local fallback

`WithLocalFallback(true)` installs a best-effort path that invokes `soffice`
locally when the HTTP service is unreachable (connection refused, DNS
failure, …). It only covers basic `soffice --convert-to` targets and never
kicks in for errors returned by a reachable server.

Disable it (the default) for pipelines where silently diverging behaviour
between remote and local conversions would be worse than a hard failure.

## Health check

```go
if err := client.HealthCheck(ctx); err != nil {
    return fmt.Errorf("goconv not healthy: %w", err)
}
```

`HealthCheck` calls `/v1/healthz`, which never requires auth and has no
external dependencies.
