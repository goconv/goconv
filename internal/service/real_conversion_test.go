package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	v1 "github.com/goconv/goconv/api/v1"
	"github.com/spf13/viper"
	"github.com/xuri/excelize/v2"
	"go.uber.org/zap"
)

func TestRealConversionRegressions(t *testing.T) {
	cfg := viper.New()
	for key, executable := range map[string]string{
		"libreoffice.bin":          "soffice",
		"pandoc.bin":               "pandoc",
		"pdftools.pdftoppm_bin":    "pdftoppm",
		"pdftools.ghostscript_bin": "gs",
	} {
		path, err := exec.LookPath(executable)
		if err != nil {
			t.Skipf("%s is required for real conversion tests", executable)
		}
		cfg.Set(key, path)
	}
	cfg.Set("features.enable_markdown", true)
	cfg.Set("features.enable_pdf_raster", true)
	cfg.Set("libreoffice.exec_timeout", 20*time.Second)
	cfg.Set("runtime.mode", "local")
	svc := NewConverterService(cfg, zap.NewNop())
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	convert := func(t *testing.T, data []byte, name string, req v1.ConvertRequest) []byte {
		t.Helper()
		result, err := svc.Convert(ctx, data, name, &req, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(result.Path)
		if err != nil {
			t.Fatal(err)
		}
		return content
	}

	article := []byte("# Audit heading\n\nConversion preserves 中文.\n\n| Key | Value |\n| --- | --- |\n| Count | 42 |\n")

	t.Run("DOCX to UTF-8 text", func(t *testing.T) {
		word := convert(t, article, "source.md", v1.ConvertRequest{TargetFormat: "docx"})
		text := convert(t, word, "source.docx", v1.ConvertRequest{TargetFormat: "txt"})
		if !bytes.Contains(text, []byte("Conversion preserves 中文.")) {
			t.Fatalf("converted text = %q", text)
		}
	})
	t.Run("RTF has a document header", func(t *testing.T) {
		rtf := convert(t, article, "source.md", v1.ConvertRequest{TargetFormat: "rtf"})
		if !bytes.HasPrefix(rtf, []byte(`{\rtf1`)) {
			t.Fatalf("missing RTF document header")
		}
	})
	t.Run("EPUB import preserves chapters", func(t *testing.T) {
		book := convert(t, article, "source.md", v1.ConvertRequest{TargetFormat: "epub"})
		text := convert(t, book, "source.epub", v1.ConvertRequest{TargetFormat: "txt"})
		if !bytes.Contains(text, []byte("Conversion preserves 中文.")) {
			t.Fatalf("converted chapter = %q", text)
		}
	})
	t.Run("HTML bridges preserve slide and sheet content", func(t *testing.T) {
		html := []byte("<h1>Audit title</h1><table><tr><td>Audit table marker</td></tr></table>")
		slides := convert(t, html, "source.html", v1.ConvertRequest{TargetFormat: "pptx"})
		if content := readPackagePart(t, slides, "ppt/slides/slide1.xml"); !bytes.Contains(content, []byte("Audit title")) {
			t.Fatalf("first slide does not contain the title")
		}
		text := convert(t, slides, "source.pptx", v1.ConvertRequest{TargetFormat: "txt"})
		if !bytes.Contains(text, []byte("Audit title")) || !bytes.Contains(text, []byte("Audit table marker")) {
			t.Fatalf("converted presentation text = %q", text)
		}
		table := convert(t, html, "source.html", v1.ConvertRequest{TargetFormat: "csv"})
		if !bytes.Contains(table, []byte("Audit table marker")) {
			t.Fatalf("converted spreadsheet = %q", table)
		}
	})
	t.Run("CSV to TSV keeps both fields and UTF-8", func(t *testing.T) {
		data := []byte("name,value\n\"red, green\",42\n中文,17\n")
		tsv := convert(t, data, "sheet.csv", v1.ConvertRequest{TargetFormat: "tsv"})
		if !strings.Contains(string(tsv), "red, green\t42") || !strings.Contains(string(tsv), "中文\t17") {
			t.Fatalf("converted TSV = %q", tsv)
		}
	})
	t.Run("CSV exports the requested worksheet", func(t *testing.T) {
		book := excelize.NewFile()
		defer book.Close()
		if err := book.SetCellStr("Sheet1", "A1", "First sheet"); err != nil {
			t.Fatal(err)
		}
		if _, err := book.NewSheet("Audit Second"); err != nil {
			t.Fatal(err)
		}
		if err := book.SetCellStr("Audit Second", "A1", "Second sheet marker"); err != nil {
			t.Fatal(err)
		}
		input, err := book.WriteToBuffer()
		if err != nil {
			t.Fatal(err)
		}
		csv := convert(t, input.Bytes(), "sheet.xlsx", v1.ConvertRequest{
			TargetFormat: "csv",
			Sheet:        &v1.SheetSelector{Name: "Audit Second"},
		})
		if !bytes.Contains(csv, []byte("Second sheet marker")) || bytes.Contains(csv, []byte("First sheet")) {
			t.Fatalf("converted worksheet = %q", csv)
		}
	})
	t.Run("PDF range rejects an out-of-bounds page", func(t *testing.T) {
		pdf := convert(t, []byte("# One page"), "source.md", v1.ConvertRequest{TargetFormat: "pdf"})
		assets, err := svc.PDFPages(ctx, pdf, &v1.PDFPagesRequest{Pages: "1,2"}, t.TempDir())
		var conversionErr *ConvertError
		if len(assets) != 0 || !errors.As(err, &conversionErr) || conversionErr.Code != v1.ErrInvalidRequest {
			t.Fatalf("PDFPages returned %v, %v", assets, err)
		}
		for _, selection := range []string{"1,2", "1-2"} {
			assets, err = svc.PDFSplit(ctx, pdf, &v1.PDFSplitRequest{Ranges: selection}, t.TempDir())
			if len(assets) != 0 || !errors.As(err, &conversionErr) || conversionErr.Code != v1.ErrInvalidRequest {
				t.Fatalf("PDFSplit for %s returned %v, %v", selection, assets, err)
			}
		}
	})
}

func readPackagePart(t *testing.T, data []byte, name string) []byte {
	t.Helper()
	pkg, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	part, err := pkg.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer part.Close()
	content, err := io.ReadAll(part)
	if err != nil {
		t.Fatal(err)
	}
	return content
}
