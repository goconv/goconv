package service

import (
	"context"
	"os"
	"testing"
	"time"

	v1 "github.com/goconv/goconv/api/v1"
	"github.com/goconv/goconv/pkg/config"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

func newTestConverterService(cfg *viper.Viper) *ConverterService {
	if cfg.GetInt("libreoffice.max_concurrency") == 0 {
		cfg.Set("libreoffice.max_concurrency", 1)
	}
	maxConcurrency := cfg.GetInt("libreoffice.max_concurrency")
	return &ConverterService{
		cfg:    cfg,
		sem:    make(chan struct{}, maxConcurrency),
		logger: zap.NewNop(),
	}
}

func TestAcquireSemRejectModeQueueFull(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Set("libreoffice.queue_mode", "reject")
	cfg.Set("libreoffice.max_concurrency", 1)
	svc := newTestConverterService(cfg)
	svc.sem <- struct{}{}

	err := svc.acquireSem(context.Background())
	if err == nil {
		t.Fatal("expected queue full error")
	}
	ce, ok := err.(*ConvertError)
	if !ok || ce.Code != v1.ErrQueueFull {
		t.Fatalf("acquireSem error = %#v, want queue full ConvertError", err)
	}
}

func TestAcquireSemWaitModeTimeout(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Set("libreoffice.queue_mode", "wait")
	cfg.Set("libreoffice.max_concurrency", 1)
	cfg.Set("libreoffice.queue_timeout", 10*time.Millisecond)
	svc := newTestConverterService(cfg)
	svc.sem <- struct{}{}

	err := svc.acquireSem(context.Background())
	if err == nil {
		t.Fatal("expected timeout error")
	}
	ce, ok := err.(*ConvertError)
	if !ok || ce.Code != v1.ErrQueueFull {
		t.Fatalf("acquireSem error = %#v, want queue full ConvertError", err)
	}
}

func TestAcquireSemCanceledContext(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Set("libreoffice.max_concurrency", 1)
	cfg.Set("libreoffice.queue_timeout", time.Second)
	svc := newTestConverterService(cfg)
	svc.sem <- struct{}{}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := svc.acquireSem(ctx)
	if err == nil {
		t.Fatal("expected canceled error")
	}
	ce, ok := err.(*ConvertError)
	if !ok || ce.Code != v1.ErrConvertTimeout {
		t.Fatalf("acquireSem error = %#v, want convert timeout", err)
	}
}

func TestConvertRejectsSameFormat(t *testing.T) {
	t.Parallel()

	svc := newTestConverterService(config.DefaultConfig())

	_, err := svc.Convert(context.Background(), []byte("hello"), "note.txt", &v1.ConvertRequest{TargetFormat: "txt"}, t.TempDir())
	if err == nil {
		t.Fatal("expected same-format error")
	}
	ce, ok := err.(*ConvertError)
	if !ok || ce.Code != v1.ErrInvalidRequest {
		t.Fatalf("Convert error = %#v, want invalid request", err)
	}
}

func TestConvertRejectsUnknownSourceFormat(t *testing.T) {
	t.Parallel()

	svc := newTestConverterService(config.DefaultConfig())

	_, err := svc.Convert(context.Background(), []byte("hello"), "note.unknown", &v1.ConvertRequest{TargetFormat: "pdf"}, t.TempDir())
	if err == nil {
		t.Fatal("expected unsupported conversion error")
	}
	ce, ok := err.(*ConvertError)
	if !ok || ce.Code != v1.ErrUnsupportedConversion {
		t.Fatalf("Convert error = %#v, want unsupported conversion", err)
	}
}

func TestConvertValidatesRouteBeforeCreatingOutputDirectory(t *testing.T) {
	t.Parallel()

	svc := newTestConverterService(config.DefaultConfig())
	outDir := t.TempDir() + "/must-not-exist"

	_, err := svc.Convert(context.Background(), []byte("hello"), "note.md", &v1.ConvertRequest{TargetFormat: "xlsx"}, outDir)
	if err == nil {
		t.Fatal("expected unsupported conversion error")
	}
	if _, statErr := os.Stat(outDir); !os.IsNotExist(statErr) {
		t.Fatalf("unsupported conversion created output directory: %v", statErr)
	}
}

func TestConvertNormalizesExplicitFormats(t *testing.T) {
	t.Parallel()

	svc := newTestConverterService(config.DefaultConfig())
	_, err := svc.Convert(context.Background(), []byte("hello"), "no-extension", &v1.ConvertRequest{
		SourceFormat: " .JPEG ",
		TargetFormat: " .JPG ",
	}, t.TempDir())
	if err == nil {
		t.Fatal("expected same-format error after alias normalization")
	}
	ce, ok := err.(*ConvertError)
	if !ok || ce.Code != v1.ErrInvalidRequest {
		t.Fatalf("Convert error = %#v, want invalid request", err)
	}
}

func TestValidateConvertOptions(t *testing.T) {
	t.Parallel()

	index := 1
	tests := []struct {
		name   string
		target string
		req    *v1.ConvertRequest
	}{
		{name: "multi-character delimiter", target: "csv", req: &v1.ConvertRequest{CSVOptions: &v1.CSVOptions{Delimiter: "||"}}},
		{name: "multi-character quote", target: "csv", req: &v1.ConvertRequest{CSVOptions: &v1.CSVOptions{Quote: "''"}}},
		{name: "invalid encoding", target: "csv", req: &v1.ConvertRequest{CSVOptions: &v1.CSVOptions{Encoding: "utf-8"}}},
		{name: "ambiguous sheet", target: "json", req: &v1.ConvertRequest{Sheet: &v1.SheetSelector{Name: "Sheet1", Index: &index}}},
		{name: "negative sheet index", target: "json", req: &v1.ConvertRequest{Sheet: &v1.SheetSelector{Index: intPtr(-1)}}},
		{name: "negative dpi", target: "png", req: &v1.ConvertRequest{ImageOptions: &v1.ImageOptions{DPI: -1}}},
		{name: "invalid page mode", target: "png", req: &v1.ConvertRequest{ImageOptions: &v1.ImageOptions{PageMode: "tiles"}}},
		{name: "mismatched image format", target: "png", req: &v1.ConvertRequest{ImageOptions: &v1.ImageOptions{Format: "jpg"}}},
	}
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			err := validateConvertOptions(test.req, test.target)
			convertErr, ok := err.(*ConvertError)
			if err == nil || !ok || convertErr.Code != v1.ErrInvalidRequest {
				t.Fatalf("validateConvertOptions() = %#v, want invalid request", err)
			}
		})
	}
}

