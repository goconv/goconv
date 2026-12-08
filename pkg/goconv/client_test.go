package goconv

import (
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestClientConvertSendsMultipartAndParsesResponse(t *testing.T) {
	t.Parallel()

	var seenToken string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenToken = r.Header.Get("X-Internal-Token")
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("ParseMultipartForm: %v", err)
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			t.Fatalf("FormFile: %v", err)
		}
		defer file.Close()
		data, _ := io.ReadAll(file)

		if string(data) != "hello" {
			t.Fatalf("uploaded data = %q, want hello", string(data))
		}
		if got := r.FormValue("target_format"); got != "pdf" {
			t.Fatalf("target_format = %q, want pdf", got)
		}
		if got := r.FormValue("source_format"); got != "txt" {
			t.Fatalf("source_format = %q, want txt", got)
		}
		if got := r.FormValue("bundle_assets"); got != "true" {
			t.Fatalf("bundle_assets = %q, want true", got)
		}
		if !strings.Contains(r.FormValue("csv_options"), `"delimiter":";"`) {
			t.Fatalf("csv_options = %q", r.FormValue("csv_options"))
		}
		if !strings.Contains(r.FormValue("pdf_options"), `"quality":"ebook"`) {
			t.Fatalf("pdf_options = %q", r.FormValue("pdf_options"))
		}
		if !strings.Contains(r.FormValue("image_options"), `"dpi":300`) {
			t.Fatalf("image_options = %q", r.FormValue("image_options"))
		}
		if !strings.Contains(r.FormValue("image_options"), `"page_mode":"split"`) {
			t.Fatalf("image_options page_mode = %q", r.FormValue("image_options"))
		}
		if !strings.Contains(r.FormValue("sheet"), `"name":"Sheet2"`) {
			t.Fatalf("sheet = %q", r.FormValue("sheet"))
		}

		_ = json.NewEncoder(w).Encode(ConvertResult{
			Format:      "pdf",
			URL:         "http://goconv.example.com/v1/outputs/job/result.pdf",
			ContentType: "application/pdf",
		})
	}))
	defer server.Close()

	client := New(server.URL, WithToken("secret"))
	result, err := client.Convert(context.Background(), ConvertRequest{
		FileName:     "note.txt",
		FileData:     []byte("hello"),
		SourceFormat: "txt",
		TargetFormat: "pdf",
		BundleAssets: true,
		CSVOptions:   &CSVOptions{Delimiter: ";"},
		PDFOptions:   &PDFOptions{Quality: "ebook"},
		ImageOptions: &ImageOptions{DPI: 300, PageMode: "split"},
		Sheet:        &SheetSelector{Name: "Sheet2"},
	})
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if seenToken != "secret" {
		t.Fatalf("X-Internal-Token = %q, want secret", seenToken)
	}
	if result.Format != "pdf" || result.URL != "http://goconv.example.com/v1/outputs/job/result.pdf" {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestClientPDFEndpointsFormatsAndHealth(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/pdf/pages":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatalf("ParseMultipartForm pages: %v", err)
			}
			if got := r.FormValue("pages"); got != "1-2" {
				t.Fatalf("pages = %q, want 1-2", got)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"url":    "http://example.com/v1/outputs/job/page-1.png",
				"assets": []Asset{{Name: "page-1.png", URL: "http://example.com/v1/outputs/job/page-1.png"}},
			})
		case "/v1/pdf/split":
			_ = r.ParseMultipartForm(1 << 20)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"url":    "http://example.com/v1/outputs/job/pages_1_2.pdf",
				"assets": []Asset{{Name: "pages_1_2.pdf", URL: "http://example.com/v1/outputs/job/pages_1_2.pdf"}},
			})
		case "/v1/pdf/merge":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Fatalf("ParseMultipartForm merge: %v", err)
			}
			got := []string{}
			if r.MultipartForm != nil {
				for _, fh := range r.MultipartForm.File["files"] {
					got = append(got, fh.Filename)
				}
			}
			if strings.Join(got, ",") != "a.pdf,b.pdf" {
				t.Fatalf("merge filenames = %v, want [a.pdf b.pdf]", got)
			}
			_ = json.NewEncoder(w).Encode(map[string]string{
				"format":       "pdf",
				"url":          "http://example.com/v1/outputs/job/merged.pdf",
				"content_type": "application/pdf",
			})
		case "/v1/pdf/compress":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"format":       "pdf",
				"url":          "http://example.com/v1/outputs/job/compressed.pdf",
				"content_type": "application/pdf",
			})
		case "/v1/formats":
			_ = json.NewEncoder(w).Encode(FormatsInfo{Categories: []CategoryInfo{{Name: "writer"}}})
		case "/v1/healthz":
			w.WriteHeader(http.StatusOK)
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := New(server.URL)

	pages, err := client.PDFPages(context.Background(), PDFPagesRequest{FileData: []byte("pdf"), Pages: "1-2"})
	if err != nil || len(pages) != 1 || pages[0].URL != "http://example.com/v1/outputs/job/page-1.png" {
		t.Fatalf("PDFPages = %+v, %v", pages, err)
	}
	split, err := client.PDFSplit(context.Background(), PDFSplitRequest{FileData: []byte("pdf"), Ranges: "1-2"})
	if err != nil || len(split) != 1 || split[0].URL != "http://example.com/v1/outputs/job/pages_1_2.pdf" {
		t.Fatalf("PDFSplit = %+v, %v", split, err)
	}
	merged, err := client.PDFMerge(context.Background(), NewPDFMergeRequest(
		File("a.pdf", []byte("a")),
		File("b.pdf", []byte("b")),
	).WithOrder("1,0"))
	if err != nil || merged.URL != "http://example.com/v1/outputs/job/merged.pdf" {
		t.Fatalf("PDFMerge = %+v, %v", merged, err)
	}
	compressed, err := client.PDFCompress(context.Background(), PDFCompressRequest{FileData: []byte("pdf"), Quality: "ebook"})
	if err != nil || compressed.URL != "http://example.com/v1/outputs/job/compressed.pdf" {
		t.Fatalf("PDFCompress = %+v, %v", compressed, err)
	}
	formats, err := client.Formats(context.Background())
	if err != nil || len(formats.Categories) != 1 || formats.Categories[0].Name != "writer" {
		t.Fatalf("Formats = %+v, %v", formats, err)
	}
	if err := client.HealthCheck(context.Background()); err != nil {
		t.Fatalf("HealthCheck: %v", err)
	}
}

