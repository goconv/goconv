package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	v1 "github.com/goconv/goconv/api/v1"

	"github.com/xuri/excelize/v2"
)

type tabularWorkbook struct {
	Sheets []tabularSheet
}

type tabularSheet struct {
	Name    string
	Headers []string
	Rows    []map[string]any
}

func (s *ConverterService) convertCalcToJSON(ctx context.Context, fileData []byte, source string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	workbook, err := s.readTabularWorkbook(ctx, fileData, source, req)
	if err != nil {
		return nil, err
	}

	payload, err := marshalWorkbookJSON(workbook, req.Sheet)
	if err != nil {
		return nil, err
	}

	path, err := writeBytes(outDir, stem+".json", payload)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}

	return &v1.ConvertResult{
		Format:      "json",
		Path:        path,
		ContentType: "application/json; charset=utf-8",
		Meta:        v1.Meta{Quality: "lossless"},
	}, nil
}

func (s *ConverterService) convertFromJSON(ctx context.Context, fileData []byte, target string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	workbook, err := parseJSONWorkbook(fileData)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: fmt.Sprintf("parse json: %v", err)}
	}

	switch target {
	case "csv", "tsv":
		return convertJSONToDelimited(workbook, target, req, outDir, stem)
	case "xlsx":
		selected, err := workbookForWorkbookTarget(workbook, req.Sheet)
		if err != nil {
			return nil, err
		}
		data, err := encodeWorkbookXLSX(selected)
		if err != nil {
			return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("encode xlsx: %v", err)}
		}
		path, err := writeBytes(outDir, stem+".xlsx", data)
		if err != nil {
			return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
		}
		return &v1.ConvertResult{
			Format:      "xlsx",
			Path:        path,
			ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			Meta:        v1.Meta{Quality: "lossless"},
		}, nil
	case "xls", "xlsm", "ods":
		selected, err := workbookForWorkbookTarget(workbook, req.Sheet)
		if err != nil {
			return nil, err
		}
		xlsxData, err := encodeWorkbookXLSX(selected)
		if err != nil {
			return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("encode xlsx: %v", err)}
		}
		return s.convertCalc(ctx, xlsxData, "xlsx", target, req, outDir, stem)
	case "html", "pdf", "png", "jpg", "jpeg":
		selected, err := workbookForFlatTarget(workbook, req.Sheet)
		if err != nil {
			return nil, err
		}
		xlsxData, err := encodeWorkbookXLSX(selected)
		if err != nil {
			return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("encode xlsx: %v", err)}
		}
		return s.convertCalc(ctx, xlsxData, "xlsx", target, req, outDir, stem)
	default:
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "json cannot convert to " + target}
	}
}

func convertJSONToDelimited(workbook tabularWorkbook, target string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	if req == nil {
		req = &v1.ConvertRequest{}
	}
	delimiter := ','
	contentType := "text/csv; charset=utf-8"
	if target == "tsv" {
		delimiter = '\t'
		contentType = "text/tab-separated-values; charset=utf-8"
	} else if req.CSVOptions != nil && req.CSVOptions.Delimiter != "" {
		delimiter = []rune(req.CSVOptions.Delimiter)[0]
	}

	if req.CSVOptions != nil && req.CSVOptions.SplitSheets && len(workbook.Sheets) > 1 && req.Sheet == nil {
		assets := make([]v1.Asset, 0, len(workbook.Sheets))
		for _, sheet := range workbook.Sheets {
			data, err := encodeDelimitedSheet(sheet, delimiter)
			if err != nil {
				return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("encode %s: %v", sheet.Name, err)}
			}
			path, werr := writeBytes(outDir, sanitizeOutputName(sheet.Name)+"."+target, data)
			if werr != nil {
				return nil, &ConvertError{Code: v1.ErrInternal, Msg: werr.Error()}
			}
			assets = append(assets, v1.Asset{
				Name:        filepath.Base(path),
				ContentType: contentType,
				Path:        path,
			})
		}
		return &v1.ConvertResult{
			Format:      target,
			Path:        assets[0].Path,
			ContentType: contentType,
			Assets:      assets,
			Meta:        v1.Meta{Quality: "lossless"},
		}, nil
	}

	selected, err := workbook.selectSheet(req.Sheet)
	if err != nil {
		return nil, err
	}
	data, err := encodeDelimitedSheet(selected, delimiter)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("encode %s: %v", target, err)}
	}
	path, err := writeBytes(outDir, stem+"."+target, data)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	return &v1.ConvertResult{
		Format:      target,
		Path:        path,
		ContentType: contentType,
		Meta:        v1.Meta{Quality: "lossless"},
	}, nil
}

