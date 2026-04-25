package service

import (
	"context"

	v1 "github.com/goconv/goconv/api/v1"
)

var writerTargets = map[string]bool{
	"docx": true, "doc": true, "odt": true, "rtf": true, "txt": true,
	"html": true, "xhtml": true, "pdf": true, "epub": true,
	"md": true, "png": true, "jpg": true, "jpeg": true,
}

func (s *ConverterService) convertWriter(ctx context.Context, fileData []byte, source, target string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	if !writerTargets[target] {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "writer cannot convert to " + target}
	}

	if target == "md" {
		return s.writerToMd(ctx, fileData, source, outDir, stem)
	}
	if source == "md" {
		return s.pandoc.Convert(ctx, fileData, source, target, s.lo, outDir, stem)
	}

	if isImageTarget(target) {
		return s.convertToImage(ctx, fileData, source, target, CategoryWriter, req, outDir, stem)
	}

	filter, ok := GetFilter(CategoryWriter, target)
	if !ok {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "no writer filter for " + target}
	}

	bundleAssets := req != nil && req.BundleAssets
	if target == "xhtml" || target == "html" {
		bundleAssets = true
	}

	return s.loConvert(ctx, fileData, source, target, filter, outDir, stem, bundleAssets)
}

// writerToMd chains source → xhtml (via LibreOffice) → md (via pandoc).
func (s *ConverterService) writerToMd(ctx context.Context, fileData []byte, source, outDir, stem string) (*v1.ConvertResult, error) {
	filter, ok := GetFilter(CategoryWriter, "xhtml")
	if !ok {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: "no xhtml filter for writer"}
	}

	loResult, err := s.lo.Convert(ctx, fileData, source, filter)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	defer loResult.Cleanup()

	xhtmlData, err := readFileBytes(loResult.MainFile)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}

	return s.pandoc.Convert(ctx, xhtmlData, "html", "md", s.lo, outDir, stem)
}