func TestNewAndDownloadHelpers(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Internal-Token") != "secret" {
			t.Fatalf("token = %q, want secret", r.Header.Get("X-Internal-Token"))
		}
		switch r.URL.Path {
		case "/artifact":
			_, _ = w.Write([]byte("artifact-data"))
		case "/bad":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"code":"INVALID_REQUEST","message":"bad download"}`))
		default:
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	client := New(server.URL, WithToken("secret"))
	body, err := client.Download(context.Background(), server.URL+"/artifact")
	if err != nil || string(body) != "artifact-data" {
		t.Fatalf("Download = %q, %v", string(body), err)
	}

	body, err = client.DownloadResult(context.Background(), &ConvertResult{URL: server.URL + "/artifact"})
	if err != nil || string(body) != "artifact-data" {
		t.Fatalf("DownloadResult = %q, %v", string(body), err)
	}

	body, err = client.DownloadAsset(context.Background(), Asset{Name: "artifact.bin", URL: server.URL + "/artifact"})
	if err != nil || string(body) != "artifact-data" {
		t.Fatalf("DownloadAsset = %q, %v", string(body), err)
	}

	if _, err := client.Download(context.Background(), server.URL+"/bad"); err == nil {
		t.Fatal("expected structured download error")
	}
}

func TestClientRetriesAndReturnsStructuredErrors(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"code":"QUEUE_FULL","message":"busy"}`))
			return
		}
		_, _ = w.Write([]byte(`{"categories":[]}`))
	}))
	defer server.Close()

	client := New(server.URL, WithRetryBackoff(10*time.Millisecond))
	if _, err := client.Formats(context.Background()); err != nil {
		t.Fatalf("Formats after retry: %v", err)
	}
	if attempts.Load() != 2 {
		t.Fatalf("attempts = %d, want 2", attempts.Load())
	}

	errServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"code":"INVALID_REQUEST","message":"bad input","stderr":"oops"}`))
	}))
	defer errServer.Close()

	errClient := New(errServer.URL)
	_, err := errClient.Formats(context.Background())
	if err == nil {
		t.Fatal("expected structured error")
	}
	if errResp, ok := err.(*ErrorResponse); !ok || errResp.Code != "INVALID_REQUEST" || errResp.Stderr != "oops" {
		t.Fatalf("error = %#v, want ErrorResponse", err)
	}
}

func TestClientConvertFallsBackOnConnectionError(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	bin := writeExecutable(t, tmpDir, "soffice", `#!/bin/sh
outdir=""
input=""
while [ $# -gt 0 ]; do
  case "$1" in
    --outdir) outdir="$2"; shift 2 ;;
    *) input="$1"; shift ;;
  esac
