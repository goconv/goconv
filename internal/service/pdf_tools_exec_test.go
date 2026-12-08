package service

import (
	"context"
	"path/filepath"
	"testing"

	"go.uber.org/zap"
)

func TestPDFToolsRenderSplitMergeCompress(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	pdftoppmBin := writeExecutable(t, tmpDir, "pdftoppm", `#!/bin/sh
format="png"
last=""
for arg in "$@"; do
  case "$arg" in
    -jpeg) format="jpg" ;;
    -png) format="png" ;;
  esac
  last="$arg"
done
printf 'rendered-page' > "${last}-01.${format}"
`)
	pdftohtmlBin := writeExecutable(t, tmpDir, "pdftohtml", `#!/bin/sh
out=""
for last; do :; done
out="$last"
printf '<html>converted</html>' > "$out"
printf 'asset-data' > "$(dirname "$out")/output-1_1.png"
`)
	gsBin := writeExecutable(t, tmpDir, "gs", `#!/bin/sh
out=""
for arg in "$@"; do
  case "$arg" in
    -dNODISPLAY) printf '3\n'; exit 0 ;;
    -sOutputFile=*) out="${arg#-sOutputFile=}" ;;
  esac
done
printf 'gs-output' > "$out"
`)

	pdfData := readFixtureBytes(t, "..", "..", "testdata", "pdf", "pdfjs-contentstream-nocycle.pdf")
	tools := NewPDFTools(pdftoppmBin, pdftohtmlBin, gsBin, 150, tmpDir, NewLocalCommandRunner(), zap.NewNop())

	outRoot := filepath.Join(tmpDir, "out")

	renderOut := filepath.Join(outRoot, "render")
	rendered, err := tools.RenderPages(context.Background(), pdfData, []int{1}, 0, "png", renderOut)
	if err != nil {
		t.Fatalf("RenderPages: %v", err)
	}
	if len(rendered) != 1 || rendered[0].Name != "page-1.png" || readFileStr(t, rendered[0].Path) != "rendered-page" {
		t.Fatalf("unexpected rendered assets: %+v", rendered)
	}

	htmlOut := filepath.Join(outRoot, "html")
	htmlPath, htmlAssets, err := tools.ConvertToHTML(context.Background(), pdfData, htmlOut)
	if err != nil {
		t.Fatalf("ConvertToHTML: %v", err)
	}
	if readFileStr(t, htmlPath) != "<html>converted</html>" {
		t.Fatalf("html output = %q, want converted html", readFileStr(t, htmlPath))
	}
	if len(htmlAssets) != 1 || htmlAssets[0].Name != "output-1_1.png" || readFileStr(t, htmlAssets[0].Path) != "asset-data" {
		t.Fatalf("unexpected html assets: %+v", htmlAssets)
	}

	splitOut := filepath.Join(outRoot, "split")
	split, err := tools.SplitPDF(context.Background(), pdfData, "1-2,3", splitOut)
	if err != nil {
		t.Fatalf("SplitPDF: %v", err)
	}
	if len(split) != 2 || split[0].Name != "pages_1_2.pdf" || readFileStr(t, split[0].Path) != "gs-output" {
		t.Fatalf("unexpected split assets: %+v", split)
	}

	mergeOut := filepath.Join(outRoot, "merge")
	mergedPath, err := tools.MergePDF(context.Background(), [][]byte{[]byte("a"), []byte("b")}, mergeOut, "merged.pdf")
	if err != nil {
		t.Fatalf("MergePDF: %v", err)
	}
	if readFileStr(t, mergedPath) != "gs-output" {
		t.Fatalf("merged output = %q, want gs-output", readFileStr(t, mergedPath))
	}

	compressOut := filepath.Join(outRoot, "compress")
	compressedPath, err := tools.CompressPDF(context.Background(), pdfData, "ebook", compressOut, "compressed.pdf")
	if err != nil {
		t.Fatalf("CompressPDF: %v", err)
	}
	if readFileStr(t, compressedPath) != "gs-output" {
		t.Fatalf("compressed output = %q, want gs-output", readFileStr(t, compressedPath))
	}
}

func TestPDFToolsRenderAllPages(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	pdftoppmBin := writeExecutable(t, tmpDir, "pdftoppm", `#!/bin/sh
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
  printf 'single-page' > "${last}-01.png"
else
  printf 'page-one' > "${last}-1.png"
  printf 'page-two' > "${last}-2.png"
  printf 'page-three' > "${last}-3.png"
fi
`)

	pdfData := readFixtureBytes(t, "..", "..", "testdata", "pdf", "pdfjs-contentstream-nocycle.pdf")
	tools := NewPDFTools(pdftoppmBin, filepath.Join(tmpDir, "pdftohtml"), filepath.Join(tmpDir, "gs"), 150, tmpDir, NewLocalCommandRunner(), zap.NewNop())

	outDir := filepath.Join(tmpDir, "all-pages")
	assets, err := tools.RenderAllPages(context.Background(), pdfData, 0, "png", outDir)
	if err != nil {
		t.Fatalf("RenderAllPages: %v", err)
	}
	if len(assets) != 3 {
		t.Fatalf("RenderAllPages returned %d assets, want 3", len(assets))
	}
	for i, want := range []struct {
		name string
		body string
	}{
		{"page-1.png", "page-one"},
		{"page-2.png", "page-two"},
		{"page-3.png", "page-three"},
	} {
		if assets[i].Name != want.name {
			t.Fatalf("asset %d name = %q, want %q", i, assets[i].Name, want.name)
		}
		if readFileStr(t, assets[i].Path) != want.body {
			t.Fatalf("asset %d body = %q, want %q", i, readFileStr(t, assets[i].Path), want.body)
		}
	}
}

func TestPDFToolsCompressRejectsInvalidQuality(t *testing.T) {
	t.Parallel()

	tools := NewPDFTools(filepath.Join(t.TempDir(), "pdftoppm"), filepath.Join(t.TempDir(), "pdftohtml"), filepath.Join(t.TempDir(), "gs"), 150, t.TempDir(), NewLocalCommandRunner(), zap.NewNop())
	_, err := tools.CompressPDF(context.Background(), []byte("pdf"), "bad", t.TempDir(), "out.pdf")
	if err == nil {
		t.Fatal("expected invalid quality error")
	}
	assertContains(t, err.Error(), "invalid quality")
}

func TestPDFToolsRejectsUnsupportedRenderFormat(t *testing.T) {
	t.Parallel()

	tools := NewPDFTools(filepath.Join(t.TempDir(), "pdftoppm"), filepath.Join(t.TempDir(), "pdftohtml"), filepath.Join(t.TempDir(), "gs"), 150, t.TempDir(), NewLocalCommandRunner(), zap.NewNop())
	if _, err := tools.RenderPages(context.Background(), []byte("pdf"), []int{1}, 150, "webp", t.TempDir()); err == nil {
		t.Fatal("RenderPages accepted unsupported webp format")
	}
	if _, err := tools.RenderAllPages(context.Background(), []byte("pdf"), 150, "gif", t.TempDir()); err == nil {
		t.Fatal("RenderAllPages accepted unsupported gif format")
	}
}
