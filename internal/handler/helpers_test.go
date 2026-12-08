package handler

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/goconv/goconv/internal/service"
	"github.com/goconv/goconv/pkg/config"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// outputFileForURL resolves a download URL returned by the handlers back to
// an absolute path on disk so tests can inspect the generated file.
func outputFileForURL(t *testing.T, cfg *viper.Viper, downloadURL string) string {
	t.Helper()

	if downloadURL == "" {
		t.Fatalf("download URL is empty")
	}
	parsed, err := url.Parse(downloadURL)
	if err != nil {
		t.Fatalf("parse URL %q: %v", downloadURL, err)
	}
	rel := strings.TrimPrefix(parsed.Path, "/v1/outputs/")
	if rel == parsed.Path {
		t.Fatalf("url %q does not point at /v1/outputs/", downloadURL)
	}
	parts := strings.SplitN(rel, "/", 2)
	if len(parts) != 2 {
		t.Fatalf("url %q missing job/file segments", downloadURL)
	}
	job, err := url.PathUnescape(parts[0])
	if err != nil {
		t.Fatalf("unescape job: %v", err)
	}
	file, err := url.PathUnescape(parts[1])
	if err != nil {
		t.Fatalf("unescape file: %v", err)
	}
	root, err := filepath.Abs(cfg.GetString("storage.output_dir"))
	if err != nil {
		t.Fatalf("resolve output dir: %v", err)
	}
	return filepath.Join(root, job, file)
}

func writeExecutable(t *testing.T, dir, name, content string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatalf("write executable %s: %v", name, err)
	}
	return path
}

func newTestConverter(t *testing.T) (*service.ConverterService, *viper.Viper) {
	t.Helper()

	tmpDir := t.TempDir()
	sofficeBin := writeExecutable(t, tmpDir, "soffice", `#!/bin/sh
outdir=""
filter=""
input=""
while [ $# -gt 0 ]; do
  case "$1" in
    --outdir) outdir="$2"; shift 2 ;;
    --convert-to) filter="$2"; shift 2 ;;
    *) input="$1"; shift ;;
  esac
done
base=$(basename "$input")
stem=${base%.*}
ext=${filter%%:*}
[ -n "$ext" ] || ext="$filter"
if [ "$ext" = "csv" ]; then
  printf 'a,b\n1,2\n' > "$outdir/$stem.csv"
else
  printf 'converted-%s' "$ext" > "$outdir/$stem.$ext"
fi
`)
	pdftoppmBin := writeExecutable(t, tmpDir, "pdftoppm", `#!/bin/sh
format="png"
last=""
for arg in "$@"; do
  case "$arg" in
    -jpeg) format="jpg" ;;
    -png) format="png" ;;
  esac
  last="$arg"
done
printf 'rendered-page' > "${last}-01.${format}"
`)
	pdftohtmlBin := writeExecutable(t, tmpDir, "pdftohtml", `#!/bin/sh
out=""
for last; do :; done
out="$last"
printf '<html>converted</html>' > "$out"
`)
	gsBin := writeExecutable(t, tmpDir, "gs", `#!/bin/sh
out=""
for arg in "$@"; do
  case "$arg" in
    -dNODISPLAY) printf '3\n'; exit 0 ;;
    -sOutputFile=*) out="${arg#-sOutputFile=}" ;;
  esac
done
printf 'gs-output' > "$out"
`)

	cfg := config.DefaultConfig()
	cfg.Set("libreoffice.bin", sofficeBin)
	cfg.Set("libreoffice.tmp_dir", tmpDir)
	cfg.Set("libreoffice.exec_timeout", 5*time.Second)
	cfg.Set("pdftools.pdftoppm_bin", pdftoppmBin)
	cfg.Set("pdftools.pdftohtml_bin", pdftohtmlBin)
	cfg.Set("pdftools.ghostscript_bin", gsBin)
	cfg.Set("limits.max_file_size", int64(1<<20))
	cfg.Set("storage.output_dir", filepath.Join(tmpDir, "outputs"))

	return service.NewConverterService(cfg, zap.NewNop()), cfg
}

func makeMultipartRequest(t *testing.T, target string, fields map[string]string, files map[string]struct {
	name string
	data []byte
}) *http.Request {
	t.Helper()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("WriteField %s: %v", key, err)
		}
	}
	for field, file := range files {
		part, err := writer.CreateFormFile(field, file.name)
		if err != nil {
			t.Fatalf("CreateFormFile %s: %v", field, err)
		}
		if _, err := part.Write(file.data); err != nil {
			t.Fatalf("Write file %s: %v", field, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, target, body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

type multipartFile struct {
	name string
	data []byte
}

func makeMultipartRequestRepeated(t *testing.T, target string, fields map[string]string, files map[string][]multipartFile) *http.Request {
	t.Helper()

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("WriteField %s: %v", key, err)
		}
	}
	for field, uploaded := range files {
		for _, file := range uploaded {
			part, err := writer.CreateFormFile(field, file.name)
			if err != nil {
				t.Fatalf("CreateFormFile %s: %v", field, err)
			}
			if _, err := part.Write(file.data); err != nil {
				t.Fatalf("Write file %s: %v", field, err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("Close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, target, body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	return req
}

func decodeJSON[T any](t *testing.T, body *bytes.Buffer) T {
	t.Helper()

	var out T
	if err := json.Unmarshal(body.Bytes(), &out); err != nil {
		t.Fatalf("unmarshal body %q: %v", body.String(), err)
	}
	return out
}

// envelope mirrors v1.Response but keeps Data raw so decodeEnvelope can
// unmarshal it into a caller-chosen type.
type envelope struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// decodeEnvelope unmarshals the unified `{code, message, data}` response and
// returns the parsed envelope alongside the Data decoded into T.
func decodeEnvelope[T any](t *testing.T, body *bytes.Buffer) (envelope, T) {
	t.Helper()

	var env envelope
	if err := json.Unmarshal(body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal envelope %q: %v", body.String(), err)
	}
	var data T
	if len(env.Data) > 0 && string(env.Data) != "null" {
		if err := json.Unmarshal(env.Data, &data); err != nil {
			t.Fatalf("unmarshal envelope data %s: %v", env.Data, err)
		}
	}
	return env, data
}

func decodeB64(t *testing.T, s string) string {
	t.Helper()

	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	return string(data)
}

func performJSON(handler gin.HandlerFunc, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	handler(c)
	return w
}
