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
	return lo.convert(ctx, inputData, inputExt, filter, "")
}

func (lo *LibreOffice) convert(ctx context.Context, inputData []byte, inputExt, filter, inputFilter string) (*LOConvertResult, error) {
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
	outputDir := filepath.Join(workDir, "output")
	if err := os.Mkdir(outputDir, 0o700); err != nil {
		profile.Cleanup()
		os.RemoveAll(workDir)
		return nil, fmt.Errorf("create output directory: %w", err)
	}

	timeout := lo.timeout
	if timeout == 0 {
		timeout = 120 * time.Second
	}
	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := []string{"--headless", profile.UserInstallationArg()}
	if inputFilter != "" {
		args = append(args, "--infilter="+inputFilter)
	}
	args = append(args, "--convert-to", filter, "--outdir", outputDir, inputPath)
	cmdResult, err := lo.runner.Run(execCtx, CommandSpec{
		Bin:    lo.bin,
		Args:   args,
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

	entries, _ := os.ReadDir(outputDir)
	result := &LOConvertResult{
		Assets:     make(map[string]string),
		WorkDir:    workDir,
		ProfileDir: profile.Dir,
	}

	outputExt, _, _ := strings.Cut(filter, ":")
	mainName := "input." + outputExt
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		path := filepath.Join(outputDir, name)
		if name == mainName {
			result.MainFile = path
		} else {
			result.Assets[name] = path
		}
	}

	if result.MainFile == "" {
		// Some filters add a suffix, such as a sheet name on CSV export.
		for _, e := range entries {
			if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), "."+outputExt) {
				result.MainFile = filepath.Join(outputDir, e.Name())
				delete(result.Assets, e.Name())
				break
			}
		}
	}

	if result.MainFile == "" {
		profile.Cleanup()
		os.RemoveAll(workDir)
		if stderrSnippet != "" {
			return nil, fmt.Errorf("soffice produced no %s output: %s", outputExt, stderrSnippet)
		}
		return nil, fmt.Errorf("soffice produced no %s output", outputExt)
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
