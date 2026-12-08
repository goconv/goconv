package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	v1 "github.com/goconv/goconv/api/v1"
	"github.com/goconv/goconv/internal/middleware"
	"github.com/goconv/goconv/pkg/config"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func TestConvertHandlerMissingFile(t *testing.T) {
	t.Parallel()

	converter, cfg := newTestConverter(t)
	h := NewConvertHandler(converter, cfg, zap.NewNop())

	req := makeMultipartRequest(t, "/v1/convert", map[string]string{"target_format": "pdf"}, nil)
	w := performJSON(h.Convert, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", w.Code)
	}
	env, _ := decodeEnvelope[map[string]string](t, w.Body)
	if env.Code != v1.CodeFor(v1.ErrInvalidRequest) {
		t.Fatalf("envelope code = %d, want %d; body = %s", env.Code, v1.CodeFor(v1.ErrInvalidRequest), w.Body.String())
	}
}

func TestConvertHandlerSuccess(t *testing.T) {
	t.Parallel()

	converter, cfg := newTestConverter(t)
	h := NewConvertHandler(converter, cfg, zap.NewNop())

	req := makeMultipartRequest(t, "/v1/convert", map[string]string{
		"target_format": "pdf",
		"source_format": "txt",
	}, map[string]struct {
		name string
		data []byte
	}{
		"file": {name: "note.txt", data: []byte("hello")},
	})
	w := performJSON(h.Convert, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	env, resp := decodeEnvelope[v1.ConvertResponse](t, w.Body)
	if env.Code != 0 {
		t.Fatalf("envelope code = %d, want 0", env.Code)
	}
	if resp.Format != "pdf" || resp.URL == "" {
		t.Fatalf("unexpected convert result: %+v", resp)
	}
	data, err := os.ReadFile(outputFileForURL(t, cfg, resp.URL))
	if err != nil {
		t.Fatalf("read persisted output: %v", err)
	}
	if string(data) != "converted-pdf" {
		t.Fatalf("persisted output = %q, want converted-pdf", string(data))
	}
}

func TestConvertHandlerAcceptsAlternateFormNames(t *testing.T) {
	t.Parallel()

	converter, cfg := newTestConverter(t)
	h := NewConvertHandler(converter, cfg, zap.NewNop())

	req := makeMultipartRequest(t, "/v1/convert", map[string]string{
		"targetFormat": "pdf",
		"sourceFormat": "txt",
	}, map[string]struct {
		name string
		data []byte
	}{
		"upload": {name: "note.txt", data: []byte("hello")},
	})
	w := performJSON(h.Convert, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	_, resp := decodeEnvelope[v1.ConvertResponse](t, w.Body)
	if resp.Format != "pdf" || resp.URL == "" {
		t.Fatalf("unexpected convert result: %+v", resp)
	}
	data, err := os.ReadFile(outputFileForURL(t, cfg, resp.URL))
	if err != nil {
		t.Fatalf("read persisted output: %v", err)
	}
	if string(data) != "converted-pdf" {
		t.Fatalf("persisted output = %q, want converted-pdf", string(data))
	}
}

func TestConvertHandlerCSVToJSON(t *testing.T) {
	t.Parallel()

	converter, cfg := newTestConverter(t)
	h := NewConvertHandler(converter, cfg, zap.NewNop())

	req := makeMultipartRequest(t, "/v1/convert", map[string]string{
		"target_format": "json",
		"source_format": "csv",
	}, map[string]struct {
		name string
		data []byte
	}{
		"file": {name: "people.csv", data: []byte("name,age\nalice,30\n")},
	})
	w := performJSON(h.Convert, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	_, resp := decodeEnvelope[v1.ConvertResponse](t, w.Body)
	if resp.Format != "json" || resp.URL == "" {
		t.Fatalf("unexpected convert result: %+v", resp)
	}
	data, err := os.ReadFile(outputFileForURL(t, cfg, resp.URL))
	if err != nil {
		t.Fatalf("read persisted output: %v", err)
	}
	if !bytes.Contains(data, []byte(`"alice"`)) {
		t.Fatalf("persisted output = %s, want json row", string(data))
	}
}

func TestConvertHandlerRejectsMalformedJSONOptions(t *testing.T) {
	t.Parallel()

	for _, field := range []string{"csv_options", "pdf_options", "image_options", "sheet"} {
		field := field
		t.Run(field, func(t *testing.T) {
			converter, cfg := newTestConverter(t)
			h := NewConvertHandler(converter, cfg, zap.NewNop())
			req := makeMultipartRequest(t, "/v1/convert", map[string]string{
				"target_format": fieldTarget(field),
				field:           "{not-json",
			}, map[string]struct {
				name string
				data []byte
			}{
				"file": {name: "input.csv", data: []byte("name\nalice\n")},
			})
			w := performJSON(h.Convert, req)
			if w.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body = %s", w.Code, w.Body.String())
			}
			env, _ := decodeEnvelope[map[string]any](t, w.Body)
			if env.Code != v1.CodeFor(v1.ErrInvalidRequest) {
				t.Fatalf("code = %d, want invalid request", env.Code)
			}
		})
	}
}

func TestConvertHandlerRejectsUnknownOptionsAndInvalidBoolean(t *testing.T) {
	t.Parallel()

	tests := []map[string]string{
		{"target_format": "json", "csv_options": `{"unknown":true}`},
		{"target_format": "json", "bundle_assets": "sometimes"},
	}
	for _, fields := range tests {
		converter, cfg := newTestConverter(t)
		h := NewConvertHandler(converter, cfg, zap.NewNop())
		req := makeMultipartRequest(t, "/v1/convert", fields, map[string]struct {
			name string
			data []byte
		}{
			"file": {name: "input.csv", data: []byte("name\nalice\n")},
		})
		w := performJSON(h.Convert, req)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400; body = %s", w.Code, w.Body.String())
		}
	}
}

func fieldTarget(field string) string {
	if field == "image_options" {
		return "png"
	}
	return "json"
}

func TestThumbnailHandlerSuccess(t *testing.T) {
	t.Parallel()

	converter, cfg := newTestConverter(t)
	h := NewThumbnailHandler(converter, cfg, zap.NewNop())
	pdfData, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pdf", "pdfjs-contentstream-nocycle.pdf"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	req := makeMultipartRequest(t, "/v1/thumbnail", map[string]string{"format": "jpg"}, map[string]struct {
		name string
		data []byte
	}{
		"file": {name: "sample.pdf", data: pdfData},
	})
	w := performJSON(h.Thumbnail, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
	_, resp := decodeEnvelope[v1.ThumbnailResponse](t, w.Body)
	if resp.Format != "jpg" || resp.URL == "" {
		t.Fatalf("unexpected thumbnail result: %+v", resp)
	}
	data, err := os.ReadFile(outputFileForURL(t, cfg, resp.URL))
	if err != nil {
		t.Fatalf("read persisted thumbnail: %v", err)
	}
	if string(data) != "rendered-page" {
		t.Fatalf("persisted thumbnail = %q, want rendered-page", string(data))
	}
}

