package service

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	v1 "github.com/goconv/goconv/api/v1"
	"github.com/goconv/goconv/pkg/config"

	"go.uber.org/zap"
)

func TestConverterServiceConvertWriterAndCalcSplit(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	sofficeBin := writeExecutable(t, tmpDir, "soffice", `#!/bin/sh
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
stem=${base%.*}
ext=${filter%%:*}
[ -n "$ext" ] || ext="$filter"
if [ "$ext" = "csv" ]; then
  printf 'a,b\n1,2\n' > "$outdir/$stem.csv"
else
  printf 'converted-%s' "$ext" > "$outdir/$stem.$ext"
fi
`)
	pdftoppmBin := writeExecutable(t, tmpDir, "pdftoppm", `#!/bin/sh
last=""
for arg in "$@"; do
  last="$arg"
done
printf 'rendered-page' > "${last}-01.png"
`)
	pdftohtmlBin := writeExecutable(t, tmpDir, "pdftohtml", `#!/bin/sh
out=""
for last; do :; done
out="$last"
printf '<html>converted</html>' > "$out"
printf 'html-asset' > "$(dirname "$out")/output-1_1.png"
`)
	gsBin := writeExecutable(t, tmpDir, "gs", `#!/bin/sh
out=""
for arg in "$@"; do
  case "$arg" in
    -sOutputFile=*) out="${arg#-sOutputFile=}" ;;
  esac
done
printf 'gs-output' > "$out"
`)
	pandocBin := writeExecutable(t, tmpDir, "pandoc", `#!/bin/sh
out=""
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out="$2"; shift 2 ;;
    *) shift ;;
  esac
done
if [ -n "$out" ]; then
  printf 'pandoc-file-output' > "$out"
else
  printf 'pandoc-stream-output'
fi
`)

	cfg := config.DefaultConfig()
	cfg.Set("libreoffice.bin", sofficeBin)
	cfg.Set("pdftools.pdftoppm_bin", pdftoppmBin)
	cfg.Set("pdftools.pdftohtml_bin", pdftohtmlBin)
	cfg.Set("pdftools.ghostscript_bin", gsBin)
	cfg.Set("pandoc.bin", pandocBin)
	cfg.Set("libreoffice.tmp_dir", tmpDir)
	cfg.Set("libreoffice.exec_timeout", 5*time.Second)
	svc := NewConverterService(cfg, zap.NewNop())

	outRoot := filepath.Join(tmpDir, "out")

	writerOut := filepath.Join(outRoot, "writer")
	writerResult, err := svc.Convert(context.Background(), []byte("hello"), "note.txt", &v1.ConvertRequest{TargetFormat: "pdf"}, writerOut)
	if err != nil {
		t.Fatalf("writer Convert: %v", err)
	}
	if writerResult.Format != "pdf" || readFileStr(t, writerResult.Path) != "converted-pdf" {
		t.Fatalf("unexpected writer result: %+v", writerResult)
	}

	calcToWriterOut := filepath.Join(outRoot, "calc-to-writer")
	calcToWriterResult, err := svc.Convert(context.Background(), []byte("fake-xls"), "sheet.xls", &v1.ConvertRequest{TargetFormat: "docx"}, calcToWriterOut)
	if err != nil {
		t.Fatalf("calc -> writer Convert: %v", err)
	}
	if calcToWriterResult.Format != "docx" || readFileStr(t, calcToWriterResult.Path) != "converted-docx" {
		t.Fatalf("unexpected calc -> writer result: %+v", calcToWriterResult)
	}

	writerToCalcOut := filepath.Join(outRoot, "writer-to-calc")
	writerToCalcResult, err := svc.Convert(context.Background(), []byte("fake-docx"), "note.docx", &v1.ConvertRequest{TargetFormat: "xlsx"}, writerToCalcOut)
	if err != nil {
		t.Fatalf("writer -> calc Convert: %v", err)
	}
	if writerToCalcResult.Format != "xlsx" || readFileStr(t, writerToCalcResult.Path) != "converted-xlsx" {
		t.Fatalf("unexpected writer -> calc result: %+v", writerToCalcResult)
	}

	xlsx := readFixtureBytes(t, "..", "..", "testdata", "calc", "excelize-book1.xlsx")
	calcOut := filepath.Join(outRoot, "calc")
	calcResult, err := svc.Convert(context.Background(), xlsx, "book.xlsx", &v1.ConvertRequest{
		TargetFormat: "csv",
		CSVOptions:   &v1.CSVOptions{SplitSheets: true},
	}, calcOut)
	if err != nil {
		t.Fatalf("calc split Convert: %v", err)
	}
	if calcResult.Format != "csv" || len(calcResult.Assets) != 2 {
		t.Fatalf("unexpected calc split result: %+v", calcResult)
	}
	if readFileStr(t, calcResult.Assets[0].Path) != "a,b\n1,2\n" {
		t.Fatalf("unexpected first calc asset: %+v", calcResult.Assets[0])
	}

	drawOut := filepath.Join(outRoot, "draw")
	drawResult, err := svc.Convert(context.Background(), []byte("fake-png"), "image.png", &v1.ConvertRequest{TargetFormat: "pdf"}, drawOut)
	if err != nil {
		t.Fatalf("draw Convert: %v", err)
	}
	if drawResult.Format != "pdf" || readFileStr(t, drawResult.Path) != "converted-pdf" {
		t.Fatalf("unexpected draw result: %+v", drawResult)
	}

	pdfHTMLOut := filepath.Join(outRoot, "pdf-html")
	pdfHTMLResult, err := svc.Convert(context.Background(), []byte("%PDF-1.4"), "sample.pdf", &v1.ConvertRequest{TargetFormat: "html"}, pdfHTMLOut)
	if err != nil {
		t.Fatalf("pdf html Convert: %v", err)
	}
	if pdfHTMLResult.Format != "html" || readFileStr(t, pdfHTMLResult.Path) != "<html>converted</html>" || len(pdfHTMLResult.Assets) != 1 {
		t.Fatalf("unexpected pdf html result: %+v", pdfHTMLResult)
	}

	drawHTMLOut := filepath.Join(outRoot, "draw-html")
	drawHTMLResult, err := svc.Convert(context.Background(), []byte("fake-png"), "image.png", &v1.ConvertRequest{TargetFormat: "html"}, drawHTMLOut)
	if err != nil {
		t.Fatalf("draw html Convert: %v", err)
	}
	if drawHTMLResult.Format != "html" || readFileStr(t, drawHTMLResult.Path) != "<html>converted</html>" {
		t.Fatalf("unexpected draw html result: %+v", drawHTMLResult)
	}

	impressOut := filepath.Join(outRoot, "impress")
	impressResult, err := svc.Convert(context.Background(), []byte("fake-pptx"), "slides.pptx", &v1.ConvertRequest{TargetFormat: "odp"}, impressOut)
	if err != nil {
		t.Fatalf("impress Convert: %v", err)
	}
	if impressResult.Format != "odp" || readFileStr(t, impressResult.Path) != "converted-odp" {
		t.Fatalf("unexpected impress result: %+v", impressResult)
	}

	impressToCalcOut := filepath.Join(outRoot, "impress-to-calc")
	impressToCalcResult, err := svc.Convert(context.Background(), []byte("fake-pptx"), "slides.pptx", &v1.ConvertRequest{TargetFormat: "xlsx"}, impressToCalcOut)
	if err != nil {
		t.Fatalf("impress -> calc Convert: %v", err)
	}
	if impressToCalcResult.Format != "xlsx" || readFileStr(t, impressToCalcResult.Path) != "converted-xlsx" {
		t.Fatalf("unexpected impress -> calc result: %+v", impressToCalcResult)
	}

	markdownOut := filepath.Join(outRoot, "markdown")
	markdownResult, err := svc.Convert(context.Background(), []byte("# title"), "note.md", &v1.ConvertRequest{TargetFormat: "docx"}, markdownOut)
	if err != nil {
		t.Fatalf("markdown Convert: %v", err)
	}
	if markdownResult.Format != "docx" || readFileStr(t, markdownResult.Path) != "pandoc-file-output" {
		t.Fatalf("unexpected markdown result: %+v", markdownResult)
	}

	writerToMarkdownOut := filepath.Join(outRoot, "writer-to-markdown")
	writerToMarkdownResult, err := svc.Convert(context.Background(), []byte("fake-docx"), "note.docx", &v1.ConvertRequest{TargetFormat: "md"}, writerToMarkdownOut)
	if err != nil {
		t.Fatalf("writer -> markdown Convert: %v", err)
	}
	if writerToMarkdownResult.Format != "md" || readFileStr(t, writerToMarkdownResult.Path) != "pandoc-stream-output" {
		t.Fatalf("unexpected writer -> markdown result: %+v", writerToMarkdownResult)
	}

	markdownThumbnailOut := filepath.Join(outRoot, "markdown-thumbnail")
	markdownThumbnail, err := svc.Thumbnail(context.Background(), []byte("# title"), "note.md", &v1.ThumbnailRequest{Format: "png"}, markdownThumbnailOut)
	if err != nil {
		t.Fatalf("markdown Thumbnail: %v", err)
	}
	if markdownThumbnail.Format != "png" || readFileStr(t, markdownThumbnail.Path) != "rendered-page" {
		t.Fatalf("unexpected markdown thumbnail: %+v", markdownThumbnail)
	}
}

