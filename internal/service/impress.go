package service

import (
	"context"

	v1 "github.com/goconv/goconv/api/v1"
)

func (s *ConverterService) convertImpress(ctx context.Context, fileData []byte, source, target string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	if !hasDirectTarget(CategoryImpress, target) {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "impress cannot convert to " + target}
	}

	if isImageTarget(target) {
		return s.convertToImage(ctx, fileData, source, target, CategoryImpress, req, outDir, stem)
	}
	if source == "html" || source == "xhtml" {
		if target == "pptx" {
			return s.pandoc.Convert(ctx, fileData, "html", "pptx", s.lo, outDir, stem)
		}
		workDir, err := NewWorkDir(s.cfg.GetString("libreoffice.tmp_dir"))
		if err != nil {
			return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
		}
		defer mustRemoveAll(workDir)
		slides, err := s.pandoc.Convert(ctx, fileData, "html", "pptx", s.lo, workDir, stem)
		if err != nil {
			return nil, err
		}
		fileData, err = readFileBytes(slides.Path)
		if err != nil {
			return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
		}
		source = "pptx"
	}

	filter, ok := GetFilter(CategoryImpress, target)
	if !ok {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "no impress filter for " + target}
	}

	bundleAssets := req != nil && req.BundleAssets
	if target == "html" {
		bundleAssets = true
	}
	return s.loConvert(ctx, fileData, source, target, filter, outDir, stem, bundleAssets)
}
