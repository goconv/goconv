package service

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	v1 "github.com/goconv/goconv/api/v1"

	"go.uber.org/zap"
)

func TestPandocConvertMarkdownAndDocxFlows(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	pandocBin := writeExecutable(t, tmpDir, "pandoc", `#!/bin/sh
out=""
media=""
while [ $# -gt 0 ]; do
  case "$1" in
    -o)
      out="$2"
      shift 2
      ;;
    --extract-media=*)
      media="${1#--extract-media=}"
      shift
      ;;
    *)
      shift
      ;;
  esac
done
if [ -n "$out" ]; then
  printf 'pandoc-file-output' > "$out"
  exit 0
fi
if [ -n "$media" ]; then
  mkdir -p "$media/media"
  printf 'img' > "$media/media/image.png"
  printf '# converted markdown'
  exit 0
fi
printf '<html>converted</html>'
`)

	p := NewPandocConverter(pandocBin, 5*time.Second, tmpDir, NewLocalCommandRunner(), zap.NewNop())
	outRoot := filepath.Join(tmpDir, "out")

	htmlOut := filepath.Join(outRoot, "html")
	htmlResult, err := p.Convert(context.Background(), []byte("# hi"), "md", "html", nil, htmlOut, "doc")
	if err != nil {
		t.Fatalf("md->html: %v", err)
	}
	if htmlResult.Format != "html" || readFileStr(t, htmlResult.Path) != "<html>converted</html>" {
		t.Fatalf("unexpected html result: %+v", htmlResult)
	}

	docxOut := filepath.Join(outRoot, "docx")
	docxResult, err := p.Convert(context.Background(), []byte("# hi"), "md", "docx", nil, docxOut, "doc")
	if err != nil {
		t.Fatalf("md->docx: %v", err)
	}
	if docxResult.Format != "docx" || readFileStr(t, docxResult.Path) != "pandoc-file-output" {
		t.Fatalf("unexpected docx result: %+v", docxResult)
	}

	mdOut := filepath.Join(outRoot, "md")
	mdResult, err := p.Convert(context.Background(), []byte("fake docx"), "docx", "md", nil, mdOut, "doc")
	if err != nil {
		t.Fatalf("docx->md: %v", err)
	}
	if mdResult.Format != "md" || len(mdResult.Assets) != 1 || mdResult.Assets[0].Name != "image.png" {
		t.Fatalf("unexpected docx->md result: %+v", mdResult)
	}
}

func TestPandocConvertMarkdownToPDFAndUnsupported(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	pandocBin := writeExecutable(t, tmpDir, "pandoc", "#!/bin/sh\nprintf '<html>converted</html>'\n")
	sofficeBin := writeExecutable(t, tmpDir, "soffice", `#!/bin/sh
outdir=""
input=""
while [ $# -gt 0 ]; do
  case "$1" in
    --outdir) outdir="$2"; shift 2 ;;
    *) input="$1"; shift ;;
  esac
done
base=$(basename "$input")
stem=${base%.*}
printf 'pdf-data' > "$outdir/$stem.pdf"
`)

	p := NewPandocConverter(pandocBin, 5*time.Second, tmpDir, NewLocalCommandRunner(), zap.NewNop())
	lo := NewLibreOffice(sofficeBin, tmpDir, 5*time.Second, NewLocalCommandRunner(), zap.NewNop())

	outDir := filepath.Join(tmpDir, "pdf-out")
	result, err := p.Convert(context.Background(), []byte("# hi"), "md", "pdf", lo, outDir, "doc")
	if err != nil {
		t.Fatalf("md->pdf: %v", err)
	}
	if result.Format != "pdf" || readFileStr(t, result.Path) != "pdf-data" {
		t.Fatalf("unexpected md->pdf result: %+v", result)
	}

	_, err = p.Convert(context.Background(), []byte("hi"), "csv", "pdf", lo, outDir, "doc")
	if err == nil {
		t.Fatal("expected unsupported conversion error")
	}
	ce, ok := err.(*ConvertError)
	if !ok || ce.Code != v1.ErrUnsupportedConversion {
		t.Fatalf("error = %#v, want unsupported conversion", err)
	}
}
