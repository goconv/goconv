package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.uber.org/zap"
)

func TestLibreOfficeConvertSuccess(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	bin := writeExecutable(t, tmpDir, "soffice", `#!/bin/sh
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
printf 'converted-%s' "$ext" > "$outdir/$stem.$ext"
printf 'asset-data' > "$outdir/asset.png"
`)

	lo := NewLibreOffice(bin, tmpDir, 5*time.Second, NewLocalCommandRunner(), zap.NewNop())
	result, err := lo.Convert(context.Background(), []byte("hello"), "txt", "pdf")
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}

	mainData, err := os.ReadFile(result.MainFile)
	if err != nil {
		t.Fatalf("read main output: %v", err)
	}
	if string(mainData) != "converted-pdf" {
		t.Fatalf("main output = %q, want converted-pdf", string(mainData))
	}
	if got := filepath.Base(result.Assets["asset.png"]); got != "asset.png" {
		t.Fatalf("asset path = %q, want asset.png", got)
	}

	workDir := result.WorkDir
	profileDir := result.ProfileDir
	result.Cleanup()
	if _, err := os.Stat(workDir); !os.IsNotExist(err) {
		t.Fatalf("work dir should be removed, got: %v", err)
	}
	if _, err := os.Stat(profileDir); !os.IsNotExist(err) {
		t.Fatalf("profile dir should be removed, got: %v", err)
	}
}

func TestLibreOfficeConvertFailure(t *testing.T) {
	t.Parallel()

	tmpDir := t.TempDir()
	bin := writeExecutable(t, tmpDir, "soffice", "#!/bin/sh\necho boom 1>&2\nexit 1\n")

	lo := NewLibreOffice(bin, tmpDir, 5*time.Second, NewLocalCommandRunner(), zap.NewNop())
	_, err := lo.Convert(context.Background(), []byte("hello"), "txt", "pdf")
	if err == nil {
		t.Fatal("expected error")
	}
	assertContains(t, err.Error(), "soffice failed")
}
