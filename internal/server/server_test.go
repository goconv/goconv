package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/goconv/goconv/internal/handler"
	"github.com/goconv/goconv/internal/router"
	"github.com/goconv/goconv/pkg/config"
	"github.com/goconv/goconv/pkg/log"

	"go.uber.org/zap"
)

func TestNewHTTPServerBuildsRoutesAndMiddleware(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Set("auth.token", "secret")
	logger := &log.Logger{Logger: zap.NewNop()}

	deps := router.RouterDeps{
		Config:           cfg,
		Logger:           logger,
		HealthHandler:    handler.NewHealthHandler(cfg, logger.Logger),
		ConvertHandler:   handler.NewConvertHandler(nil, cfg, logger.Logger),
		ThumbnailHandler: handler.NewThumbnailHandler(nil, cfg, logger.Logger),
		PDFHandler:       handler.NewPDFHandler(nil, cfg, logger.Logger),
		FormatsHandler:   handler.NewFormatsHandler(),
	}

	srv := NewHTTPServer(deps)

	healthReq := httptest.NewRequest(http.MethodGet, "/v1/healthz", nil)
	healthReq.Header.Set("X-Internal-Token", "secret")
	healthW := httptest.NewRecorder()
	srv.ServeHTTP(healthW, healthReq)
	if healthW.Code != http.StatusOK {
		t.Fatalf("healthz status = %d", healthW.Code)
	}

	unauthReq := httptest.NewRequest(http.MethodGet, "/v1/formats", nil)
	unauthW := httptest.NewRecorder()
	srv.ServeHTTP(unauthW, unauthReq)
	if unauthW.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized formats status = %d, want 401", unauthW.Code)
	}

	authReq := httptest.NewRequest(http.MethodGet, "/v1/formats", nil)
	authReq.Header.Set("X-Internal-Token", "secret")
	authW := httptest.NewRecorder()
	srv.ServeHTTP(authW, authReq)
	if authW.Code != http.StatusOK {
		t.Fatalf("authorized formats status = %d, want 200", authW.Code)
	}
}
