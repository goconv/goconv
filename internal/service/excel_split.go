package service

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/xuri/excelize/v2"
)

// SplitXlsxSheets splits a multi-sheet xlsx into per-sheet xlsx files under
// destDir. Returns a map of sheet_name -> file_path. When the workbook has a
// single sheet the original path is returned and destDir is not touched; the
// caller remains responsible for cleaning up destDir.
func SplitXlsxSheets(srcPath, destDir string) (map[string]string, error) {
	f, err := excelize.OpenFile(srcPath)
	if err != nil {
		return nil, fmt.Errorf("open xlsx: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) <= 1 {
		// Single sheet, no splitting needed
		result := make(map[string]string, 1)
		name := "Sheet1"
		if len(sheets) == 1 {
			name = sheets[0]
		}
		result[name] = srcPath
		return result, nil
	}

	if destDir == "" {
		return nil, fmt.Errorf("destDir is required for multi-sheet split")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, fmt.Errorf("create dest dir: %w", err)
	}

	result := make(map[string]string, len(sheets))

	for _, sheetName := range sheets {
		if err := writeSheetFile(f, sheetName, destDir, result); err != nil {
			continue
		}
	}

	return result, nil
}

// writeSheetFile extracts a single sheet into its own xlsx file. It is split
// out so that the per-iteration excelize.File is closed deterministically
// instead of piling up via a deferred close inside a loop.
func writeSheetFile(src *excelize.File, sheetName, destDir string, result map[string]string) error {
	newFile := excelize.NewFile()
	defer newFile.Close()

	idx, err := newFile.NewSheet(sheetName)
	if err != nil {
		return err
	}
	newFile.SetActiveSheet(idx)

	if sheetName != "Sheet1" {
		newFile.DeleteSheet("Sheet1")
	}

	rows, err := src.GetRows(sheetName)
	if err != nil {
		return err
	}

	for rowIdx, row := range rows {
		for colIdx, cellValue := range row {
			cell, err := excelize.CoordinatesToCellName(colIdx+1, rowIdx+1)
			if err != nil {
				return fmt.Errorf("cell coord (%d,%d): %w", colIdx+1, rowIdx+1, err)
			}
			if err := newFile.SetCellValue(sheetName, cell, cellValue); err != nil {
				return fmt.Errorf("set cell %s: %w", cell, err)
			}
		}
	}

	outPath := filepath.Join(destDir, sanitizeFileName(sheetName)+".xlsx")
	if err := newFile.SaveAs(outPath); err != nil {
		return err
	}

	result[sheetName] = outPath
	return nil
}

func sanitizeFileName(name string) string {
	// Replace characters that are invalid in filenames.
	safe := make([]byte, 0, len(name))
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c == '/' || c == '\\' || c == ':' || c == '*' || c == '?' || c == '"' || c == '<' || c == '>' || c == '|' {
			safe = append(safe, '_')
		} else {
			safe = append(safe, c)
		}
	}
	return string(safe)
}
