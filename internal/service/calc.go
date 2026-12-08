package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	v1 "github.com/goconv/goconv/api/v1"
)

func (s *ConverterService) convertCalc(ctx context.Context, fileData []byte, source, target string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	if req == nil {
		req = &v1.ConvertRequest{}
	}
	if !hasDirectTarget(CategoryCalc, target) {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "calc cannot convert to " + target}
	}

	if source == "json" {
		return s.convertFromJSON(ctx, fileData, target, req, outDir, stem)
	}
	if target == "json" {
		return s.convertCalcToJSON(ctx, fileData, source, req, outDir, stem)
	}

	if isImageTarget(target) {
		return s.convertToImage(ctx, fileData, source, target, CategoryCalc, req, outDir, stem)
	}

	if IsCSVTarget(target) && req.Sheet == nil && req.CSVOptions != nil && req.CSVOptions.SplitSheets {
		return s.calcSplitSheets(ctx, fileData, source, target, req, outDir, stem)
	}

	var filter string
	if IsCSVTarget(target) {
		if target == "tsv" {
			enc := "76"
			if req.CSVOptions != nil && req.CSVOptions.Encoding != "" {
				enc = req.CSVOptions.Encoding
			}
			filter = BuildTSVFilter(enc)
		} else {
			delim := ","
			quote := "\""
			enc := "76"
			if req.CSVOptions != nil {
				if req.CSVOptions.Delimiter != "" {
					delim = req.CSVOptions.Delimiter
				}
				if req.CSVOptions.Quote != "" {
					quote = req.CSVOptions.Quote
				}
				if req.CSVOptions.Encoding != "" {
					enc = req.CSVOptions.Encoding
				}
			}
			filter = BuildCSVFilter(delim, quote, enc)
		}
		sheetIndex := 0
		if req.Sheet != nil {
			workbook, err := s.readTabularWorkbook(ctx, fileData, source, req)
			if err != nil {
				return nil, err
			}
			selected, err := workbook.selectSheet(req.Sheet)
			if err != nil {
				return nil, err
			}
			for i, sheet := range workbook.Sheets {
				if sheet.Name == selected.Name {
					sheetIndex = i + 1
					break
				}
			}
		}
		filter = strings.TrimSuffix(filter, "-1") + strconv.Itoa(sheetIndex)
	} else {
		var ok bool
		filter, ok = GetFilter(CategoryCalc, target)
		if !ok {
			return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "no calc filter for " + target}
		}
	}

	bundleAssets := req.BundleAssets
	if target == "html" {
		bundleAssets = true
	}
	var inputFilter string
	switch source {
	case "html", "xhtml":
		inputFilter = "HTML (StarCalc)"
	case "tsv":
		inputFilter = "Text - txt - csv (StarCalc):9,34,76,1"
	}
	return s.loConvertArtifact(ctx, fileData, source, target, filter, outDir, stem, bundleAssets, inputFilter)
}

// calcSplitSheets splits xlsx into per-sheet files, then converts each to CSV/TSV.
func (s *ConverterService) calcSplitSheets(ctx context.Context, fileData []byte, source, target string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	if source != "xlsx" && source != "xlsm" && source != "xls" {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "split_sheets only supported for xlsx/xlsm/xls source"}
	}
	if source == "xls" {
		converted, err := s.lo.Convert(ctx, fileData, source, calcFilters["xlsx"])
		if err != nil {
			return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
		}
		defer converted.Cleanup()
		fileData, err = readFileBytes(converted.MainFile)
		if err != nil {
			return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
		}
		source = "xlsx"
	}

	tmpDir, err := NewWorkDir(s.cfg.GetString("libreoffice.tmp_dir"))
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	defer mustRemoveAll(tmpDir)

	inputPath := filepath.Join(tmpDir, "input."+source)
	if err := os.WriteFile(inputPath, fileData, 0o600); err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}

	sheetsDir := filepath.Join(tmpDir, "sheets")
	sheetFiles, err := SplitXlsxSheets(inputPath, sheetsDir)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("split sheets: %v", err)}
	}

	ct := "text/csv; charset=utf-8"
	if target == "tsv" {
		ct = "text/tab-separated-values; charset=utf-8"
	}

	var filter string
	if target == "tsv" {
		enc := "76"
		if req != nil && req.CSVOptions != nil && req.CSVOptions.Encoding != "" {
			enc = req.CSVOptions.Encoding
		}
		filter = BuildTSVFilter(enc)
	} else {
		delim := ","
		quote := "\""
		enc := "76"
		if req != nil && req.CSVOptions != nil {
			if req.CSVOptions.Delimiter != "" {
				delim = req.CSVOptions.Delimiter
			}
			if req.CSVOptions.Quote != "" {
				quote = req.CSVOptions.Quote
			}
			if req.CSVOptions.Encoding != "" {
				enc = req.CSVOptions.Encoding
			}
		}
		filter = BuildCSVFilter(delim, quote, enc)
	}

	var assets []v1.Asset
	filter = strings.TrimSuffix(filter, "-1") + "0"
	sheetNames := make([]string, 0, len(sheetFiles))
	for name := range sheetFiles {
		sheetNames = append(sheetNames, name)
	}
	sort.Strings(sheetNames)
	for _, sheetName := range sheetNames {
		sheetPath := sheetFiles[sheetName]
		sheetData, readErr := os.ReadFile(sheetPath)
		if readErr != nil {
			continue
		}

		loResult, loErr := s.lo.Convert(ctx, sheetData, "xlsx", filter)
		if loErr != nil {
			continue
		}
		finalName := sanitizeOutputName(sheetName) + "." + target
		finalPath, pErr := promoteFile(loResult.MainFile, outDir, finalName)
		loResult.Cleanup()
		if pErr != nil {
			continue
		}

		assets = append(assets, v1.Asset{
			Name:        filepath.Base(finalPath),
			ContentType: ct,
			Path:        finalPath,
		})
	}

	if len(assets) == 0 {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: "no sheets were converted"}
	}

	return &v1.ConvertResult{
		Format:      target,
		Path:        assets[0].Path,
		ContentType: ct,
		Assets:      assets,
		Meta:        v1.Meta{Quality: "lossless"},
	}, nil
}
