package goconv

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalFallbackConvert(t *testing.T) {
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
printf 'fallback-%s' "$filter" > "$outdir/$stem.$filter"
`)

	fallback := &LocalFallback{soffficeBin: bin}
	result, err := fallback.Convert(context.Background(), ConvertRequest{
		FileName:     "note.txt",
		FileData:     []byte("hello"),
		TargetFormat: "pdf",
	})
	if err != nil {
		t.Fatalf("Convert: %v", err)
	}
	if result.Format != "pdf" || result.URL == "" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.Cleanup == nil {
		t.Fatal("expected non-nil Cleanup on success")
	}
	localPath := strings.TrimPrefix(result.URL, "file://")
	data, err := os.ReadFile(localPath)
	if err != nil {
		t.Fatalf("read fallback output: %v", err)
	}
	if string(data) != "fallback-pdf" {
		t.Fatalf("fallback output = %q, want fallback-pdf", string(data))
	}
	if result.ContentType != "application/pdf" || result.Meta.SourceFormat != "txt" {
		t.Fatalf("unexpected metadata: %+v", result)
	}
	// Cleanup must remove the temp directory backing the URL and be
	// idempotent so callers can defer it unconditionally.
	result.Cleanup()
	result.Cleanup()
	if _, err := os.Stat(localPath); !os.IsNotExist(err) {
		t.Fatalf("expected local file removed after Cleanup, stat err = %v", err)
	}
}

func TestLocalFallbackConvertFailsWithoutBinary(t *testing.T) {
	t.Parallel()

	_, err := (&LocalFallback{}).Convert(context.Background(), ConvertRequest{})
	if err == nil {
		t.Fatal("expected missing binary error")
	}
}

func TestFindBinaryAndMimeHelpers(t *testing.T) {
	tmpDir := t.TempDir()
	binPath := writeExecutable(t, tmpDir, "custom-binary", "#!/bin/sh\nexit 0\n")

	if got := findBinary("missing-binary", []string{filepath.Join(tmpDir, "nope"), binPath}); got != binPath {
		t.Fatalf("findBinary = %q, want %q", got, binPath)
	}
	if got := mapTargetToFilter("jpeg"); got != "jpg" {
		t.Fatalf("mapTargetToFilter(jpeg) = %q, want jpg", got)
	}
	if got := mimeForExt("png"); got != "image/png" {
		t.Fatalf("mimeForExt(png) = %q, want image/png", got)
	}
	if got := mimeForExt("unknown"); got != "application/octet-stream" {
		t.Fatalf("mimeForExt(unknown) = %q, want application/octet-stream", got)
	}

	pathEnv := os.Getenv("PATH")
	t.Setenv("PATH", tmpDir+string(os.PathListSeparator)+pathEnv)
	if got := findBinary("custom-binary", nil); got == "" {
		t.Fatal("findBinary should discover PATH binary")
	}
}
