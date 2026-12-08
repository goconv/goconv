package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	v1 "github.com/goconv/goconv/api/v1"
)

// convertPDF handles PDF as source format.
func (s *ConverterService) convertPDF(ctx context.Context, fileData []byte, source, target string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	switch target {
	case "png", "jpg":
		return s.renderPDFAsImages(ctx, fileData, target, req, outDir, stem)

	case "html":
		return s.pdfToHTML(ctx, fileData, outDir, stem)

	default:
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "PDF cannot convert to " + target}
	}
}

// pdfToHTML writes the HTML (and any companion assets) into outDir.
func (s *ConverterService) pdfToHTML(ctx context.Context, fileData []byte, outDir, stem string) (*v1.ConvertResult, error) {
	stageDir, err := NewWorkDir(s.cfg.GetString("libreoffice.tmp_dir"))
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	defer mustRemoveAll(stageDir)

	htmlPath, assets, err := s.pdfTool.ConvertToHTML(ctx, fileData, stageDir)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}

	finalHTML, err := promoteFile(htmlPath, outDir, stem+".html")
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}

	result := &v1.ConvertResult{
		Format:      "html",
		Path:        finalHTML,
		ContentType: "text/html; charset=utf-8",
		Meta:        v1.Meta{Quality: "lossy"},
	}

	for _, asset := range assets {
		assetPath, pErr := promoteFile(asset.Path, outDir, asset.Name)
		if pErr != nil {
			continue
		}
		result.Assets = append(result.Assets, v1.Asset{
			Name:        filepath.Base(assetPath),
			ContentType: asset.ContentType,
			Path:        assetPath,
		})
	}

	return result, nil
}

// PDFPages renders specific pages of a PDF into outDir.
func (s *ConverterService) PDFPages(ctx context.Context, fileData []byte, req *v1.PDFPagesRequest, outDir string) ([]v1.Asset, error) {
	if req == nil {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "pdf pages request is required"}
	}
	format, err := normalizeRenderFormat(req.Format)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: err.Error()}
	}
	if req.DPI < 0 {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "dpi cannot be negative"}
	}
	spec := strings.TrimSpace(req.Pages)
	var pages []int
	if spec != "" && spec != "all" {
		pages, err = ParsePagesStrict(spec, 0)
		if err != nil || len(pages) == 0 {
			if err == nil {
				err = fmt.Errorf("no pages selected")
			}
			return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: err.Error()}
		}
	}
	if err := ensureDir(outDir); err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	if err := s.acquireSem(ctx); err != nil {
		return nil, err
	}
	defer s.releaseSem()

	dpi := req.DPI
	if dpi == 0 {
		dpi = s.cfg.GetInt("pdftools.default_image_dpi")
	}
	var assets []Asset
	var renderErr error
	if spec == "" || spec == "all" {
		assets, renderErr = s.pdfTool.RenderAllPages(ctx, fileData, dpi, format, outDir)
	} else {
		assets, renderErr = s.pdfTool.RenderPages(ctx, fileData, pages, dpi, format, outDir)
	}
	if renderErr != nil {
		if errors.Is(renderErr, errPDFPageOutOfRange) {
			return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: renderErr.Error()}
		}
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: renderErr.Error()}
	}
	if len(assets) == 0 {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: "no PDF pages were rendered"}
	}
	return toV1Assets(assets), nil
}

// PDFSplit splits a PDF by page ranges into outDir.
func (s *ConverterService) PDFSplit(ctx context.Context, fileData []byte, req *v1.PDFSplitRequest, outDir string) ([]v1.Asset, error) {
	if req == nil || strings.TrimSpace(req.Ranges) == "" {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "pdf split ranges are required"}
	}
	for _, pageRange := range strings.Split(req.Ranges, ",") {
		pageRange = strings.TrimSpace(pageRange)
		pages, err := ParsePagesStrict(pageRange, 0)
		if err != nil || len(pages) == 0 {
			if err == nil {
				err = fmt.Errorf("empty page range")
			}
			return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "invalid pdf split range: " + err.Error()}
		}
	}
	if err := ensureDir(outDir); err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	if err := s.acquireSem(ctx); err != nil {
		return nil, err
	}
	defer s.releaseSem()

	assets, err := s.pdfTool.SplitPDF(ctx, fileData, req.Ranges, outDir)
	if err != nil {
		var conversionErr *ConvertError
		if errors.As(err, &conversionErr) {
			return nil, conversionErr
		}
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	if len(assets) == 0 {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: "no PDF files were split"}
	}
	return toV1Assets(assets), nil
}

// PDFMerge merges multiple PDF files into outDir, returning the final asset.
func (s *ConverterService) PDFMerge(ctx context.Context, pdfDatas [][]byte, outDir, outName string) (*v1.Asset, error) {
	if len(pdfDatas) < 2 {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "at least two PDF files are required"}
	}
	if err := ensureDir(outDir); err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	if err := s.acquireSem(ctx); err != nil {
		return nil, err
	}
	defer s.releaseSem()

	path, err := s.pdfTool.MergePDF(ctx, pdfDatas, outDir, outName)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	return &v1.Asset{
		Name:        filepath.Base(path),
		ContentType: "application/pdf",
		Path:        path,
	}, nil
}

// PDFCompress compresses a PDF into outDir, returning the final asset.
func (s *ConverterService) PDFCompress(ctx context.Context, fileData []byte, quality, outDir, outName string) (*v1.Asset, error) {
	quality = strings.ToLower(strings.TrimSpace(quality))
	if quality != "" && quality != "screen" && quality != "ebook" && quality != "printer" && quality != "prepress" {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "invalid PDF compression quality"}
	}
	if err := ensureDir(outDir); err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	if err := s.acquireSem(ctx); err != nil {
		return nil, err
	}
	defer s.releaseSem()

	path, err := s.pdfTool.CompressPDF(ctx, fileData, quality, outDir, outName)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	return &v1.Asset{
		Name:        filepath.Base(path),
		ContentType: "application/pdf",
		Path:        path,
	}, nil
}

func readFileBytes(path string) ([]byte, error) {
	return os.ReadFile(path)
}

func toV1Assets(in []Asset) []v1.Asset {
	out := make([]v1.Asset, len(in))
	for i, a := range in {
		out[i] = v1.Asset{Name: a.Name, ContentType: a.ContentType, Path: a.Path}
	}
	return out
}
