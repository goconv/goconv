package handler

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	v1 "github.com/goconv/goconv/api/v1"
	"github.com/goconv/goconv/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

type PDFHandler struct {
	converter *service.ConverterService
	cfg       *viper.Viper
	logger    *zap.Logger
}

func NewPDFHandler(converter *service.ConverterService, cfg *viper.Viper, logger *zap.Logger) *PDFHandler {
	return &PDFHandler{converter: converter, cfg: cfg, logger: logger}
}

// Pages godoc
//
//	@Summary		Render PDF pages
//	@Description	Render selected PDF pages into images and return download URLs for each rendered page.
//	@Tags			pdf
//	@Accept			mpfd
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			file	formData	file	true	"PDF file"
//	@Param			pages	formData	string	false	"Page selection, e.g. 1,3,5-7 or all"
//	@Param			format	formData	string	false	"Image format, e.g. png or jpg"
//	@Param			dpi		formData	int		false	"Render DPI"
//	@Success		200		{object}	v1.Response{data=v1.AssetsResponse}
//	@Failure		400		{object}	v1.Response
//	@Failure		401		{object}	v1.Response
//	@Failure		413		{object}	v1.Response
//	@Failure		500		{object}	v1.Response
//	@Failure		503		{object}	v1.Response
//	@Failure		504		{object}	v1.Response
//	@Router			/v1/pdf/pages [post]
func (h *PDFHandler) Pages(c *gin.Context) {
	fileData, _, err := h.readFile(c)
	if err != nil {
		return
	}

	pages := c.DefaultPostForm("pages", "all")
	format := c.DefaultPostForm("format", "png")
	dpi := 0
	if d := c.PostForm("dpi"); d != "" {
		var parseErr error
		dpi, parseErr = strconv.Atoi(strings.TrimSpace(d))
		if parseErr != nil || dpi < 0 {
			respondError(c, v1.ErrInvalidRequest, "invalid 'dpi'", "")
			return
		}
	}

	req := &v1.PDFPagesRequest{
		Pages:  pages,
		Format: format,
		DPI:    dpi,
	}

	jobDir, _, err := newJobDir(h.cfg)
	if err != nil {
		respondError(c, v1.ErrInternal, err.Error(), "")
		return
	}

	assets, err := h.converter.PDFPages(c.Request.Context(), fileData, req, jobDir)
	if err != nil {
		handleConvertError(c, err)
		return
	}

	respAssets := assetResponses(c, h.cfg, assets)
	resp := v1.AssetsResponse{Assets: respAssets}
	if len(respAssets) > 0 {
		resp.URL = respAssets[0].URL
	}

	respondOK(c, resp)
}

// Split godoc
//
//	@Summary		Split PDF
//	@Description	Split a PDF into multiple files by page ranges and return download URLs for each produced file.
//	@Tags			pdf
//	@Accept			mpfd
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			file	formData	file	true	"PDF file"
//	@Param			ranges	formData	string	true	"Page ranges, e.g. 1-3,4-6"
//	@Success		200		{object}	v1.Response{data=v1.AssetsResponse}
//	@Failure		400		{object}	v1.Response
//	@Failure		401		{object}	v1.Response
//	@Failure		413		{object}	v1.Response
//	@Failure		500		{object}	v1.Response
//	@Failure		503		{object}	v1.Response
//	@Failure		504		{object}	v1.Response
//	@Router			/v1/pdf/split [post]
func (h *PDFHandler) Split(c *gin.Context) {
	fileData, _, err := h.readFile(c)
	if err != nil {
		return
	}

	ranges := c.PostForm("ranges")
	if ranges == "" {
		respondError(c, v1.ErrInvalidRequest, "missing 'ranges'", "")
		return
	}

	req := &v1.PDFSplitRequest{Ranges: ranges}

	jobDir, _, err := newJobDir(h.cfg)
	if err != nil {
		respondError(c, v1.ErrInternal, err.Error(), "")
		return
	}

	assets, err := h.converter.PDFSplit(c.Request.Context(), fileData, req, jobDir)
	if err != nil {
		handleConvertError(c, err)
		return
	}

	respAssets := assetResponses(c, h.cfg, assets)
	resp := v1.AssetsResponse{Assets: respAssets}
	if len(respAssets) > 0 {
		resp.URL = respAssets[0].URL
	}
	respondOK(c, resp)
}