func (s *ConverterService) readTabularWorkbook(ctx context.Context, fileData []byte, source string, req *v1.ConvertRequest) (tabularWorkbook, error) {
	switch source {
	case "csv":
		delimiter := ','
		if req != nil && req.CSVOptions != nil && req.CSVOptions.Delimiter != "" {
			delimiter = []rune(req.CSVOptions.Delimiter)[0]
		}
		return parseDelimitedWorkbook(fileData, delimiter)
	case "tsv":
		return parseDelimitedWorkbook(fileData, '\t')
	case "xlsx":
		return parseXLSXWorkbook(fileData)
	case "xls", "xlsm", "ods":
		loResult, err := s.lo.Convert(ctx, fileData, source, calcFilters["xlsx"])
		if err != nil {
			return tabularWorkbook{}, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
		}
		defer loResult.Cleanup()

		xlsxData, err := os.ReadFile(loResult.MainFile)
		if err != nil {
			return tabularWorkbook{}, &ConvertError{Code: v1.ErrInternal, Msg: fmt.Sprintf("read xlsx: %v", err)}
		}
		return parseXLSXWorkbook(xlsxData)
	default:
		return tabularWorkbook{}, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "unsupported tabular source: " + source}
	}
}

func parseXLSXWorkbook(data []byte) (tabularWorkbook, error) {
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return tabularWorkbook{}, err
	}
	defer file.Close()

	workbook := tabularWorkbook{Sheets: make([]tabularSheet, 0, len(file.GetSheetList()))}
	for _, name := range file.GetSheetList() {
		rows, err := file.GetRows(name)
		if err != nil {
			return tabularWorkbook{}, err
		}
		workbook.Sheets = append(workbook.Sheets, rowsToTabularSheet(name, rows))
	}
	if len(workbook.Sheets) == 0 {
		workbook.Sheets = []tabularSheet{{Name: "Sheet1"}}
	}
	return workbook, nil
}

func parseDelimitedWorkbook(data []byte, delimiter rune) (tabularWorkbook, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = delimiter
	records, err := reader.ReadAll()
	if err != nil {
		return tabularWorkbook{}, err
	}
	return tabularWorkbook{Sheets: []tabularSheet{rowsToTabularSheet("Sheet1", records)}}, nil
}

func parseJSONWorkbook(data []byte) (tabularWorkbook, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()

	var root any
	if err := decoder.Decode(&root); err != nil {
		return tabularWorkbook{}, err
	}

	switch value := root.(type) {
	case []any:
		sheet, err := jsonValueToSheet("Sheet1", value)
		if err != nil {
			return tabularWorkbook{}, err
		}
		return tabularWorkbook{Sheets: []tabularSheet{sheet}}, nil
	case map[string]any:
		if isWorkbookJSON(value) {
			names := make([]string, 0, len(value))
			for name := range value {
				names = append(names, name)
			}
			sort.Strings(names)

			workbook := tabularWorkbook{Sheets: make([]tabularSheet, 0, len(names))}
			for _, name := range names {
				sheet, err := jsonValueToSheet(name, value[name])
				if err != nil {
					return tabularWorkbook{}, err
				}
				workbook.Sheets = append(workbook.Sheets, sheet)
			}
			return workbook, nil
		}
		sheet, err := jsonValueToSheet("Sheet1", []any{value})
		if err != nil {
			return tabularWorkbook{}, err
		}
		return tabularWorkbook{Sheets: []tabularSheet{sheet}}, nil
	default:
		sheet, err := jsonValueToSheet("Sheet1", []any{value})
		if err != nil {
			return tabularWorkbook{}, err
		}
		return tabularWorkbook{Sheets: []tabularSheet{sheet}}, nil
	}
}

func isWorkbookJSON(value map[string]any) bool {
	if len(value) == 0 {
		return false
	}
	for _, item := range value {
		switch item.(type) {
		case []any, map[string]any:
		default:
			return false
		}
	}
	return true
}

