package service

import (
	"context"

	v1 "github.com/goconv/goconv/api/v1"
)

var impressTargets = map[string]bool{
	"pptx": true, "ppt": true, "odp": true,
	"html": true, "pdf": true,
	"png": true, "jpg": true, "jpeg": true, "svg": true,
}

func (s *ConverterService) convertImpress(ctx context.Context, fileData []byte, source, target string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	if !impressTargets[target] {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "impress cannot convert to " + target}
	}

	if isImageTarget(target) {
		return s.convertToImage(ctx, fileData, source, target, CategoryImpress, req, outDir, stem)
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
