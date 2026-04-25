package service

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	v1 "github.com/goconv/goconv/api/v1"
	"github.com/goconv/goconv/pkg/config"

	"github.com/xuri/excelize/v2"
	"go.uber.org/zap"
)

func TestConverterServiceConvertCSVToJSON(t *testing.T) {
	t.Parallel()

	svc := newTestConverterService(config.DefaultConfig())
	outDir := t.TempDir()
	result, err := svc.Convert(context.Background(), []byte("name,age\nalice,30\n"), "people.csv", &v1.ConvertRequest{TargetFormat: "json"}, outDir)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if result.Format != "json" || !strings.HasPrefix(result.ContentType, "application/json") {
		t.Fatalf("unexpected result metadata: %+v", result)
	}

	data, err := os.ReadFile(result.Path)
	if err != nil {
		t.Fatalf("read path: %v", err)
	}

	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if len(rows) != 1 || rows[0]["name"] != "alice" || rows[0]["age"] != "30" {
		t.Fatalf("unexpected rows: %#v", rows)
	}
}

func TestConverterServiceConvertJSONToCSV(t *testing.T) {
	t.Parallel()

	svc := newTestConverterService(config.DefaultConfig())
	outDir := t.TempDir()
	result, err := svc.Convert(context.Background(), []byte(`[{"name":"alice","age":30}]`), "people.json", &v1.ConvertRequest{TargetFormat: "csv"}, outDir)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if result.Format != "csv" || !strings.HasPrefix(result.ContentType, "text/csv") {
		t.Fatalf("unexpected result metadata: %+v", result)
	}
	body := readFileStr(t, result.Path)
	assertContains(t, body, "alice")
	assertContains(t, body, "30")
}

func TestConverterServiceConvertJSONToXLSX(t *testing.T) {
	t.Parallel()

	svc := newTestConverterService(config.DefaultConfig())
	outDir := t.TempDir()
	result, err := svc.Convert(context.Background(), []byte(`{"SheetA":[{"name":"alice","age":30}]}`), "people.json", &v1.ConvertRequest{TargetFormat: "xlsx"}, outDir)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if result.Format != "xlsx" {
		t.Fatalf("unexpected result metadata: %+v", result)
	}

	file, err := excelize.OpenFile(result.Path)
	if err != nil {
		t.Fatalf("OpenFile: %v", err)
	}
	defer file.Close()

	if got := file.GetSheetList(); len(got) != 1 || got[0] != "SheetA" {
		t.Fatalf("sheet list = %v, want [SheetA]", got)
	}

	rows, err := file.GetRows("SheetA")
	if err != nil {
		t.Fatalf("GetRows: %v", err)
	}
	if len(rows) < 2 || len(rows[0]) < 2 || rows[0][0] == "" || rows[0][1] == "" {
		t.Fatalf("unexpected header row: %#v", rows)
	}
	if len(rows[1]) < 2 {
		t.Fatalf("unexpected data rows: %#v", rows)
	}

	joined := strings.Join(rows[1], ",")
	assertContains(t, joined, "alice")
	assertContains(t, joined, "30")
}

func TestConverterServiceConvertLegacyXLSToJSON(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	fixturePath, err := filepath.Abs(filepath.Join("..", "..", "testdata", "calc", "excelize-book1.xlsx"))
	if err != nil {
		t.Fatalf("Abs fixture path: %v", err)
	}

	sofficeBin := writeExecutable(t, tmpDir, "soffice", fmt.Sprintf(`#!/bin/sh
outdir=""
filter=""
input=""
while [ $# -gt 0 ]; do
  case "$1" in
    --outdir) outdir="$2"; shift 2 ;;
    --convert-to) filter="$2"; shift 2 ;;
    *) input="$1"; shift ;;
  esac
done
base=$(basename "$input")
stem=${base%%.*}
ext=${filter%%:*}
[ -n "$ext" ] || ext="$filter"
if [ "$ext" = "xlsx" ]; then
  cp %q "$outdir/$stem.xlsx"
else
  printf 'converted-%%s' "$ext" > "$outdir/$stem.$ext"
fi
`, fixturePath))

	cfg := config.DefaultConfig()
	cfg.Set("libreoffice.bin", sofficeBin)
	cfg.Set("libreoffice.tmp_dir", tmpDir)
	cfg.Set("libreoffice.exec_timeout", 5*time.Second)
	svc := NewConverterService(cfg, zap.NewNop())

	outDir := filepath.Join(tmpDir, "out")
	result, err := svc.Convert(context.Background(), []byte("legacy-xls"), "legacy.xls", &v1.ConvertRequest{TargetFormat: "json"}, outDir)
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}

	body := readFileStr(t, result.Path)
	var payload map[string][]map[string]any
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if len(payload) != 2 {
		t.Fatalf("unexpected workbook payload: %#v", payload)
	}
}