func TestPDFHandlersPersistOutputPaths(t *testing.T) {
	t.Parallel()

	converter, cfg := newTestConverter(t)
	h := NewPDFHandler(converter, cfg, zap.NewNop())
	pdfData := []byte("pdf")

	pagesReq := makeMultipartRequest(t, "/v1/pdf/pages", map[string]string{
		"pages":  "1,3",
		"format": "jpg",
	}, map[string]struct {
		name string
		data []byte
	}{
		"file": {name: "sample.pdf", data: pdfData},
	})
	pagesW := performJSON(h.Pages, pagesReq)
	if pagesW.Code != http.StatusOK {
		t.Fatalf("pages status = %d, body = %s", pagesW.Code, pagesW.Body.String())
	}
	_, pagesResp := decodeEnvelope[v1.AssetsResponse](t, pagesW.Body)
	if pagesResp.URL == "" || len(pagesResp.Assets) != 2 {
		t.Fatalf("unexpected pages response: %+v", pagesResp)
	}
	pagesData, err := os.ReadFile(outputFileForURL(t, cfg, pagesResp.URL))
	if err != nil {
		t.Fatalf("read rendered page: %v", err)
	}
	if string(pagesData) != "rendered-page" {
		t.Fatalf("rendered page = %q, want rendered-page", string(pagesData))
	}

	splitReq := makeMultipartRequest(t, "/v1/pdf/split", map[string]string{"ranges": "1-1,2-2"}, map[string]struct {
		name string
		data []byte
	}{
		"file": {name: "sample.pdf", data: pdfData},
	})
	splitW := performJSON(h.Split, splitReq)
	if splitW.Code != http.StatusOK {
		t.Fatalf("split status = %d, body = %s", splitW.Code, splitW.Body.String())
	}
	_, splitResp := decodeEnvelope[v1.AssetsResponse](t, splitW.Body)
	if splitResp.URL == "" || len(splitResp.Assets) != 2 {
		t.Fatalf("unexpected split response: %+v", splitResp)
	}
	splitData, err := os.ReadFile(outputFileForURL(t, cfg, splitResp.URL))
	if err != nil {
		t.Fatalf("read split output: %v", err)
	}
	if string(splitData) != "gs-output" {
		t.Fatalf("split output = %q, want gs-output", string(splitData))
	}

	mergeReq := makeMultipartRequestRepeated(t, "/v1/pdf/merge", nil, map[string][]multipartFile{
		"files": {
			{name: "one.pdf", data: pdfData},
			{name: "two.pdf", data: pdfData},
		},
	})
	mergeW := performJSON(h.Merge, mergeReq)
	if mergeW.Code != http.StatusOK {
		t.Fatalf("merge status = %d, body = %s", mergeW.Code, mergeW.Body.String())
	}
	_, mergeResp := decodeEnvelope[v1.ContentResponse](t, mergeW.Body)
	if mergeResp.URL == "" {
		t.Fatalf("unexpected merge response: %+v", mergeResp)
	}
	mergeData, err := os.ReadFile(outputFileForURL(t, cfg, mergeResp.URL))
	if err != nil {
		t.Fatalf("read merged output: %v", err)
	}
	if string(mergeData) != "gs-output" {
		t.Fatalf("merged output = %q, want gs-output", string(mergeData))
	}

	compressReq := makeMultipartRequest(t, "/v1/pdf/compress", map[string]string{"quality": "ebook"}, map[string]struct {
		name string
		data []byte
	}{
		"file": {name: "sample.pdf", data: pdfData},
	})
	compressW := performJSON(h.Compress, compressReq)
	if compressW.Code != http.StatusOK {
		t.Fatalf("compress status = %d, body = %s", compressW.Code, compressW.Body.String())
	}
	_, compressResp := decodeEnvelope[v1.ContentResponse](t, compressW.Body)
	if compressResp.URL == "" {
		t.Fatalf("unexpected compress response: %+v", compressResp)
	}
	compressData, err := os.ReadFile(outputFileForURL(t, cfg, compressResp.URL))
	if err != nil {
		t.Fatalf("read compressed output: %v", err)
	}
	if string(compressData) != "gs-output" {
		t.Fatalf("compressed output = %q, want gs-output", string(compressData))
	}
}

