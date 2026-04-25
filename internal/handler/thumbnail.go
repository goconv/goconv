package handler

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	v1 "github.com/goconv/goconv/api/v1"
	"github.com/goconv/goconv/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

type ThumbnailHandler struct {
	converter *service.ConverterService
	cfg       *viper.Viper
	logger    *zap.Logger
}

func NewThumbnailHandler(converter *service.ConverterService, cfg *viper.Viper, logger *zap.Logger) *ThumbnailHandler {
	return &ThumbnailHandler{converter: converter, cfg: cfg, logger: logger}
}

// Thumbnail godoc
//
//	@Summary		Generate thumbnail
//	@Description	Generate a preview thumbnail for an uploaded file and return a download URL for the generated image.
//	@Tags			thumbnail
//	@Accept			mpfd
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			file	formData	file	true	"Source file"
//	@Param			format	formData	string	false	"Thumbnail format, e.g. png or jpg"
//	@Param			width	formData	int		false	"Target width"
//	@Param			height	formData	int		false	"Target height"
//	@Success		200		{object}	v1.Response{data=v1.ThumbnailResponse}
//	@Failure		400		{object}	v1.Response
//	@Failure		401		{object}	v1.Response
//	@Failure		413		{object}	v1.Response
//	@Failure		500		{object}	v1.Response
//	@Failure		503		{object}	v1.Response
//	@Failure		504		{object}	v1.Response
//	@Router			/v1/thumbnail [post]
func (h *ThumbnailHandler) Thumbnail(c *gin.Context) {
	file, header, err := uploadedFile(c)
	if err != nil {
		respondError(c, v1.ErrInvalidRequest, "missing 'file' field", "")
		return
	}
	defer file.Close()

	maxSize := h.cfg.GetInt64("limits.max_file_size")
	if header.Size > maxSize {
		respondError(c, v1.ErrFileTooLarge, "file exceeds maximum size", "")
		return
	}

	fileData, err := readCapped(file, maxSize)
	if err != nil {
		if errors.Is(err, errFileTooLarge) {
			respondError(c, v1.ErrFileTooLarge, "file exceeds maximum size", "")
			return
		}
		respondError(c, v1.ErrInternal, "failed to read file", "")
		return
	}

	const maxThumbnailSide = 10000
	parseSide := func(field, raw string) (int, bool) {
		if raw == "" {
			return 0, true
		}
		v, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || v < 0 || v > maxThumbnailSide {
			respondError(c, v1.ErrInvalidRequest,
				fmt.Sprintf("invalid %s (expected 0..%d)", field, maxThumbnailSide), "")
			return 0, false
		}
		return v, true
	}
	width, ok := parseSide("width", c.PostForm("width"))
	if !ok {
		return
	}
	height, ok := parseSide("height", c.PostForm("height"))
	if !ok {
		return
	}
	format := c.DefaultPostForm("format", "png")

	req := &v1.ThumbnailRequest{
		Width:  width,
		Height: height,
		Format: format,
	}

	jobDir, _, err := newJobDir(h.cfg)
	if err != nil {
		respondError(c, v1.ErrInternal, err.Error(), "")
		return
	}

	result, err := h.converter.Thumbnail(c.Request.Context(), fileData, header.Filename, req, jobDir)
	if err != nil {
		handleConvertError(c, err)
		return
	}

	respondOK(c, v1.ThumbnailResponse{
		Format:      result.Format,
		URL:         buildDownloadURL(c, h.cfg, result.Path),
		ContentType: result.ContentType,
		Meta:        result.Meta,
	})
}
