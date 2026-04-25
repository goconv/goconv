package handler

import (
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	v1 "github.com/goconv/goconv/api/v1"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// OutputsHandler serves conversion artifacts from the configured output
// directory. It is intentionally read-only and refuses any path that escapes
// the base output directory.
type OutputsHandler struct {
	cfg    *viper.Viper
	logger *zap.Logger
}

func NewOutputsHandler(cfg *viper.Viper, logger *zap.Logger) *OutputsHandler {
	return &OutputsHandler{cfg: cfg, logger: logger}
}

// Download godoc
//
//	@Summary		Download a generated artifact
//	@Description	Streams a file produced by an earlier conversion. The job identifier is the basename of the path returned by other endpoints.
//	@Tags			outputs
//	@Produce		application/octet-stream
//	@Security		ApiKeyAuth
//	@Param			job		path	string	true	"Job identifier"
//	@Param			file	path	string	true	"Artifact file name"
//	@Success		200		{file}	file
//	@Failure		400		{object}	v1.Response
//	@Failure		404		{object}	v1.Response
//	@Router			/v1/outputs/{job}/{file} [get]
func (h *OutputsHandler) Download(c *gin.Context) {
	job := strings.TrimSpace(c.Param("job"))
	name := strings.TrimSpace(c.Param("file"))
	if job == "" || name == "" ||
		strings.ContainsAny(job, "/\\") || job == "." || job == ".." {
		respondError(c, v1.ErrInvalidRequest, "invalid job or file parameter", "")
		return
	}
	if strings.ContainsAny(name, "/\\") || name == "." || name == ".." {
		respondError(c, v1.ErrInvalidRequest, "invalid file parameter", "")
		return
	}

	root := h.cfg.GetString("storage.output_dir")
	if root == "" {
		root = defaultConvertOutputDir
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		respondError(c, v1.ErrInternal, "resolve output dir", "")
		return
	}

	target := filepath.Clean(filepath.Join(absRoot, job, name))
	if !strings.HasPrefix(target, absRoot+string(filepath.Separator)) {
		respondError(c, v1.ErrInvalidRequest, "path escapes output root", "")
		return
	}

	c.Header("Cache-Control", "private, max-age=3600")
	c.Header("Content-Disposition", formatAttachmentDisposition(filepath.Base(target)))
	http.ServeFile(c.Writer, c.Request, target)
}

// formatAttachmentDisposition builds an RFC 6266 compliant Content-Disposition
// header that safely carries non-ASCII filenames. mime.FormatMediaType handles
// parameter quoting and RFC 5987 encoding of Unicode filenames.
func formatAttachmentDisposition(name string) string {
	if name == "" {
		return "attachment"
	}
	if v := mime.FormatMediaType("attachment", map[string]string{"filename": name}); v != "" {
		return v
	}
	// Fallback: strip control characters and quote-like bytes so we never emit
	// a header that could break framing when FormatMediaType refuses the input.
	safe := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	return `attachment; filename="` + safe + `"`
}