func intPtr(value int) *int { return &value }

func TestIsImageTargetAndConvertError(t *testing.T) {
	t.Parallel()

	if !isImageTarget("png") || !isImageTarget("jpeg") || isImageTarget("pdf") {
		t.Fatal("isImageTarget returned unexpected values")
	}

	ce := &ConvertError{Code: v1.ErrInvalidRequest, Msg: "broken"}
	if got := ce.Error(); got != "broken" {
		t.Fatalf("ConvertError.Error() = %q, want %q", got, "broken")
	}
	if got := ce.ResponseCode(); got != v1.CodeFor(v1.ErrInvalidRequest) {
		t.Fatalf("ConvertError.ResponseCode() = %d, want %d", got, v1.CodeFor(v1.ErrInvalidRequest))
	}
}

func TestCanBridgeViaHTML(t *testing.T) {
	t.Parallel()

	tests := []struct {
		source string
		target string
		want   bool
	}{
		{source: "xls", target: "docx", want: true},
		{source: "docx", target: "xlsx", want: true},
		{source: "pptx", target: "docx", want: true},
		{source: "png", target: "docx", want: false},
		{source: "pdf", target: "docx", want: false},
		{source: "docx", target: "pdf", want: false},
	}

	for _, tt := range tests {
		if got := canBridgeViaHTML(tt.source, tt.target); got != tt.want {
			t.Fatalf("canBridgeViaHTML(%q, %q) = %v, want %v", tt.source, tt.target, got, tt.want)
		}
	}
}
