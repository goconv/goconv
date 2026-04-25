package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"go.uber.org/zap"
)

// PDFTools wraps pdftoppm, pdftohtml, and ghostscript invocations. All public
// methods accept a destination directory and produce files directly at that
// location so the caller can serve them without re-encoding.
type PDFTools struct {
	pdftoppmBin  string
	pdftohtmlBin string
	gsBin        string
	defaultDPI   int
	tmpDir       string
	runner       CommandRunner
	logger       *zap.Logger
}

// MaxRenderDPI is the hard cap applied to any user-supplied DPI value. Very
// large DPIs can easily consume gigabytes of RAM per page and must never be
// accepted from untrusted input.
const MaxRenderDPI = 600

// MaxPagesPerRequest caps how many pages a single request may materialise.
// Each page in RenderPages spawns an independent pdftoppm subprocess, so the
// bound protects against argument-driven DoS (e.g. "pages=1-9999999").
const MaxPagesPerRequest = 1000

// clampDPI returns a safe DPI, substituting fallback when value is non-positive
// and capping at MaxRenderDPI.
func clampDPI(value, fallback int) int {
	if value <= 0 {
		value = fallback
	}
	if value > MaxRenderDPI {
		value = MaxRenderDPI
	}
	if value <= 0 {
		value = 150
	}
	return value
}

func NewPDFTools(pdftoppmBin, pdftohtmlBin, gsBin string, defaultDPI int, tmpDir string, runner CommandRunner, logger *zap.Logger) *PDFTools {
	defaultDPI = clampDPI(defaultDPI, 150)
	return &PDFTools{
		pdftoppmBin:  resolveToolBinary(pdftoppmBin, defaultPDFToPPMBin),
		pdftohtmlBin: resolveToolBinary(pdftohtmlBin, defaultPDFToHTMLBin),
		gsBin:        resolveToolBinary(gsBin, defaultGhostscriptBin),
		defaultDPI:   defaultDPI,
		tmpDir:       tmpDir,
		runner:       runner,
		logger:       logger,
	}
}

// Asset describes a single produced file on the server's local filesystem.
type Asset struct {
	Name        string
	ContentType string
	Path        string
}

// RenderPages renders the requested PDF pages to images inside outDir.
func (t *PDFTools) RenderPages(ctx context.Context, pdfData []byte, pages []int, dpi int, format, outDir string) ([]Asset, error) {
	dpi = clampDPI(dpi, t.defaultDPI)
	if len(pages) > MaxPagesPerRequest {
		pages = pages[:MaxPagesPerRequest]
	}
	if format == "" {
		format = "png"
	}
	format = strings.ToLower(format)
	if format == "jpeg" {
		format = "jpg"
	}

	workDir, err := NewWorkDir(t.tmpDir)
	if err != nil {
		return nil, err
	}
	defer mustRemoveAll(workDir)

	pdfPath := filepath.Join(workDir, "input.pdf")
	if err := os.WriteFile(pdfPath, pdfData, 0o600); err != nil {
		return nil, fmt.Errorf("write pdf: %w", err)
	}

	if err := ensureDir(outDir); err != nil {
		return nil, err
	}

	ct := defaultContentType(format)
	if ct == "application/octet-stream" {
		ct = "image/" + format
	}

	var assets []Asset
	for _, page := range pages {
		outPrefix := filepath.Join(workDir, fmt.Sprintf("page-%d", page))

		args := []string{
			"-f", strconv.Itoa(page),
			"-l", strconv.Itoa(page),
			"-r", strconv.Itoa(dpi),
		}
		switch format {
		case "png":
			args = append(args, "-png")
		case "jpg":
			args = append(args, "-jpeg")
		default:
			args = append(args, "-png")
			format = "png"
			ct = "image/png"
		}
		args = append(args, pdfPath, outPrefix)

		result, err := t.runner.Run(ctx, CommandSpec{
			Bin:  t.pdftoppmBin,
			Args: args,
			Dir:  workDir,
		})
		if err != nil {
			t.logger.Warn("pdftoppm failed",
				zap.Int("page", page),
				zap.Error(err),
				zap.String("stderr", commandOutputSnippet(result)),
			)
			continue
		}

		matches, _ := filepath.Glob(outPrefix + "*")
		for _, match := range matches {
			finalName := fmt.Sprintf("page-%d.%s", page, format)
			finalPath, err := promoteFile(match, outDir, finalName)
			if err != nil {
				t.logger.Warn("promote page image",
					zap.Int("page", page),
					zap.String("src", match),
					zap.Error(err),
				)
				continue
			}
			assets = append(assets, Asset{
				Name:        filepath.Base(finalPath),
				ContentType: ct,
				Path:        finalPath,
			})
		}
	}

	return assets, nil
}