done
base=$(basename "$input")
stem=${base%.*}
printf 'fallback-pdf' > "$outdir/$stem.pdf"
`)

	client := &HTTPClient{
		baseURL:      "http://127.0.0.1:1",
		httpClient:   &http.Client{Timeout: 200 * time.Millisecond},
		fallback:     &LocalFallback{soffficeBin: bin},
		maxRetries:   0,
		retryBackoff: 10 * time.Millisecond,
	}

	result, err := client.Convert(context.Background(), ConvertRequest{
		FileName:     "note.txt",
		FileData:     []byte("hello"),
		TargetFormat: "pdf",
	})
	if err != nil {
		t.Fatalf("Convert fallback: %v", err)
	}
	if result.Format != "pdf" || result.URL == "" {
		t.Fatalf("unexpected fallback result: %+v", result)
	}
	localPath := strings.TrimPrefix(result.URL, "file://")
	data, err := os.ReadFile(localPath)
	if err != nil {
		t.Fatalf("read fallback output: %v", err)
	}
	if string(data) != "fallback-pdf" {
		t.Fatalf("fallback output = %q, want fallback-pdf", string(data))
	}
}

func TestClientHelpers(t *testing.T) {
	t.Parallel()

	if !isConnectionError(io.EOF) {
		t.Fatal("EOF should be treated as connection error")
	}
	if isConnectionError(nil) {
		t.Fatal("nil should not be a connection error")
	}
}

func TestThumbnailRequestIncludesOptionalFields(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reader, err := r.MultipartReader()
		if err != nil {
			t.Fatalf("MultipartReader: %v", err)
		}
		fields := map[string]string{}
		for {
			part, err := reader.NextPart()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatalf("NextPart: %v", err)
			}
			body, _ := io.ReadAll(part)
			fields[part.FormName()] = string(body)
		}
		if fields["format"] != "jpg" || fields["width"] != "120" || fields["height"] != "90" {
			t.Fatalf("unexpected thumbnail fields: %+v", fields)
		}
		_ = json.NewEncoder(w).Encode(ConvertResult{Format: "jpg", URL: "http://example.com/v1/outputs/job/thumb.jpg"})
	}))
	defer server.Close()

	client := New(server.URL)
	result, err := client.Thumbnail(context.Background(), ThumbnailRequest{
		FileName: "input.pdf",
		FileData: []byte("pdf"),
		Format:   "jpg",
		Width:    120,
		Height:   90,
	})
	if err != nil {
		t.Fatalf("Thumbnail: %v", err)
	}
	if result.URL != "http://example.com/v1/outputs/job/thumb.jpg" {
		t.Fatalf("unexpected thumbnail result: %+v", result)
	}
}

func TestFileHelpersAndRequestBuilders(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "report.docx")
	if err := os.WriteFile(path, []byte("docx-data"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	file, err := FileFromPath(path)
	if err != nil {
		t.Fatalf("FileFromPath: %v", err)
	}
	if file.Name != "report.docx" || string(file.Data) != "docx-data" {
		t.Fatalf("unexpected file: %+v", file)
	}

	convertReq := NewConvertRequest(file, "pdf").
		WithSourceFormat("docx").
		WithBundleAssets(true).
		WithPDFOptions(PDFOptions{Quality: "ebook"}).
		WithSheetName("Sheet2")
	if convertReq.FileName != "report.docx" || convertReq.TargetFormat != "pdf" || !convertReq.BundleAssets {
		t.Fatalf("unexpected convert request: %+v", convertReq)
	}
	if convertReq.PDFOptions == nil || convertReq.PDFOptions.Quality != "ebook" {
		t.Fatalf("missing pdf options: %+v", convertReq)
	}
	if convertReq.Sheet == nil || convertReq.Sheet.Name != "Sheet2" {
		t.Fatalf("missing sheet selector: %+v", convertReq)
	}

	thumbReq := NewThumbnailRequest(file).WithFormat("jpg").WithSize(120, 90)
	if thumbReq.FileName != "report.docx" || thumbReq.Format != "jpg" || thumbReq.Width != 120 || thumbReq.Height != 90 {
		t.Fatalf("unexpected thumbnail request: %+v", thumbReq)
	}

	pagesReq := NewPDFPagesRequest(file, "1-3").WithFormat("png").WithDPI(300)
	if pagesReq.Pages != "1-3" || pagesReq.Format != "png" || pagesReq.DPI != 300 {
		t.Fatalf("unexpected pdf pages request: %+v", pagesReq)
	}

	compressReq := NewPDFCompressRequest(file).WithQuality("ebook")
	if compressReq.Quality != "ebook" || string(compressReq.FileData) != "docx-data" {
		t.Fatalf("unexpected compress request: %+v", compressReq)
	}
}

func TestFormatsInfoHelpers(t *testing.T) {
	t.Parallel()

	info := FormatsInfo{
		Formats: []SourceFormatInfo{
			{Source: "docx", Targets: []string{"pdf", "html"}},
		},
	}

	targets := info.TargetsFor("docx")
	if len(targets) != 2 || targets[0] != "pdf" || targets[1] != "html" {
		t.Fatalf("TargetsFor = %+v", targets)
	}
	if !info.Supports("docx", "pdf") || !info.Supports(" .DOCX ", ".PDF") || info.Supports("docx", "xlsx") {
		t.Fatalf("Supports returned unexpected values")
	}

	imageInfo := FormatsInfo{Formats: []SourceFormatInfo{{Source: "jpg", Targets: []string{"png"}}}}
	if !imageInfo.Supports("jpeg", "PNG") {
		t.Fatal("Supports should normalize the jpeg alias and case")
	}

	targets[0] = "mutated"
	if info.Formats[0].Targets[0] != "pdf" {
		t.Fatal("TargetsFor should return a copy")
	}
}

func TestDoRequestReturnsDecodeError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{not-json}`))
	}))
	defer server.Close()

	client := New(server.URL)
	var dest map[string]any
	err := client.doRequest(context.Background(), http.MethodGet, "/", "", nil, &dest)
	if err == nil || !strings.Contains(err.Error(), "decode response") {
		t.Fatalf("expected decode response error, got %v", err)
	}
}

func TestMultipartBodyReaderCanBeParsed(t *testing.T) {
	t.Parallel()

	body := &strings.Builder{}
	writer := multipart.NewWriter(body)
	_ = writer.WriteField("k", "v")
	_ = writer.Close()
	if !strings.Contains(body.String(), "name=\"k\"") {
		t.Fatal("multipart writer did not produce expected field")
	}
}
