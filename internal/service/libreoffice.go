package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"go.uber.org/zap"
)

// LibreOffice wraps soffice exec calls.
type LibreOffice struct {
	bin     string
	tmpDir  string
	timeout time.Duration
	runner  CommandRunner
	logger  *zap.Logger
}

func NewLibreOffice(bin string, tmpDir string, timeout time.Duration, runner CommandRunner, logger *zap.Logger) *LibreOffice {
	return &LibreOffice{bin: resolveToolBinary(bin, defaultLibreOfficeBin), tmpDir: tmpDir, timeout: timeout, runner: runner, logger: logger}
}

// ConvertResult holds the output of a LibreOffice conversion.
type LOConvertResult struct {
	MainFile   string            // path to main output file
	Assets     map[string]string // name -> path of companion files (images etc.)
	WorkDir    string            // caller must cleanup
	ProfileDir string            // caller must cleanup
}

// Convert runs soffice --convert-to with an isolated profile.
func (lo *LibreOffice) Convert(ctx context.Context, inputData []byte, inputExt, filter string) (*LOConvertResult, error) {
	start := time.Now()

	profile, err := NewProfile(lo.tmpDir)
	if err != nil {
		return nil, err
	}

	workDir, err := NewWorkDir(lo.tmpDir)
	if err != nil {
		profile.Cleanup()
		return nil, err
	}

	inputPath := filepath.Join(workDir, "input."+inputExt)
	if err := os.WriteFile(inputPath, inputData, 0o600); err != nil {
		profile.Cleanup()
		os.RemoveAll(workDir)
		return nil, fmt.Errorf("write input file: %w", err)
	}

	timeout := lo.timeout
	if timeout == 0 {
		timeout = 120 * time.Second
	}
	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	cmdResult, err := lo.runner.Run(execCtx, CommandSpec{
		Bin: lo.bin,
		Args: []string{
			"--headless",
			profile.UserInstallationArg(),
			"--convert-to", filter,
			"--outdir", workDir,
			inputPath,
		},
		Dir:    workDir,
		Mounts: []string{profile.Dir},
	})
	duration := time.Since(start)

	stderrSnippet := commandOutputSnippet(cmdResult)

	lo.logger.Info("soffice exec",
		zap.String("input_ext", inputExt),
		zap.String("filter", filter),
		zap.Int("input_bytes", len(inputData)),
		zap.Duration("duration", duration),
		zap.Error(err),
		zap.String("stderr", stderrSnippet),
	)

	if err != nil {
		profile.Cleanup()
		os.RemoveAll(workDir)
		if execCtx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("soffice timeout after %s", timeout)
		}
		return nil, fmt.Errorf("soffice failed: %w (%s)", err, stderrSnippet)
	}

	// Find output files (everything except input)
	entries, _ := os.ReadDir(workDir)
	result := &LOConvertResult{
		Assets:     make(map[string]string),
		WorkDir:    workDir,
		ProfileDir: profile.Dir,
	}

	for _, e := range entries {
		if e.IsDir() || e.Name() == filepath.Base(inputPath) {
			continue
		}
		name := e.Name()
		path := filepath.Join(workDir, name)

		// The main output has the same base name as input
		baseName := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(filepath.Base(inputPath)))
		if strings.HasPrefix(name, baseName+".") && result.MainFile == "" {
			result.MainFile = path
		} else {
			result.Assets[name] = path
		}
	}

	if result.MainFile == "" {
		// Fallback: pick the first non-input file
		for _, e := range entries {
			if !e.IsDir() && e.Name() != filepath.Base(inputPath) {
				result.MainFile = filepath.Join(workDir, e.Name())
				break
			}
		}
	}

	if result.MainFile == "" {
		profile.Cleanup()
		os.RemoveAll(workDir)
		return nil, fmt.Errorf("soffice produced no output")
	}

	return result, nil
}

// Cleanup releases resources from a conversion result.
func (r *LOConvertResult) Cleanup() {
	if r == nil {
		return
	}
	if r.WorkDir != "" {
		os.RemoveAll(r.WorkDir)
	}
	if r.ProfileDir != "" {
		os.RemoveAll(r.ProfileDir)
	}
}