func TestConverterServiceConvertWriterToPNGMultiPage(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	page1 := filepath.Join(tmpDir, "fx-1.png")
	page2 := filepath.Join(tmpDir, "fx-2.png")
	writeSolidPNG(t, page1, 100, 50, 0xFF, 0x00, 0x00)
	writeSolidPNG(t, page2, 80, 40, 0x00, 0x80, 0x00)

	sofficeBin := writeExecutable(t, tmpDir, "soffice", `#!/bin/sh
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
stem=${base%.*}
ext=${filter%%:*}
[ -n "$ext" ] || ext="$filter"
printf 'fake-pdf' > "$outdir/$stem.$ext"
`)
	pdftoppmBin := writeExecutable(t, tmpDir, "pdftoppm", fmt.Sprintf(`#!/bin/sh
has_f=0
for arg in "$@"; do
  case "$arg" in
    -f) has_f=1 ;;
  esac
done
last=""
for arg in "$@"; do
  last="$arg"
done
if [ $has_f -eq 1 ]; then
  cp %q "${last}-01.png"
else
  cp %q "${last}-1.png"
  cp %q "${last}-2.png"
fi
`, page1, page1, page2))

	cfg := config.DefaultConfig()
	cfg.Set("libreoffice.bin", sofficeBin)
	cfg.Set("pdftools.pdftoppm_bin", pdftoppmBin)
	cfg.Set("pdftools.pdftohtml_bin", filepath.Join(tmpDir, "pdftohtml"))
	cfg.Set("pdftools.ghostscript_bin", filepath.Join(tmpDir, "gs"))
	cfg.Set("libreoffice.tmp_dir", tmpDir)
	cfg.Set("libreoffice.exec_timeout", 5*time.Second)
	svc := NewConverterService(cfg, zap.NewNop())

	stitchOutDir := filepath.Join(tmpDir, "writer-png-stitch")
	stitchResult, err := svc.Convert(context.Background(), []byte("fake-docx"), "doc.docx", &v1.ConvertRequest{TargetFormat: "png"}, stitchOutDir)
	if err != nil {
		t.Fatalf("writer -> png stitch Convert: %v", err)
	}
	if stitchResult.Format != "png" {
		t.Fatalf("format = %q, want png", stitchResult.Format)
	}
	if filepath.Base(stitchResult.Path) != "doc.png" {
		t.Fatalf("stitch path = %q, want doc.png", filepath.Base(stitchResult.Path))
	}
	if len(stitchResult.Assets) != 0 {
		t.Fatalf("stitch assets = %d, want 0", len(stitchResult.Assets))
	}
	w, h := readPNGSize(t, stitchResult.Path)
	if w != 100 || h != 90 {
		t.Fatalf("stitched PNG size = %dx%d, want 100x90", w, h)
	}

	splitOutDir := filepath.Join(tmpDir, "writer-png-split")
	splitResult, err := svc.Convert(context.Background(), []byte("fake-docx"), "doc.docx", &v1.ConvertRequest{
		TargetFormat: "png",
		ImageOptions: &v1.ImageOptions{PageMode: "split"},
	}, splitOutDir)
	if err != nil {
		t.Fatalf("writer -> png split Convert: %v", err)
	}
	if filepath.Base(splitResult.Path) != "doc-1.png" {
		t.Fatalf("split path = %q, want doc-1.png", filepath.Base(splitResult.Path))
	}
	if len(splitResult.Assets) != 1 || splitResult.Assets[0].Name != "doc-2.png" {
		t.Fatalf("split assets unexpected: %+v", splitResult.Assets)
	}

	firstOutDir := filepath.Join(tmpDir, "writer-png-first")
	firstResult, err := svc.Convert(context.Background(), []byte("fake-docx"), "doc.docx", &v1.ConvertRequest{
		TargetFormat: "png",
		ImageOptions: &v1.ImageOptions{PageMode: "first", Width: 20},
	}, firstOutDir)
	if err != nil {
		t.Fatalf("writer -> png first Convert: %v", err)
	}
	if filepath.Base(firstResult.Path) != "doc.png" {
		t.Fatalf("first-only path = %q, want doc.png", filepath.Base(firstResult.Path))
	}
	if len(firstResult.Assets) != 0 {
		t.Fatalf("first-only assets = %d, want 0", len(firstResult.Assets))
	}
	w, h = readPNGSize(t, firstResult.Path)
	if w != 20 || h != 10 {
		t.Fatalf("resized first-page PNG size = %dx%d, want 20x10", w, h)
	}
}