// Merge godoc
//
//	@Summary		Merge PDFs
//	@Description	Merge multiple uploaded PDF files into a single PDF and return a download URL for the resulting file.
//	@Tags			pdf
//	@Accept			mpfd
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			files	formData	file	true	"PDF files uploaded with repeated files fields"
//	@Param			order	formData	string	false	"Optional merge order, e.g. 2,0,1"
//	@Success		200		{object}	v1.Response{data=v1.ContentResponse}
//	@Failure		400		{object}	v1.Response
//	@Failure		401		{object}	v1.Response
//	@Failure		500		{object}	v1.Response
//	@Failure		503		{object}	v1.Response
//	@Failure		504		{object}	v1.Response
//	@Router			/v1/pdf/merge [post]
func (h *PDFHandler) Merge(c *gin.Context) {
	form, err := c.MultipartForm()
	if err != nil {
		respondError(c, v1.ErrInvalidRequest, "invalid multipart form", "")
		return
	}

	files := form.File["files"]
	if len(files) < 2 {
		respondError(c, v1.ErrInvalidRequest, "at least 2 PDF files required", "")
		return
	}

	order := c.PostForm("order")
	indices := make([]int, len(files))
	for i := range indices {
		indices[i] = i
	}
	if order != "" {
		parts := strings.Split(order, ",")
		if len(parts) != len(files) {
			respondError(c, v1.ErrInvalidRequest, "merge order must contain every file exactly once", "")
			return
		}
		newIndices := make([]int, 0, len(parts))
		seen := make(map[int]struct{}, len(parts))
		for _, p := range parts {
			idx, err := strconv.Atoi(strings.TrimSpace(p))
			if err != nil || idx < 0 || idx >= len(files) {
				respondError(c, v1.ErrInvalidRequest, "merge order contains an invalid file index", "")
				return
			}
			if _, duplicate := seen[idx]; duplicate {
				respondError(c, v1.ErrInvalidRequest, "merge order contains a duplicate file index", "")
				return
			}
			seen[idx] = struct{}{}
			newIndices = append(newIndices, idx)
		}
		indices = newIndices
	}

	var pdfDatas [][]byte
	maxSize := h.cfg.GetInt64("limits.max_file_size")
	for _, idx := range indices {
		if files[idx].Size > maxSize {
			respondError(c, v1.ErrFileTooLarge, "file exceeds maximum size", "")
			return
		}
		f, err := files[idx].Open()
		if err != nil {
			respondError(c, v1.ErrInvalidRequest, "failed to open file", "")
			return
		}
		data, err := readCapped(f, maxSize)
		f.Close()
		if err != nil {
			if errors.Is(err, errFileTooLarge) {
				respondError(c, v1.ErrFileTooLarge, "file exceeds maximum size", "")
				return
			}
			respondError(c, v1.ErrInternal, "failed to read file", "")
			return
		}
		pdfDatas = append(pdfDatas, data)
	}

	jobDir, _, err := newJobDir(h.cfg)
	if err != nil {
		respondError(c, v1.ErrInternal, err.Error(), "")
		return
	}

	asset, err := h.converter.PDFMerge(c.Request.Context(), pdfDatas, jobDir, "merged.pdf")
	if err != nil {
		handleConvertError(c, err)
		return
	}

	respondOK(c, v1.ContentResponse{
		Format:      "pdf",
		URL:         buildDownloadURL(c, h.cfg, asset.Path),
		ContentType: asset.ContentType,
	})
}

// Compress godoc
//
//	@Summary		Compress PDF
//	@Description	Compress a PDF using the configured Ghostscript quality profile and return a download URL for the compressed file.
//	@Tags			pdf
//	@Accept			mpfd
//	@Produce		json
//	@Security		ApiKeyAuth
//	@Param			file	formData	file	true	"PDF file"
//	@Param			quality	formData	string	false	"Compression quality: screen, ebook, printer, prepress"
//	@Success		200		{object}	v1.Response{data=v1.ContentResponse}
//	@Failure		400		{object}	v1.Response
//	@Failure		401		{object}	v1.Response
//	@Failure		413		{object}	v1.Response
//	@Failure		500		{object}	v1.Response
//	@Failure		503		{object}	v1.Response
//	@Failure		504		{object}	v1.Response
//	@Router			/v1/pdf/compress [post]
func (h *PDFHandler) Compress(c *gin.Context) {
	fileData, inputFileName, err := h.readFile(c)
	if err != nil {
		return
	}

	quality := c.DefaultPostForm("quality", "ebook")

	jobDir, _, err := newJobDir(h.cfg)
	if err != nil {
		respondError(c, v1.ErrInternal, err.Error(), "")
		return
	}

	stem := strings.TrimSuffix(filepath.Base(inputFileName), filepath.Ext(inputFileName))
	if stem == "" {
		stem = "compressed"
	}
	outName := stem + ".pdf"

	asset, err := h.converter.PDFCompress(c.Request.Context(), fileData, quality, jobDir, outName)
	if err != nil {
		handleConvertError(c, err)
		return
	}

	respondOK(c, v1.ContentResponse{
		Format:      "pdf",
		URL:         buildDownloadURL(c, h.cfg, asset.Path),
		ContentType: asset.ContentType,
	})
}

func (h *PDFHandler) readFile(c *gin.Context) ([]byte, string, error) {
	file, header, err := uploadedFile(c)
	if err != nil {
		respondError(c, v1.ErrInvalidRequest, "missing 'file' field", "")
		return nil, "", err
	}
	defer file.Close()

	maxSize := h.cfg.GetInt64("limits.max_file_size")
	if header.Size > maxSize {
		respondError(c, v1.ErrFileTooLarge, "file exceeds maximum size", "")
		return nil, "", errors.New("file exceeds maximum size")
	}

	data, err := readCapped(file, maxSize)
	if err != nil {
		if errors.Is(err, errFileTooLarge) {
			respondError(c, v1.ErrFileTooLarge, "file exceeds maximum size", "")
			return nil, "", err
		}
		respondError(c, v1.ErrInternal, "failed to read file", "")
		return nil, "", err
	}

	return data, header.Filename, nil
}