func jsonValueToSheet(name string, value any) (tabularSheet, error) {
	sheet := tabularSheet{Name: canonicalSheetName(name)}

	switch rows := value.(type) {
	case []any:
		if len(rows) == 0 {
			return sheet, nil
		}
		if isJSONArrayTable(rows) {
			maxCols := 0
			for _, row := range rows {
				if cols := len(row.([]any)); cols > maxCols {
					maxCols = cols
				}
			}
			sheet.Headers = make([]string, maxCols)
			for i := range sheet.Headers {
				sheet.Headers[i] = fmt.Sprintf("column_%d", i+1)
			}
			sheet.Rows = make([]map[string]any, 0, len(rows))
			for _, row := range rows {
				values := row.([]any)
				record := make(map[string]any, len(sheet.Headers))
				for i, header := range sheet.Headers {
					if i < len(values) {
						record[header] = values[i]
					} else {
						record[header] = ""
					}
				}
				sheet.Rows = append(sheet.Rows, record)
			}
			return sheet, nil
		}

		sheet.Rows = make([]map[string]any, 0, len(rows))
		headers := make([]string, 0)
		seen := make(map[string]struct{})
		for _, row := range rows {
			record := map[string]any{}
			switch item := row.(type) {
			case map[string]any:
				keys := sortedKeys(item)
				for _, key := range keys {
					record[key] = item[key]
					if _, ok := seen[key]; !ok {
						seen[key] = struct{}{}
						headers = append(headers, key)
					}
				}
			case []any:
				for i, cell := range item {
					key := fmt.Sprintf("column_%d", i+1)
					record[key] = cell
					if _, ok := seen[key]; !ok {
						seen[key] = struct{}{}
						headers = append(headers, key)
					}
				}
			default:
				record["value"] = item
				if _, ok := seen["value"]; !ok {
					seen["value"] = struct{}{}
					headers = append(headers, "value")
				}
			}
			sheet.Rows = append(sheet.Rows, record)
		}
		sheet.Headers = uniqueHeaders(headers)
		fillMissingHeaders(&sheet)
		return sheet, nil
	case map[string]any:
		sheet.Headers = uniqueHeaders(sortedKeys(rows))
		sheet.Rows = []map[string]any{rows}
		fillMissingHeaders(&sheet)
		return sheet, nil
	default:
		sheet.Headers = []string{"value"}
		sheet.Rows = []map[string]any{{"value": rows}}
		return sheet, nil
	}
}

func isJSONArrayTable(rows []any) bool {
	if len(rows) == 0 {
		return false
	}
	for _, row := range rows {
		if _, ok := row.([]any); !ok {
			return false
		}
	}
	return true
}

func rowsToTabularSheet(name string, rows [][]string) tabularSheet {
	sheet := tabularSheet{Name: canonicalSheetName(name)}
	if len(rows) == 0 {
		return sheet
	}

	headers := uniqueHeaders(rows[0])
	sheet.Headers = headers
	for _, row := range rows[1:] {
		record := make(map[string]any, len(headers))
		empty := true
		for i, header := range headers {
			value := ""
			if i < len(row) {
				value = row[i]
			}
			if strings.TrimSpace(value) != "" {
				empty = false
			}
			record[header] = value
		}
		if !empty {
			sheet.Rows = append(sheet.Rows, record)
		}
	}
	return sheet
}

func marshalWorkbookJSON(workbook tabularWorkbook, selector *v1.SheetSelector) ([]byte, error) {
	if selector != nil {
		sheet, err := workbook.selectSheet(selector)
		if err != nil {
			return nil, err
		}
		return json.Marshal(sheet.Rows)
	}
	if len(workbook.Sheets) == 1 {
		return json.Marshal(workbook.Sheets[0].Rows)
	}

	payload := make(map[string][]map[string]any, len(workbook.Sheets))
	for _, sheet := range workbook.Sheets {
		payload[sheet.Name] = sheet.Rows
	}
	return json.Marshal(payload)
}

