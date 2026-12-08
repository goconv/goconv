package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	v1 "github.com/goconv/goconv/api/v1"

	"go.uber.org/zap"
)

// PandocConverter wraps pandoc exec calls and writes results straight to the
// caller-supplied output directory.
type PandocConverter struct {
	bin     string
	timeout time.Duration
	tmpDir  string
	runner  CommandRunner
	logger  *zap.Logger
}

func NewPandocConverter(bin string, timeout time.Duration, tmpDir string, runner CommandRunner, logger *zap.Logger) *PandocConverter {
	if timeout == 0 {
		timeout = 60 * time.Second
	}
	return &PandocConverter{bin: resolveToolBinary(bin, defaultPandocBin), timeout: timeout, tmpDir: tmpDir, runner: runner, logger: logger}
}

// Convert performs pandoc-based conversions.
func (p *PandocConverter) Convert(ctx context.Context, inputData []byte, source, target string, lo *LibreOffice, outDir, stem string) (*v1.ConvertResult, error) {
	switch {
	case source == "md" && target == "html":
		return p.mdToHTML(ctx, inputData, outDir, stem)
	case source == "md" && (target == "docx" || target == "epub"):
		return p.mdToFile(ctx, inputData, target, outDir, stem)
	case source == "md" && target == "pdf":
		return p.mdToPDF(ctx, inputData, lo, outDir, stem)
	case source == "html" && target == "md":
		return p.htmlToMd(ctx, inputData, outDir, stem)
	case source == "docx" && target == "md":
		return p.docxToMd(ctx, inputData, outDir, stem)
	case source == "md" && target == "odt":
		return p.mdToFile(ctx, inputData, target, outDir, stem)
	case source == "md" && target == "rtf":
		return p.mdToFile(ctx, inputData, target, outDir, stem)
	case source == "html" && target == "pptx":
		return p.convertToFile(ctx, inputData, "html", target, outDir, stem)
	case source == "md" && target == "txt":
		return p.toPlain(ctx, inputData, "markdown", outDir, stem)
	case source == "html" && target == "txt":
		return p.toPlain(ctx, inputData, "html", outDir, stem)
	default:
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: fmt.Sprintf("pandoc cannot convert %s → %s", source, target)}
	}
}

func (p *PandocConverter) mdToHTML(ctx context.Context, data []byte, outDir, stem string) (*v1.ConvertResult, error) {
	out, err := p.runStdin(ctx, data, "-f", "markdown", "-t", "html5", "--standalone")
	if err != nil {
		return nil, err
	}
	path, werr := writeBytes(outDir, stem+".html", out)
	if werr != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: werr.Error()}
	}
	return &v1.ConvertResult{
		Format:      "html",
		Path:        path,
		ContentType: "text/html; charset=utf-8",
		Meta:        v1.Meta{Quality: "lossless"},
	}, nil
}

func (p *PandocConverter) mdToFile(ctx context.Context, data []byte, target, outDir, stem string) (*v1.ConvertResult, error) {
	return p.convertToFile(ctx, data, "markdown", target, outDir, stem)
}

func (p *PandocConverter) convertToFile(ctx context.Context, data []byte, source, target, outDir, stem string) (*v1.ConvertResult, error) {
	workDir, err := NewWorkDir(p.tmpDir)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	defer mustRemoveAll(workDir)

	outPath := filepath.Join(workDir, "output."+target)
	args := []string{"-f", source, "-t", target, "-o", outPath}
	if target == "rtf" {
		args = append(args, "--standalone")
	}
	if err := p.runWithOutput(ctx, data, outPath, args...); err != nil {
		return nil, err
	}

	finalPath, err := promoteFile(outPath, outDir, stem+"."+target)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}

	ct := defaultContentType(target)
	return &v1.ConvertResult{
		Format:      target,
		Path:        finalPath,
		ContentType: ct,
		Meta:        v1.Meta{Quality: "lossless"},
	}, nil
}

// mdToPDF chains: md → html (pandoc) → pdf (soffice).
func (p *PandocConverter) mdToPDF(ctx context.Context, data []byte, lo *LibreOffice, outDir, stem string) (*v1.ConvertResult, error) {
	htmlOut, err := p.runStdin(ctx, data, "-f", "markdown", "-t", "html5", "--standalone")
	if err != nil {
		return nil, err
	}

	loResult, err := lo.Convert(ctx, htmlOut, "html", "pdf")
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("html→pdf: %v", err)}
	}
	defer loResult.Cleanup()

	finalPath, err := promoteFile(loResult.MainFile, outDir, stem+".pdf")
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}

	return &v1.ConvertResult{
		Format:      "pdf",
		Path:        finalPath,
		ContentType: "application/pdf",
		Meta:        v1.Meta{Quality: "lossless"},
	}, nil
}

