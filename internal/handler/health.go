package handler

import (
	"context"
	"fmt"
	"net/http"

	v1 "github.com/goconv/goconv/api/v1"
	"github.com/goconv/goconv/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

type HealthHandler struct {
	logger *zap.Logger
	runner service.CommandRunner
	bins   service.ToolBinaries
}

func NewHealthHandler(cfg *viper.Viper, logger *zap.Logger) *HealthHandler {
	return &HealthHandler{
		logger: logger,
		runner: service.NewCommandRunner(cfg, logger),
		bins:   service.NewToolBinaries(cfg),
	}
}

// Healthz godoc
//
//	@Summary		Health check
//	@Description	Liveness probe for the goconv service.
//	@Tags			health
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Success		200	{object}	v1.Response{data=v1.HealthResponse}
//	@Failure		401	{object}	v1.Response
//	@Router			/v1/healthz [get]
func (h *HealthHandler) Healthz(c *gin.Context) {
	respondOK(c, v1.HealthResponse{Status: "ok"})
}

// Readyz godoc
//
//	@Summary		Readiness check
//	@Description	Readiness probe that verifies all required external binaries are available.
//	@Tags			health
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Success		200	{object}	v1.Response{data=v1.ReadyzResponse}
//	@Failure		401	{object}	v1.Response
//	@Failure		503	{object}	v1.Response{data=v1.ReadyzResponse}
//	@Router			/v1/readyz [get]
func (h *HealthHandler) Readyz(c *gin.Context) {
	checks := map[string]string{
		"soffice":   h.bins.LibreOffice,
		"pandoc":    h.bins.Pandoc,
		"pdftoppm":  h.bins.PDFToPPM,
		"pdftohtml": h.bins.PDFToHTML,
		"gs":        h.bins.Ghostscript,
	}

	results := make(map[string]string, len(checks))
	allOK := true
	for name, bin := range checks {
		if err := h.runner.Check(context.Background(), bin); err != nil {
			results[name] = fmt.Sprintf("not found: %v", err)
			allOK = false
		} else {
			results[name] = "ok (" + h.runner.Mode() + ")"
		}
	}

	if !allOK {
		h.logger.Warn("readyz check failed", zap.Any("checks", results))
		c.JSON(http.StatusServiceUnavailable, v1.Response{
			Code:    v1.CodeFor(v1.ErrQueueFull),
			Message: "not ready",
			Data: v1.ReadyzResponse{
				Status: "not ready",
				Checks: results,
			},
		})
		return
	}

	respondOK(c, v1.ReadyzResponse{
		Status: "ready",
		Checks: results,
	})
}
