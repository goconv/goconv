package service

import (
	"context"
	"os"

	v1 "github.com/goconv/goconv/api/v1"
)

var drawTargets = map[string]bool{
	"odg": true, "svg": true, "pdf": true, "png": true, "jpg": true, "jpeg": true, "html": true,
}

func (s *ConverterService) convertDraw(ctx context.Context, fileData []byte, source, target string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	if !drawTargets[target] {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "draw cannot convert to " + target}
	}

	if isImageTarget(target) {
		return s.convertToImage(ctx, fileData, source, target, CategoryDraw, req, outDir, stem)
	}
	if target == "html" {
		return s.convertViaPDFToHTML(ctx, fileData, source, CategoryDraw, outDir, stem)
	}

	filter, ok := GetFilter(CategoryDraw, target)
	if !ok {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "no draw filter for " + target}
	}

	return s.loConvert(ctx, fileData, source, target, filter, outDir, stem, false)
}

func (s *ConverterService) convertViaPDFToHTML(ctx context.Context, fileData []byte, source string, category Category, outDir, stem string) (*v1.ConvertResult, error) {
	pdfFilter, ok := GetFilter(category, "pdf")
	if !ok {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "no pdf filter for " + string(category)}
	}

	loResult, err := s.lo.Convert(ctx, fileData, source, pdfFilter)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	defer loResult.Cleanup()

	pdfData, err := os.ReadFile(loResult.MainFile)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}

	return s.pdfToHTML(ctx, pdfData, outDir, stem)
}