func (p *PandocConverter) htmlToMd(ctx context.Context, data []byte, outDir, stem string) (*v1.ConvertResult, error) {
	out, err := p.runStdin(ctx, data, "-f", "html", "-t", "gfm")
	if err != nil {
		return nil, err
	}
	path, werr := writeBytes(outDir, stem+".md", out)
	if werr != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: werr.Error()}
	}
	return &v1.ConvertResult{
		Format:      "md",
		Path:        path,
		ContentType: "text/markdown; charset=utf-8",
		Meta:        v1.Meta{Quality: "lossless"},
	}, nil
}

func (p *PandocConverter) docxToMd(ctx context.Context, data []byte, outDir, stem string) (*v1.ConvertResult, error) {
	workDir, err := NewWorkDir(p.tmpDir)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	defer mustRemoveAll(workDir)

	inputPath := filepath.Join(workDir, "input.docx")
	if err := os.WriteFile(inputPath, data, 0o600); err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}

	mediaDir := filepath.Join(workDir, "media")

	execCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	cmdResult, err := p.runner.Run(execCtx, CommandSpec{
		Bin: p.bin,
		Args: []string{
			"-f", "docx", "-t", "gfm",
			"--extract-media=" + workDir,
			inputPath,
		},
		Dir: workDir,
	})
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("pandoc docx→md: %v (%s)", err, commandOutputSnippet(cmdResult))}
	}

	mdPath, werr := writeBytes(outDir, stem+".md", cmdResult.Stdout)
	if werr != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: werr.Error()}
	}

	result := &v1.ConvertResult{
		Format:      "md",
		Path:        mdPath,
		ContentType: "text/markdown; charset=utf-8",
		Meta:        v1.Meta{Quality: "lossless"},
	}

	if entries, err := os.ReadDir(mediaDir); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			srcPath := filepath.Join(mediaDir, e.Name())
			finalPath, pErr := promoteFile(srcPath, outDir, e.Name())
			if pErr != nil {
				continue
			}
			result.Assets = append(result.Assets, v1.Asset{
				Name:        filepath.Base(finalPath),
				ContentType: pandocAssetCT(filepath.Ext(finalPath)),
				Path:        finalPath,
			})
		}
	}

	return result, nil
}

func (p *PandocConverter) toPlain(ctx context.Context, data []byte, source, outDir, stem string) (*v1.ConvertResult, error) {
	out, err := p.runStdin(ctx, data, "-f", source, "-t", "plain")
	if err != nil {
		return nil, err
	}
	path, werr := writeBytes(outDir, stem+".txt", out)
	if werr != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: werr.Error()}
	}
	return &v1.ConvertResult{
		Format:      "txt",
		Path:        path,
		ContentType: "text/plain; charset=utf-8",
		Meta:        v1.Meta{Quality: "lossless"},
	}, nil
}

// runStdin executes pandoc reading from stdin and returns stdout bytes.
func (p *PandocConverter) runStdin(ctx context.Context, input []byte, args ...string) ([]byte, error) {
	execCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	result, err := p.runner.Run(execCtx, CommandSpec{
		Bin:   p.bin,
		Args:  args,
		Stdin: input,
	})
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("pandoc: %v (%s)", err, commandOutputSnippet(result))}
	}
	return result.Stdout, nil
}

// runWithOutput executes pandoc with a file-based input/output.
func (p *PandocConverter) runWithOutput(ctx context.Context, input []byte, outPath string, args ...string) error {
	execCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()

	workDir := filepath.Dir(outPath)
	inputPath := filepath.Join(workDir, "input.md")
	if err := os.WriteFile(inputPath, input, 0o600); err != nil {
		return &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}

	finalArgs := append([]string{}, args...)
	finalArgs = append(finalArgs, inputPath)

	result, err := p.runner.Run(execCtx, CommandSpec{
		Bin:  p.bin,
		Args: finalArgs,
		Dir:  workDir,
	})
	if err != nil {
		return &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("pandoc: %v (%s)", err, commandOutputSnippet(result))}
	}
	return nil
}

func pandocAssetCT(ext string) string {
	switch strings.ToLower(ext) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}