func TestPDFHandlerPagesRejectsOversizedFile(t *testing.T) {
	t.Parallel()

	converter, cfg := newTestConverter(t)
	cfg.Set("limits.max_file_size", int64(1))
	h := NewPDFHandler(converter, cfg, zap.NewNop())

	req := makeMultipartRequest(t, "/v1/pdf/pages", map[string]string{"pages": "1"}, map[string]struct {
		name string
		data []byte
	}{
		"file": {name: "sample.pdf", data: []byte("too big")},
	})
	w := performJSON(h.Pages, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413; body = %s", w.Code, w.Body.String())
	}
}

func TestPDFHandlerSplitRequiresRangesAndMergeNeedsTwoFiles(t *testing.T) {
	t.Parallel()

	converter, cfg := newTestConverter(t)
	h := NewPDFHandler(converter, cfg, zap.NewNop())

	splitReq := makeMultipartRequest(t, "/v1/pdf/split", nil, map[string]struct {
		name string
		data []byte
	}{
		"file": {name: "sample.pdf", data: []byte("pdf")},
	})
	splitW := performJSON(h.Split, splitReq)
	if splitW.Code != http.StatusBadRequest {
		t.Fatalf("split status = %d, want 400", splitW.Code)
	}

	mergeReq := makeMultipartRequest(t, "/v1/pdf/merge", nil, map[string]struct {
		name string
		data []byte
	}{
		"files": {name: "sample.pdf", data: []byte("pdf")},
	})
	mergeW := performJSON(h.Merge, mergeReq)
	if mergeW.Code != http.StatusBadRequest {
		t.Fatalf("merge status = %d, want 400", mergeW.Code)
	}
}