// pdftoppmPageNumRE extracts the trailing page number pdftoppm appends to the
// output prefix (e.g. "out-01.png" → 1, "out-003.jpg" → 3).
var pdftoppmPageNumRE = regexp.MustCompile(`-(\d+)\.[^.]+$`)

// RenderAllPages renders every page of the PDF via a single pdftoppm
// invocation. Files are returned sorted ascending by page number.
func (t *PDFTools) RenderAllPages(ctx context.Context, pdfData []byte, dpi int, format, outDir string) ([]Asset, error) {
	dpi = clampDPI(dpi, t.defaultDPI)
	if format == "" {
		format = "png"
	}
	format = strings.ToLower(format)
	if format == "jpeg" {
		format = "jpg"
	}

	workDir, err := NewWorkDir(t.tmpDir)
	if err != nil {
		return nil, err
	}
	defer mustRemoveAll(workDir)

	pdfPath := filepath.Join(workDir, "input.pdf")
	if err := os.WriteFile(pdfPath, pdfData, 0o600); err != nil {
		return nil, fmt.Errorf("write pdf: %w", err)
	}

	if err := ensureDir(outDir); err != nil {
		return nil, err
	}

	ct := "image/" + format
	if format == "jpg" {
		ct = "image/jpeg"
	}

	outPrefix := filepath.Join(workDir, "page")

	args := []string{"-r", strconv.Itoa(dpi)}
	switch format {
	case "png":
		args = append(args, "-png")
	case "jpg":
		args = append(args, "-jpeg")
	default:
		args = append(args, "-png")
		format = "png"
		ct = "image/png"
	}
	args = append(args, pdfPath, outPrefix)

	result, err := t.runner.Run(ctx, CommandSpec{
		Bin:  t.pdftoppmBin,
		Args: args,
		Dir:  workDir,
	})
	if err != nil {
		return nil, fmt.Errorf("pdftoppm failed: %w (%s)", err, commandOutputSnippet(result))
	}

	matches, _ := filepath.Glob(outPrefix + "-*." + format)
	if len(matches) == 0 {
		return nil, fmt.Errorf("pdftoppm produced no pages")
	}

	type rendered struct {
		path string
		page int
	}
	entries := make([]rendered, 0, len(matches))
	for _, m := range matches {
		page := 0
		if sub := pdftoppmPageNumRE.FindStringSubmatch(m); len(sub) == 2 {
			if n, convErr := strconv.Atoi(sub[1]); convErr == nil {
				page = n
			}
		}
		entries = append(entries, rendered{path: m, page: page})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].page < entries[j].page })

	assets := make([]Asset, 0, len(entries))
	for i, entry := range entries {
		page := entry.page
		if page <= 0 {
			page = i + 1
		}
		finalName := fmt.Sprintf("page-%d.%s", page, format)
		finalPath, err := promoteFile(entry.path, outDir, finalName)
		if err != nil {
			t.logger.Warn("promote page image",
				zap.Int("page", page),
				zap.String("src", entry.path),
				zap.Error(err),
			)
			continue
		}
		assets = append(assets, Asset{
			Name:        filepath.Base(finalPath),
			ContentType: ct,
			Path:        finalPath,
		})
	}

	return assets, nil
}