func encodeWorkbookXLSX(workbook tabularWorkbook) ([]byte, error) {
	file := excelize.NewFile()
	defer file.Close()

	for i, sheet := range workbook.Sheets {
		name := canonicalSheetName(sheet.Name)
		var target string
		if i == 0 {
			target = file.GetSheetName(0)
			if target == "" {
				target = "Sheet1"
			}
			if err := file.SetSheetName(target, name); err != nil {
				return nil, err
			}
			target = name
		} else {
			idx, err := file.NewSheet(name)
			if err != nil {
				return nil, err
			}
			file.SetActiveSheet(idx)
			target = name
		}

		for col, header := range sheet.Headers {
			cell, _ := excelize.CoordinatesToCellName(col+1, 1)
			if err := file.SetCellValue(target, cell, header); err != nil {
				return nil, err
			}
		}
		for rowIdx, row := range sheet.Rows {
			for col, header := range sheet.Headers {
				cell, _ := excelize.CoordinatesToCellName(col+1, rowIdx+2)
				if err := file.SetCellValue(target, cell, excelCellValue(row[header])); err != nil {
					return nil, err
				}
			}
		}
	}

	buf, err := file.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func encodeDelimitedSheet(sheet tabularSheet, delimiter rune) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	writer.Comma = delimiter

	if len(sheet.Headers) > 0 {
		if err := writer.Write(sheet.Headers); err != nil {
			return nil, err
		}
	}
	for _, row := range sheet.Rows {
		record := make([]string, len(sheet.Headers))
		for i, header := range sheet.Headers {
			record[i] = stringifyCellValue(row[header])
		}
		if err := writer.Write(record); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return buf.Bytes(), writer.Error()
}

func workbookForWorkbookTarget(workbook tabularWorkbook, selector *v1.SheetSelector) (tabularWorkbook, error) {
	if selector == nil {
		if len(workbook.Sheets) == 0 {
			return tabularWorkbook{}, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "no sheets in workbook"}
		}
		return workbook, nil
	}
	sheet, err := workbook.selectSheet(selector)
	if err != nil {
		return tabularWorkbook{}, err
	}
	return tabularWorkbook{Sheets: []tabularSheet{sheet}}, nil
}

func workbookForFlatTarget(workbook tabularWorkbook, selector *v1.SheetSelector) (tabularWorkbook, error) {
	sheet, err := workbook.selectSheet(selector)
	if err != nil {
		return tabularWorkbook{}, err
	}
	return tabularWorkbook{Sheets: []tabularSheet{sheet}}, nil
}

func (workbook tabularWorkbook) selectSheet(selector *v1.SheetSelector) (tabularSheet, error) {
	if len(workbook.Sheets) == 0 {
		return tabularSheet{}, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "no sheets in workbook"}
	}
	if selector == nil {
		return workbook.Sheets[0], nil
	}
	if selector.Name != "" {
		for _, sheet := range workbook.Sheets {
			if sheet.Name == selector.Name {
				return sheet, nil
			}
		}
		return tabularSheet{}, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "sheet not found: " + selector.Name}
	}
	if selector.Index != nil {
		index := *selector.Index
		if index > 0 {
			index--
		}
		if index < 0 || index >= len(workbook.Sheets) {
			return tabularSheet{}, &ConvertError{Code: v1.ErrInvalidRequest, Msg: fmt.Sprintf("sheet index out of range: %d", *selector.Index)}
		}
		return workbook.Sheets[index], nil
	}
	return workbook.Sheets[0], nil
}

func uniqueHeaders(headers []string) []string {
	result := make([]string, 0, len(headers))
	seen := make(map[string]int)
	for i, header := range headers {
		name := strings.TrimSpace(header)
		if name == "" {
			name = fmt.Sprintf("column_%d", i+1)
		}
		count := seen[name]
		seen[name] = count + 1
		if count > 0 {
			name = fmt.Sprintf("%s_%d", name, count+1)
		}
		result = append(result, name)
	}
	return result
}

func fillMissingHeaders(sheet *tabularSheet) {
	for _, row := range sheet.Rows {
		for _, header := range sheet.Headers {
			if _, ok := row[header]; !ok {
				row[header] = ""
			}
		}
	}
}

func canonicalSheetName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Sheet1"
	}
	return name
}

func stringifyCellValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case json.Number:
		return v.String()
	case bool:
		if v {
			return "true"
		}
		return "false"
	default:
		if data, err := json.Marshal(v); err == nil && (strings.HasPrefix(string(data), "{") || strings.HasPrefix(string(data), "[")) {
			return string(data)
		}
		return fmt.Sprint(v)
	}
}

func excelCellValue(value any) any {
	switch v := value.(type) {
	case nil:
		return ""
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i
		}
		if f, err := v.Float64(); err == nil {
			return f
		}
		return v.String()
	default:
		return v
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