func TestFormatsAndHealthHandlers(t *testing.T) {
	t.Parallel()

	formatsW := performJSON(NewFormatsHandler().Formats, httptest.NewRequest(http.MethodGet, "/v1/formats", nil))
	if formatsW.Code != http.StatusOK {
		t.Fatalf("formats status = %d", formatsW.Code)
	}
	_, formatsResp := decodeEnvelope[v1.FormatsInfo](t, formatsW.Body)
	if len(formatsResp.Categories) == 0 {
		t.Fatal("formats response should include categories")
	}
	if len(formatsResp.Formats) == 0 {
		t.Fatal("formats response should include exact source mappings")
	}

	find := func(source string) *v1.SourceFormatInfo {
		t.Helper()
		for i := range formatsResp.Formats {
			if formatsResp.Formats[i].Source == source {
				return &formatsResp.Formats[i]
			}
		}
		t.Fatalf("missing source format %q", source)
		return nil
	}
	hasTarget := func(info *v1.SourceFormatInfo, target string) bool {
		for _, candidate := range info.Targets {
			if candidate == target {
				return true
			}
		}
		return false
	}

	md := find("md")
	if hasTarget(md, "xlsx") || hasTarget(md, "png") {
		t.Fatalf("markdown targets should not include xlsx/png: %+v", md.Targets)
	}
	if !hasTarget(md, "docx") || !hasTarget(md, "pdf") {
		t.Fatalf("markdown targets should include docx/pdf: %+v", md.Targets)
	}

	json := find("json")
	if hasTarget(json, "docx") || hasTarget(json, "pptx") {
		t.Fatalf("json targets should not include docx/pptx: %+v", json.Targets)
	}
	if !hasTarget(json, "xlsx") || !hasTarget(json, "pdf") {
		t.Fatalf("json targets should include xlsx/pdf: %+v", json.Targets)
	}

	healthW := performJSON(NewHealthHandler(config.DefaultConfig(), zap.NewNop()).Healthz, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if healthW.Code != http.StatusOK || !bytes.Contains(healthW.Body.Bytes(), []byte(`"status":"ok"`)) {
		t.Fatalf("health response = %s", healthW.Body.String())
	}
}

func TestHealthHandlerReadyz(t *testing.T) {
	tmpDir := t.TempDir()
	for _, name := range []string{"soffice", "pandoc", "pdftoppm", "pdftohtml", "gs"} {
		writeExecutable(t, tmpDir, name, "#!/bin/sh\nexit 0\n")
	}
	t.Setenv("PATH", tmpDir)

	cfg := config.DefaultConfig()
	w := performJSON(NewHealthHandler(cfg, zap.NewNop()).Readyz, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", w.Code, w.Body.String())
	}
}

func TestTokenAuthMiddleware(t *testing.T) {
	t.Parallel()

	_, cfg := newTestConverter(t)
	cfg.Set("auth.token", "secret")

	r := gin.New()
	r.Use(middleware.TokenAuth(cfg))
	r.GET("/secure", func(c *gin.Context) {
		c.JSON(http.StatusOK, v1.HealthResponse{Status: "ok"})
	})

	unauthReq := httptest.NewRequest(http.MethodGet, "/secure", nil)
	unauthW := httptest.NewRecorder()
	r.ServeHTTP(unauthW, unauthReq)
	if unauthW.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d, want 401", unauthW.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/secure", nil)
	req.Header.Set("X-Internal-Token", "secret")
	req.Header.Set("X-Request-Id", "rid-123")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("authorized status = %d", w.Code)
	}
}

func TestTokenAuthMiddlewareDisabledWithoutToken(t *testing.T) {
	t.Parallel()

	_, cfg := newTestConverter(t)
	cfg.Set("auth.token", "")

	r := gin.New()
	r.Use(middleware.TokenAuth(cfg))
	r.GET("/secure", func(c *gin.Context) {
		c.JSON(http.StatusOK, v1.HealthResponse{Status: "ok"})
	})

	req := httptest.NewRequest(http.MethodGet, "/secure", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
}