// ConvertToHTML converts a PDF to HTML inside outDir. Returns the HTML path
// plus any sidecar assets (typically extracted images).
func (t *PDFTools) ConvertToHTML(ctx context.Context, pdfData []byte, outDir string) (string, []Asset, error) {
	workDir, err := NewWorkDir(t.tmpDir)
	if err != nil {
		return "", nil, err
	}
	defer mustRemoveAll(workDir)

	if err := ensureDir(outDir); err != nil {
		return "", nil, err
	}

	pdfPath := filepath.Join(workDir, "input.pdf")
	outPath := filepath.Join(workDir, "output.html")
	if err := os.WriteFile(pdfPath, pdfData, 0o600); err != nil {
		return "", nil, fmt.Errorf("write pdf: %w", err)
	}

	result, err := t.runner.Run(ctx, CommandSpec{
		Bin: t.pdftohtmlBin,
		Args: []string{
			"-enc", "UTF-8",
			"-noframes",
			"-s",
			pdfPath,
			outPath,
		},
		Dir: workDir,
	})
	if err != nil {
		return "", nil, fmt.Errorf("pdftohtml failed: %w (%s)", err, commandOutputSnippet(result))
	}

	htmlPath, err := promoteFile(outPath, outDir, "output.html")
	if err != nil {
		return "", nil, fmt.Errorf("promote html: %w", err)
	}

	entries, err := os.ReadDir(workDir)
	if err != nil {
		return htmlPath, nil, fmt.Errorf("read html asset dir: %w", err)
	}

	assets := make([]Asset, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if name == "input.pdf" {
			continue
		}
		srcPath := filepath.Join(workDir, name)
		finalPath, pErr := promoteFile(srcPath, outDir, name)
		if pErr != nil {
			continue
		}
		assets = append(assets, Asset{
			Name:        filepath.Base(finalPath),
			ContentType: defaultContentType(filepath.Ext(finalPath)),
			Path:        finalPath,
		})
	}

	return htmlPath, assets, nil
}

// SplitPDF splits a PDF into per-range PDFs inside outDir.
func (t *PDFTools) SplitPDF(ctx context.Context, pdfData []byte, ranges, outDir string) ([]Asset, error) {
	workDir, err := NewWorkDir(t.tmpDir)
	if err != nil {
		return nil, err
	}
	defer mustRemoveAll(workDir)

	if err := ensureDir(outDir); err != nil {
		return nil, err
	}

	pdfPath := filepath.Join(workDir, "input.pdf")
	if err := os.WriteFile(pdfPath, pdfData, 0o600); err != nil {
		return nil, fmt.Errorf("write pdf: %w", err)
	}

	rangeList := strings.Split(ranges, ",")
	var assets []Asset

	for i, r := range rangeList {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}

		outPath := filepath.Join(workDir, fmt.Sprintf("split-%d.pdf", i+1))

		parts := strings.SplitN(r, "-", 2)
		firstPage, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || firstPage < 1 {
			t.logger.Warn("skip invalid split range", zap.String("range", r))
			continue
		}
		lastPage := firstPage
		if len(parts) == 2 {
			lp, err := strconv.Atoi(strings.TrimSpace(parts[1]))
			if err != nil || lp < firstPage {
				t.logger.Warn("skip invalid split range", zap.String("range", r))
				continue
			}
			lastPage = lp
		}

		result, err := t.runner.Run(ctx, CommandSpec{
			Bin: t.gsBin,
			Args: []string{
				"-sDEVICE=pdfwrite",
				"-dNOPAUSE", "-dBATCH", "-dQUIET",
				fmt.Sprintf("-dFirstPage=%d", firstPage),
				fmt.Sprintf("-dLastPage=%d", lastPage),
				fmt.Sprintf("-sOutputFile=%s", outPath),
				pdfPath,
			},
			Dir: workDir,
		})
		if err != nil {
			t.logger.Warn("gs split failed",
				zap.String("range", r),
				zap.Error(err),
				zap.String("stderr", commandOutputSnippet(result)),
			)
			continue
		}

		finalName := fmt.Sprintf("pages_%s.pdf", strings.ReplaceAll(r, "-", "_"))
		finalPath, err := promoteFile(outPath, outDir, finalName)
		if err != nil {
			continue
		}
		assets = append(assets, Asset{
			Name:        filepath.Base(finalPath),
			ContentType: "application/pdf",
			Path:        finalPath,
		})
	}

	return assets, nil
}