func writeSolidPNG(t *testing.T, path string, w, h int, r, g, b uint8) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill := color.RGBA{R: r, G: g, B: b, A: 0xFF}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, fill)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create %s: %v", path, err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}
}

func readPNGSize(t *testing.T, path string) (int, int) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer f.Close()
	cfg, err := png.DecodeConfig(f)
	if err != nil {
		t.Fatalf("decode png config %s: %v", path, err)
	}
	return cfg.Width, cfg.Height
}

func TestConverterServicePDFPages(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	pdftoppmBin := writeExecutable(t, tmpDir, "pdftoppm", `#!/bin/sh
last=""
for arg in "$@"; do
  last="$arg"
done
printf 'rendered-page' > "${last}-01.png"
`)

	cfg := config.DefaultConfig()
	cfg.Set("pdftools.pdftoppm_bin", pdftoppmBin)
	cfg.Set("pdftools.pdftohtml_bin", filepath.Join(tmpDir, "pdftohtml"))
	cfg.Set("libreoffice.tmp_dir", tmpDir)
	svc := NewConverterService(cfg, zap.NewNop())

	pdfData := readFixtureBytes(t, "..", "..", "testdata", "pdf", "pdfjs-contentstream-nocycle.pdf")
	outDir := filepath.Join(tmpDir, "pdf-pages-out")
	assets, err := svc.PDFPages(context.Background(), pdfData, &v1.PDFPagesRequest{Pages: "1"}, outDir)
	if err != nil {
		t.Fatalf("PDFPages: %v", err)
	}
	if len(assets) != 1 || assets[0].Name != "page-1.png" || readFileStr(t, assets[0].Path) != "rendered-page" {
		t.Fatalf("unexpected PDF pages result: %+v", assets)
	}
}

func readFileStr(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}
