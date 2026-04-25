package goconv

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// LocalFallback converts documents using a local LibreOffice binary
// when the goconv service is unreachable.
type LocalFallback struct {
	soffficeBin string
}

// NewLocalFallback creates a fallback that uses a local soffice binary.
func NewLocalFallback() *LocalFallback {
	bin := findBinary("soffice", []string{
		"/usr/bin/soffice",
		"/usr/local/bin/soffice",
		"/opt/homebrew/bin/soffice",
		"/Applications/LibreOffice.app/Contents/MacOS/soffice",
	})
	return &LocalFallback{soffficeBin: bin}
}

// Convert performs a local soffice conversion as a fallback.
func (f *LocalFallback) Convert(ctx context.Context, req ConvertRequest) (result *ConvertResult, err error) {
	if f.soffficeBin == "" {
		return nil, fmt.Errorf("local soffice not found, goconv service unreachable")
	}

	start := time.Now()
	tmpDir, err := os.MkdirTemp("", "goconv-fallback-*")
	if err != nil {
		return nil, fmt.Errorf("create temp dir: %w", err)
	}
	// If we return an error we must clean up tmpDir ourselves; on the success
	// path ownership of tmpDir transfers to the caller via result.Cleanup.
	defer func() {
		if err != nil {
			os.RemoveAll(tmpDir)
		}
	}()

	inputPath := filepath.Join(tmpDir, req.FileName)
	if err = os.WriteFile(inputPath, req.FileData, 0o600); err != nil {
		return nil, fmt.Errorf("write input: %w", err)
	}

	profileDir, err := os.MkdirTemp("", "goconv-profile-*")
	if err != nil {
		return nil, fmt.Errorf("create profile dir: %w", err)
	}
	defer os.RemoveAll(profileDir)

	outDir := filepath.Join(tmpDir, "out")
	if err = os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("create output dir: %w", err)
	}

	loFilter := mapTargetToFilter(req.TargetFormat)
	args := []string{
		"-env:UserInstallation=file://" + profileDir,
		"--headless",
		"--convert-to", loFilter,
		"--outdir", outDir,
		inputPath,
	}

	cmd := exec.CommandContext(ctx, f.soffficeBin, args...)
	output, runErr := cmd.CombinedOutput()
	if runErr != nil {
		err = fmt.Errorf("soffice failed: %w, output: %s", runErr, string(output))
		return nil, err
	}

	entries, _ := os.ReadDir(outDir)
	if len(entries) == 0 {
		err = fmt.Errorf("no output files produced")
		return nil, err
	}

	outPath := filepath.Join(outDir, entries[0].Name())
	ext := strings.TrimPrefix(filepath.Ext(outPath), ".")

	tmpDirForCleanup := tmpDir
	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			os.RemoveAll(tmpDirForCleanup)
		})
	}

	return &ConvertResult{
		Format:      ext,
		URL:         "file://" + outPath,
		ContentType: mimeForExt(ext),
		Meta: Meta{
			SourceFormat: strings.TrimPrefix(filepath.Ext(req.FileName), "."),
			DurationMs:   time.Since(start).Milliseconds(),
		},
		Cleanup: cleanup,
	}, nil
}

func findBinary(name string, candidates []string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func mapTargetToFilter(target string) string {
	switch target {
	case "pdf":
		return "pdf"
	case "docx":
		return "docx"
	case "html", "xhtml":
		return "html"
	case "txt":
		return "txt"
	case "xlsx":
		return "xlsx"
	case "csv":
		return "csv"
	case "pptx":
		return "pptx"
	case "png":
		return "png"
	case "jpg", "jpeg":
		return "jpg"
	default:
		return target
	}
}

func mimeForExt(ext string) string {
	switch ext {
	case "pdf":
		return "application/pdf"
	case "docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case "xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case "pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	case "html", "xhtml":
		return "text/html"
	case "txt":
		return "text/plain"
	case "csv":
		return "text/csv"
	case "md":
		return "text/markdown"
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	default:
		return "application/octet-stream"
	}
}
