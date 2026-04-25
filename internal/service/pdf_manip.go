package service

import (
	"context"
	"os"
	"path/filepath"
	"strings"

	v1 "github.com/goconv/goconv/api/v1"
)

// convertPDF handles PDF as source format.
func (s *ConverterService) convertPDF(ctx context.Context, fileData []byte, source, target string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	switch target {
	case "png", "jpg", "jpeg", "webp":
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
	format := req.Format
	if format == "" {
		format = "png"
	}

	spec := strings.TrimSpace(req.Pages)
	var assets []Asset
	var err error
	if spec == "" || spec == "all" {
		assets, err = s.pdfTool.RenderAllPages(ctx, fileData, dpi, format, outDir)
	} else {
		pages := ParsePages(spec, 0)
		if len(pages) == 0 {
			return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "no pages to render"}
		}
		assets, err = s.pdfTool.RenderPages(ctx, fileData, pages, dpi, format, outDir)
	}
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	return toV1Assets(assets), nil
}

// PDFSplit splits a PDF by page ranges into outDir.
func (s *ConverterService) PDFSplit(ctx context.Context, fileData []byte, req *v1.PDFSplitRequest, outDir string) ([]v1.Asset, error) {
	if err := ensureDir(outDir); err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	if err := s.acquireSem(ctx); err != nil {
		return nil, err
	}
	defer s.releaseSem()

	assets, err := s.pdfTool.SplitPDF(ctx, fileData, req.Ranges, outDir)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	return toV1Assets(assets), nil
}

// PDFMerge merges multiple PDF files into outDir, returning the final asset.
func (s *ConverterService) PDFMerge(ctx context.Context, pdfDatas [][]byte, outDir, outName string) (*v1.Asset, error) {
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
