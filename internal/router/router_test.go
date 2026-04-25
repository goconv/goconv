package router

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/goconv/goconv/internal/handler"
	"github.com/goconv/goconv/pkg/config"
	"github.com/goconv/goconv/pkg/log"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

func TestRouterRegistration(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	logger := &log.Logger{Logger: zap.NewNop()}
	deps := RouterDeps{
		Config:           cfg,
		Logger:           logger,
		HealthHandler:    handler.NewHealthHandler(cfg, logger.Logger),
		ConvertHandler:   handler.NewConvertHandler(nil, cfg, logger.Logger),
		ThumbnailHandler: handler.NewThumbnailHandler(nil, cfg, logger.Logger),
		PDFHandler:       handler.NewPDFHandler(nil, cfg, logger.Logger),
		FormatsHandler:   handler.NewFormatsHandler(),
	}

	engine := gin.New()
	v1 := engine.Group("/v1")
	InitHealthRouter(deps, v1)
	InitConvertRouter(deps, v1)
	InitThumbnailRouter(deps, v1)
	InitFormatsRouter(deps, v1)
	InitPDFRouter(deps, v1)

	tests := []struct {
		method string
		path   string
		want   int
	}{
		{method: http.MethodGet, path: "/v1/healthz", want: http.StatusOK},
		{method: http.MethodGet, path: "/v1/formats", want: http.StatusOK},
		{method: http.MethodPost, path: "/v1/convert", want: http.StatusBadRequest},
		{method: http.MethodPost, path: "/v1/thumbnail", want: http.StatusBadRequest},
		{method: http.MethodPost, path: "/v1/pdf/pages", want: http.StatusBadRequest},
	}

	for _, tt := range tests {
		req := httptest.NewRequest(tt.method, tt.path, nil)
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if w.Code != tt.want {
			t.Fatalf("%s %s = %d, want %d", tt.method, tt.path, w.Code, tt.want)
		}
	}
}
