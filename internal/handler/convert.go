package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	v1 "github.com/goconv/goconv/api/v1"
	"github.com/goconv/goconv/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// respondOK writes a successful `{code:0, message, data}` envelope.
func respondOK(c *gin.Context, data interface{}) {
	v1.HandleSuccess(c, data)
}

// respondError writes an error envelope whose numeric code is derived from
// base (a predefined v1 error), the HTTP status mirrors base, and the custom
// message overrides the predefined one so callers can attach contextual info.
// The optional stderr is surfaced in data for debugging.
func respondError(c *gin.Context, base error, message, stderr string) {
	var data interface{}
	if stderr != "" {
		data = map[string]string{"stderr": stderr}
	}
	c.JSON(v1.HTTPStatusForError(base), v1.Response{
		Code:    v1.CodeFor(base),
		Message: message,
		Data:    ensureData(data),
	})
}

// ensureData mirrors v1.HandleSuccess's behaviour: never emit `null` for the
// data field, use an empty object instead.
func ensureData(data interface{}) interface{} {
	if data == nil {
		return map[string]interface{}{}
	}
	return data
}

type ConvertHandler struct {
	converter *service.ConverterService
	cfg       *viper.Viper
	logger    *zap.Logger
}

func NewConvertHandler(converter *service.ConverterService, cfg *viper.Viper, logger *zap.Logger) *ConvertHandler {
	return &ConvertHandler{converter: converter, cfg: cfg, logger: logger}
}

// Convert godoc
//
//	@Summary		Convert file
//	@Description	Convert an uploaded document or image into another supported format and return a download URL for the generated artifact.
//	@Tags			convert
//	@Accept			mpfd
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			file			formData	file	true	"Source file"
//	@Param			target_format	formData	string	true	"Target format"
//	@Param			source_format	formData	string	false	"Override source format"
//	@Param			bundle_assets	formData	boolean	false	"Bundle generated assets for HTML/XHTML outputs"
//	@Param			csv_options		formData	string	false	"JSON encoded CSV options"
//	@Param			pdf_options		formData	string	false	"JSON encoded PDF options"
//	@Param			image_options	formData	string	false	"JSON encoded image options"
//	@Param			sheet			formData	string	false	"JSON encoded sheet selector"
//	@Success		200				{object}	v1.Response{data=v1.ConvertResponse}
//	@Failure		400				{object}	v1.Response
//	@Failure		401				{object}	v1.Response
//	@Failure		413				{object}	v1.Response
//	@Failure		500				{object}	v1.Response
//	@Failure		503				{object}	v1.Response
//	@Failure		504				{object}	v1.Response
//	@Router			/v1/convert [post]
func (h *ConvertHandler) Convert(c *gin.Context) {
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

	targetFormat := formValue(c, "target_format", "targetFormat", "target", "format")
	if targetFormat == "" {
		respondError(c, v1.ErrInvalidRequest, "missing 'target_format'", "")
		return
	}

	bundleAssets, err := formBool(c, true, "bundle_assets", "bundleAssets")
	if err != nil {
		respondError(c, v1.ErrInvalidRequest, err.Error(), "")
		return
	}
	req := &v1.ConvertRequest{
		SourceFormat: formValue(c, "source_format", "sourceFormat"),
		TargetFormat: targetFormat,
		BundleAssets: bundleAssets,
	}

	if csvOpt := formValue(c, "csv_options", "csvOptions"); csvOpt != "" {
		var opts v1.CSVOptions
		if err := decodeJSONOption(csvOpt, &opts); err != nil {
			respondError(c, v1.ErrInvalidRequest, fmt.Sprintf("invalid csv_options: %v", err), "")
			return
		}
		req.CSVOptions = &opts
	}
	if pdfOpt := formValue(c, "pdf_options", "pdfOptions"); pdfOpt != "" {
		var opts v1.PDFOptions
		if err := decodeJSONOption(pdfOpt, &opts); err != nil {
			respondError(c, v1.ErrInvalidRequest, fmt.Sprintf("invalid pdf_options: %v", err), "")
			return
		}
		req.PDFOptions = &opts
	}
	if imgOpt := formValue(c, "image_options", "imageOptions"); imgOpt != "" {
		var opts v1.ImageOptions
		if err := decodeJSONOption(imgOpt, &opts); err != nil {
			respondError(c, v1.ErrInvalidRequest, fmt.Sprintf("invalid image_options: %v", err), "")
			return
		}
		req.ImageOptions = &opts
	}
	if sheetOpt := formValue(c, "sheet", "sheetSelector"); sheetOpt != "" {
		var opts v1.SheetSelector
		if err := decodeJSONOption(sheetOpt, &opts); err != nil {
			respondError(c, v1.ErrInvalidRequest, fmt.Sprintf("invalid sheet: %v", err), "")
			return
		}
		req.Sheet = &opts
	}

	jobDir, _, err := newJobDir(h.cfg)
	if err != nil {
		respondError(c, v1.ErrInternal, err.Error(), "")
		return
	}

	result, err := h.converter.Convert(c.Request.Context(), fileData, header.Filename, req, jobDir)
	if err != nil {
		handleConvertError(c, err)
		return
	}

	respondOK(c, v1.ConvertResponse{
		Format:      result.Format,
		URL:         buildDownloadURL(c, h.cfg, result.Path),
		ContentType: result.ContentType,
		Assets:      assetResponses(c, h.cfg, result.Assets),
		Meta:        result.Meta,
	})
}

func decodeJSONOption(raw string, destination any) error {
	if strings.TrimSpace(raw) == "null" {
		return errors.New("option value must be a JSON object")
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("multiple JSON values are not allowed")
		}
		return err
	}
	return nil
}

func handleConvertError(c *gin.Context, err error) {
	if ce, ok := err.(*service.ConvertError); ok {
		v1.HandleError(c, ce.HTTPStatus(), ce, nil)
		return
	}
	v1.HandleError(c, http.StatusInternalServerError, err, nil)
}
