package handler

import (
	"github.com/goconv/goconv/internal/service"

	"github.com/gin-gonic/gin"
)

type FormatsHandler struct{}

func NewFormatsHandler() *FormatsHandler {
	return &FormatsHandler{}
}

// Formats godoc
//
//	@Summary		List supported formats
//	@Description	Return coarse category groupings plus the exact source->target matrix.
//	@Tags			formats
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Success		200	{object}	v1.Response{data=v1.FormatsInfo}
//	@Failure		401	{object}	v1.Response
//	@Router			/v1/formats [get]
func (h *FormatsHandler) Formats(c *gin.Context) {
	respondOK(c, service.SupportedFormatsInfo())
}
