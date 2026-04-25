package service

import (
	"path/filepath"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestSplitXlsxSheets_OpenFixture(t *testing.T) {
	t.Parallel()

	srcPath := filepath.Join("..", "..", "testdata", "calc", "excelize-book1.xlsx")

	got, err := SplitXlsxSheets(srcPath, t.TempDir())
	if err != nil {
		t.Fatalf("SplitXlsxSheets: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len(result) = %d, want 2", len(got))
	}

	for _, sheet := range []string{"Sheet1", "Sheet2"} {
		outPath, ok := got[sheet]
		if !ok {
			t.Fatalf("missing output for %s", sheet)
		}
		f, err := excelize.OpenFile(outPath)
		if err != nil {
			t.Fatalf("open %s: %v", outPath, err)
		}
		sheets := f.GetSheetList()
		_ = f.Close()
		if len(sheets) != 1 || sheets[0] != sheet {
			t.Fatalf("split workbook sheets = %v, want [%s]", sheets, sheet)
		}
	}
}

func TestSplitXlsxSheets_SingleSheetReturnsOriginalPath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "single.xlsx")
	f := excelize.NewFile()
	if err := f.SetCellValue("Sheet1", "A1", "hello"); err != nil {
		t.Fatalf("SetCellValue: %v", err)
	}
	if err := f.SaveAs(srcPath); err != nil {
		t.Fatalf("SaveAs: %v", err)
	}
	_ = f.Close()

	got, err := SplitXlsxSheets(srcPath, "")
	if err != nil {
		t.Fatalf("SplitXlsxSheets: %v", err)
	}

	if len(got) != 1 || got["Sheet1"] != srcPath {
		t.Fatalf("single-sheet split = %#v, want Sheet1 => original path", got)
	}
}

func TestSanitizeFileName(t *testing.T) {
	t.Parallel()

	if got := sanitizeFileName(`bad/\:*?"<>|name`); got != "bad_________name" {
		t.Fatalf("sanitizeFileName = %q", got)
	}
}