// MergePDF merges multiple PDF files into outDir as outName.
func (t *PDFTools) MergePDF(ctx context.Context, pdfDatas [][]byte, outDir, outName string) (string, error) {
	workDir, err := NewWorkDir(t.tmpDir)
	if err != nil {
		return "", err
	}
	defer mustRemoveAll(workDir)

	if err := ensureDir(outDir); err != nil {
		return "", err
	}

	var inputPaths []string
	for i, data := range pdfDatas {
		p := filepath.Join(workDir, fmt.Sprintf("input-%d.pdf", i))
		if err := os.WriteFile(p, data, 0o600); err != nil {
			return "", fmt.Errorf("write pdf %d: %w", i, err)
		}
		inputPaths = append(inputPaths, p)
	}

	outPath := filepath.Join(workDir, "merged.pdf")

	args := []string{
		"-sDEVICE=pdfwrite",
		"-dNOPAUSE", "-dBATCH", "-dQUIET",
		fmt.Sprintf("-sOutputFile=%s", outPath),
	}
	args = append(args, inputPaths...)

	result, err := t.runner.Run(ctx, CommandSpec{
		Bin:  t.gsBin,
		Args: args,
		Dir:  workDir,
	})
	if err != nil {
		return "", fmt.Errorf("gs merge failed: %w (%s)", err, commandOutputSnippet(result))
	}

	if outName == "" {
		outName = "merged.pdf"
	}
	return promoteFile(outPath, outDir, outName)
}

// CompressPDF compresses the given PDF using the requested ghostscript quality
// profile and writes the result into outDir as outName.
func (t *PDFTools) CompressPDF(ctx context.Context, pdfData []byte, quality, outDir, outName string) (string, error) {
	if quality == "" {
		quality = "ebook"
	}
	validQualities := map[string]bool{
		"screen": true, "ebook": true, "printer": true, "prepress": true,
	}
	if !validQualities[quality] {
		return "", fmt.Errorf("invalid quality: %s (use screen/ebook/printer/prepress)", quality)
	}

	workDir, err := NewWorkDir(t.tmpDir)
	if err != nil {
		return "", err
	}
	defer mustRemoveAll(workDir)

	if err := ensureDir(outDir); err != nil {
		return "", err
	}

	pdfPath := filepath.Join(workDir, "input.pdf")
	outPath := filepath.Join(workDir, "compressed.pdf")

	if err := os.WriteFile(pdfPath, pdfData, 0o600); err != nil {
		return "", fmt.Errorf("write pdf: %w", err)
	}

	result, err := t.runner.Run(ctx, CommandSpec{
		Bin: t.gsBin,
		Args: []string{
			"-sDEVICE=pdfwrite",
			"-dNOPAUSE", "-dBATCH", "-dQUIET",
			fmt.Sprintf("-dPDFSETTINGS=/%s", quality),
			fmt.Sprintf("-sOutputFile=%s", outPath),
			pdfPath,
		},
		Dir: workDir,
	})
	if err != nil {
		return "", fmt.Errorf("gs compress failed: %w (%s)", err, commandOutputSnippet(result))
	}

	if outName == "" {
		outName = "compressed.pdf"
	}
	return promoteFile(outPath, outDir, outName)
}

// ParsePages parses a page spec like "1,3,5-9" or "all" into page numbers.
// Non-positive page numbers are ignored. The returned slice is capped at
// MaxPagesPerRequest to bound caller workload.
func ParsePages(spec string, totalPages int) []int {
	spec = strings.TrimSpace(spec)
	if spec == "" || spec == "all" {
		n := totalPages
		if n > MaxPagesPerRequest {
			n = MaxPagesPerRequest
		}
		if n < 0 {
			n = 0
		}
		pages := make([]int, n)
		for i := range pages {
			pages[i] = i + 1
		}
		return pages
	}

	var pages []int
	for _, part := range strings.Split(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if strings.Contains(part, "-") {
			bounds := strings.SplitN(part, "-", 2)
			start, errS := strconv.Atoi(strings.TrimSpace(bounds[0]))
			end, errE := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if errS != nil || errE != nil || start < 1 || end < start {
				continue
			}
			for p := start; p <= end; p++ {
				pages = append(pages, p)
				if len(pages) >= MaxPagesPerRequest {
					return pages
				}
			}
		} else {
			p, err := strconv.Atoi(part)
			if err != nil || p <= 0 {
				continue
			}
			pages = append(pages, p)
			if len(pages) >= MaxPagesPerRequest {
				return pages
			}
		}
	}
	return pages
}
