package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	v1 "github.com/goconv/goconv/api/v1"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// ConverterService orchestrates all format conversions and writes final
// artifacts directly to the caller-provided output directory.
type ConverterService struct {
	cfg     *viper.Viper
	lo      *LibreOffice
	pandoc  *PandocConverter
	pdfTool *PDFTools
	sem     chan struct{}
	logger  *zap.Logger
}

func NewConverterService(cfg *viper.Viper, logger *zap.Logger) *ConverterService {
	runner := NewCommandRunner(cfg, logger)
	binaries := NewToolBinaries(cfg)

	lo := NewLibreOffice(binaries.LibreOffice, cfg.GetString("libreoffice.tmp_dir"), cfg.GetDuration("libreoffice.exec_timeout"), runner, logger)
	pandoc := NewPandocConverter(binaries.Pandoc, cfg.GetDuration("pandoc.exec_timeout"), cfg.GetString("libreoffice.tmp_dir"), runner, logger)
	pdfTool := NewPDFTools(
		binaries.PDFToPPM,
		binaries.PDFToHTML,
		binaries.Ghostscript,
		cfg.GetInt("pdftools.default_image_dpi"),
		cfg.GetString("libreoffice.tmp_dir"),
		runner,
		logger,
	)

	concurrency := cfg.GetInt("libreoffice.max_concurrency")
	if concurrency <= 0 {
		concurrency = 4
	}

	return &ConverterService{
		cfg:     cfg,
		lo:      lo,
		pandoc:  pandoc,
		pdfTool: pdfTool,
		sem:     make(chan struct{}, concurrency),
		logger:  logger,
	}
}

func (s *ConverterService) GetPDFTools() *PDFTools { return s.pdfTool }

// Convert performs a format conversion and persists the output into outDir.
func (s *ConverterService) Convert(ctx context.Context, fileData []byte, fileName string, req *v1.ConvertRequest, outDir string) (*v1.ConvertResult, error) {
	start := time.Now()

	if req == nil {
		req = &v1.ConvertRequest{}
	}

	sourceExt := req.SourceFormat
	if sourceExt == "" {
		sourceExt = filepath.Ext(fileName)
	}
	sourceExt = normalizeFormatExt(sourceExt)
	targetExt := normalizeFormatExt(req.TargetFormat)

	if targetExt == "" {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "target_format is required"}
	}
	if sourceExt == "" {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "source format is required when the filename has no extension"}
	}
	if !isKnownFormat(sourceExt) {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: fmt.Sprintf("unknown source format: %s", sourceExt)}
	}
	if !isKnownFormat(targetExt) {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: fmt.Sprintf("unknown target format: %s", targetExt)}
	}
	if sourceExt == targetExt {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "source and target formats are the same"}
	}
	route, supported := ResolveConversion(sourceExt, targetExt)
	if !supported {
		return nil, &ConvertError{
			Code: v1.ErrUnsupportedConversion,
			Msg:  fmt.Sprintf("unsupported conversion: %s -> %s", sourceExt, targetExt),
		}
	}
	if err := validateConvertOptions(req, targetExt); err != nil {
		return nil, err
	}

	if err := ensureDir(outDir); err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: fmt.Sprintf("prepare output dir: %v", err)}
	}

	if err := s.acquireSem(ctx); err != nil {
		return nil, err
	}
	defer s.releaseSem()

	stem := stemOf(fileName)

	var result *v1.ConvertResult
	var err error
	inputExt := sourceExt
	if sourceExt == "epub" {
		fileData, err = s.pandoc.runStdin(ctx, fileData, "-f", "epub", "-t", "html5", "--standalone", "--embed-resources")
		if err != nil {
			return nil, err
		}
		inputExt = "html"
	}
	if route.Kind == ConversionHTMLBridge && inputExt != "html" {
		result, err = s.convertViaHTML(ctx, fileData, sourceExt, targetExt, req, outDir, stem)
	} else if sourceExt == "epub" && targetExt == "html" {
		path, writeErr := writeBytes(outDir, stem+".html", fileData)
		if writeErr != nil {
			return nil, &ConvertError{Code: v1.ErrInternal, Msg: writeErr.Error()}
		}
		result = &v1.ConvertResult{Format: "html", Path: path, ContentType: defaultContentType("html"), Meta: v1.Meta{Quality: "lossy"}}
	} else {
		switch route.HandlerCategory {
		case CategoryWriter:
			result, err = s.convertWriter(ctx, fileData, inputExt, targetExt, req, outDir, stem)
		case CategoryCalc:
			result, err = s.convertCalc(ctx, fileData, inputExt, targetExt, req, outDir, stem)
		case CategoryImpress:
			result, err = s.convertImpress(ctx, fileData, inputExt, targetExt, req, outDir, stem)
		case CategoryDraw:
			result, err = s.convertDraw(ctx, fileData, sourceExt, targetExt, req, outDir, stem)
		case CategoryPDF:
			result, err = s.convertPDF(ctx, fileData, sourceExt, targetExt, req, outDir, stem)
		default:
			return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: fmt.Sprintf("unsupported category: %s", route.HandlerCategory)}
		}
	}
	if err != nil {
		return nil, err
	}

	result.Meta.SourceFormat = sourceExt
	result.Meta.DurationMs = time.Since(start).Milliseconds()

	s.logger.Info("conversion complete",
		zap.String("source", sourceExt),
		zap.String("target", targetExt),
		zap.Int("input_bytes", len(fileData)),
		zap.Int64("duration_ms", result.Meta.DurationMs),
	)

	return result, nil
}

func validateConvertOptions(req *v1.ConvertRequest, target string) error {
	if req == nil {
		return nil
	}
	if req.CSVOptions != nil {
		if value := req.CSVOptions.Delimiter; value != "" && len([]rune(value)) != 1 {
			return &ConvertError{Code: v1.ErrInvalidRequest, Msg: "csv_options.delimiter must be exactly one character"}
		}
		if value := req.CSVOptions.Quote; value != "" && len([]rune(value)) != 1 {
			return &ConvertError{Code: v1.ErrInvalidRequest, Msg: "csv_options.quote must be exactly one character"}
		}
		if value := strings.TrimSpace(req.CSVOptions.Encoding); value != "" {
			code, err := strconv.Atoi(value)
			if err != nil || code <= 0 {
				return &ConvertError{Code: v1.ErrInvalidRequest, Msg: "csv_options.encoding must be a positive LibreOffice charset code"}
			}
		}
	}
	if req.Sheet != nil && req.Sheet.Name != "" && req.Sheet.Index != nil {
		return &ConvertError{Code: v1.ErrInvalidRequest, Msg: "sheet.name and sheet.index are mutually exclusive"}
	}
	if req.Sheet != nil && req.Sheet.Index != nil && *req.Sheet.Index < 0 {
		return &ConvertError{Code: v1.ErrInvalidRequest, Msg: "sheet.index cannot be negative"}
	}
	if req.ImageOptions != nil {
		options := req.ImageOptions
		if options.DPI < 0 || options.Width < 0 || options.Height < 0 {
			return &ConvertError{Code: v1.ErrInvalidRequest, Msg: "image_options dimensions and dpi cannot be negative"}
		}
		pageMode := strings.ToLower(strings.TrimSpace(options.PageMode))
		switch pageMode {
		case "", "long", "stitch", "split", "first":
		default:
			return &ConvertError{Code: v1.ErrInvalidRequest, Msg: "invalid image_options.page_mode"}
		}
		if options.Format != "" {
			format := normalizeFormatExt(options.Format)
			if !isImageTarget(format) {
				return &ConvertError{Code: v1.ErrInvalidRequest, Msg: "image_options.format must be png or jpg"}
			}
			if isImageTarget(target) && format != target {
				return &ConvertError{Code: v1.ErrInvalidRequest, Msg: "image_options.format must match target_format"}
			}
		}
	}
	if isImageTarget(target) && req.PDFOptions != nil && strings.TrimSpace(req.PDFOptions.PageRange) != "" {
		if pages, err := ParsePagesStrict(req.PDFOptions.PageRange, 0); err != nil || len(pages) == 0 {
			if err != nil {
				return &ConvertError{Code: v1.ErrInvalidRequest, Msg: "invalid pdf_options.page_range: " + err.Error()}
			}
			return &ConvertError{Code: v1.ErrInvalidRequest, Msg: "invalid pdf_options.page_range"}
		}
	}
	return nil
}

func canBridgeViaHTML(sourceExt, targetExt string) bool {
	route, ok := ResolveConversion(sourceExt, targetExt)
	return ok && route.Kind == ConversionHTMLBridge
}

func (s *ConverterService) convertViaHTML(ctx context.Context, fileData []byte, sourceExt, targetExt string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	sourceCat, _ := Classify(sourceExt)
	filter, ok := GetFilter(sourceCat, "html")
	if !ok {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: fmt.Sprintf("no html bridge filter for %s", sourceExt)}
	}

	loResult, err := s.lo.Convert(ctx, fileData, sourceExt, filter)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	defer loResult.Cleanup()

	htmlData, err := os.ReadFile(loResult.MainFile)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: fmt.Sprintf("read html bridge output: %v", err)}
	}

	targetCat, _ := Classify(targetExt)
	switch targetCat {
	case CategoryWriter:
		return s.convertWriter(ctx, htmlData, "html", targetExt, req, outDir, stem)
	case CategoryCalc:
		return s.convertCalc(ctx, htmlData, "html", targetExt, req, outDir, stem)
	case CategoryImpress:
		return s.convertImpress(ctx, htmlData, "html", targetExt, req, outDir, stem)
	default:
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: fmt.Sprintf("cannot bridge html to %s", targetExt)}
	}
}

// Thumbnail renders a first-page thumbnail into outDir.
func (s *ConverterService) Thumbnail(ctx context.Context, fileData []byte, fileName string, req *v1.ThumbnailRequest, outDir string) (*v1.ConvertResult, error) {
	start := time.Now()
	sourceExt := normalizeFormatExt(filepath.Ext(fileName))
	if sourceExt == "" {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "source format is required"}
	}
	if !isKnownFormat(sourceExt) {
		return nil, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: fmt.Sprintf("unknown source format: %s", sourceExt)}
	}

	format := "png"
	if req != nil && req.Format != "" {
		format = normalizeFormatExt(req.Format)
	}
	if !isImageTarget(format) {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "thumbnail format must be png or jpg"}
	}
	if req != nil && (req.Width < 0 || req.Height < 0) {
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "thumbnail dimensions cannot be negative"}
	}

	if err := ensureDir(outDir); err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: fmt.Sprintf("prepare output dir: %v", err)}
	}

	if err := s.acquireSem(ctx); err != nil {
		return nil, err
	}
	defer s.releaseSem()

	stem := stemOf(fileName)
	finalName := stem + "." + format

	pdfBytes, cleanupPDF, err := s.materializePDF(ctx, fileData, sourceExt)
	if err != nil {
		return nil, err
	}
	defer cleanupPDF()

	stageDir, err := NewWorkDir(s.cfg.GetString("libreoffice.tmp_dir"))
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	defer mustRemoveAll(stageDir)

	assets, err := s.pdfTool.RenderPages(ctx, pdfBytes, []int{1}, s.cfg.GetInt("pdftools.default_image_dpi"), format, stageDir)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	if len(assets) == 0 {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: "no thumbnail generated"}
	}

	finalPath, err := resizeAndPromote(assets[0].Path, outDir, finalName, format, req)
	if err != nil {
		return nil, err
	}

	return &v1.ConvertResult{
		Format:      format,
		Path:        finalPath,
		ContentType: contentTypeForThumbnailFormat(format),
		Meta: v1.Meta{
			SourceFormat: sourceExt,
			DurationMs:   time.Since(start).Milliseconds(),
		},
	}, nil
}

// materializePDF returns the input data converted to PDF bytes (converting via
// LibreOffice when the source is not PDF). The cleanup callback must be invoked
// once the bytes are no longer required.
func (s *ConverterService) materializePDF(ctx context.Context, fileData []byte, sourceExt string) ([]byte, func(), error) {
	noop := func() {}
	if sourceExt == "pdf" {
		return fileData, noop, nil
	}
	if sourceExt == "md" {
		workDir, err := NewWorkDir(s.cfg.GetString("libreoffice.tmp_dir"))
		if err != nil {
			return nil, noop, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
		}
		result, err := s.pandoc.Convert(ctx, fileData, sourceExt, "pdf", s.lo, workDir, "input")
		if err != nil {
			mustRemoveAll(workDir)
			return nil, noop, err
		}
		data, err := os.ReadFile(result.Path)
		if err != nil {
			mustRemoveAll(workDir)
			return nil, noop, &ConvertError{Code: v1.ErrInternal, Msg: fmt.Sprintf("read pdf: %v", err)}
		}
		return data, func() { mustRemoveAll(workDir) }, nil
	}
	route, ok := ResolveConversion(sourceExt, "pdf")
	if !ok {
		return nil, noop, &ConvertError{Code: v1.ErrUnsupportedConversion, Msg: "cannot convert source to pdf"}
	}
	pdfFilter, filterOK := GetFilter(route.HandlerCategory, "pdf")
	if !filterOK {
		return nil, noop, &ConvertError{Code: v1.ErrConvertFailed, Msg: "no pdf filter for source"}
	}

	loResult, err := s.lo.Convert(ctx, fileData, sourceExt, pdfFilter)
	if err != nil {
		return nil, noop, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}

	data, readErr := os.ReadFile(loResult.MainFile)
	if readErr != nil {
		loResult.Cleanup()
		return nil, noop, &ConvertError{Code: v1.ErrInternal, Msg: fmt.Sprintf("read pdf: %v", readErr)}
	}
	cleanup := func() { loResult.Cleanup() }
	return data, cleanup, nil
}

func (s *ConverterService) acquireSem(ctx context.Context) error {
	if s.cfg.GetString("libreoffice.queue_mode") == "reject" {
		select {
		case s.sem <- struct{}{}:
			return nil
		default:
			return &ConvertError{Code: v1.ErrQueueFull, Msg: "conversion queue is full"}
		}
	}

	queueTimeout := s.cfg.GetDuration("libreoffice.queue_timeout")
	if queueTimeout == 0 {
		queueTimeout = 30 * time.Second
	}
	timer := time.NewTimer(queueTimeout)
	defer timer.Stop()

	select {
	case s.sem <- struct{}{}:
		return nil
	case <-timer.C:
		return &ConvertError{Code: v1.ErrQueueFull, Msg: "conversion queue wait timeout"}
	case <-ctx.Done():
		return &ConvertError{Code: v1.ErrConvertTimeout, Msg: "request cancelled while waiting in queue"}
	}
}

func (s *ConverterService) releaseSem() { <-s.sem }

// loConvert runs LibreOffice and promotes its main output (and any bundled
// assets) into outDir. The returned result points at real files on disk.
func (s *ConverterService) loConvert(ctx context.Context, fileData []byte, sourceExt, targetExt, filter, outDir, stem string, bundleAssets bool) (*v1.ConvertResult, error) {
	return s.loConvertArtifact(ctx, fileData, sourceExt, targetExt, filter, outDir, stem, bundleAssets, "")
}

func (s *ConverterService) loConvertArtifact(ctx context.Context, fileData []byte, sourceExt, targetExt, filter, outDir, stem string, bundleAssets bool, inputFilter string) (*v1.ConvertResult, error) {
	loResult, err := s.lo.convert(ctx, fileData, sourceExt, filter, inputFilter)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	defer loResult.Cleanup()

	finalName := stem + "." + targetExt
	mainPath, err := promoteFile(loResult.MainFile, outDir, finalName)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: fmt.Sprintf("promote output: %v", err)}
	}

	result := &v1.ConvertResult{
		Format:      targetExt,
		Path:        mainPath,
		ContentType: defaultContentType(targetExt),
		Meta:        v1.Meta{Quality: "lossless"},
	}

	if bundleAssets {
		for name, path := range loResult.Assets {
			assetPath, pErr := promoteFile(path, outDir, name)
			if pErr != nil {
				s.logger.Warn("promote asset failed", zap.String("name", name), zap.Error(pErr))
				continue
			}
			result.Assets = append(result.Assets, v1.Asset{
				Name:        filepath.Base(assetPath),
				ContentType: defaultContentType(filepath.Ext(assetPath)),
				Path:        assetPath,
			})
		}
	}

	return result, nil
}

// isImageTarget returns true when the target format is a rendered raster image.
func isImageTarget(target string) bool {
	target = normalizeFormatExt(target)
	return target == "png" || target == "jpg"
}

// convertToImage renders every page of the source document as images by
// chaining source → PDF → pdftoppm. The first page is the primary result; any
// additional pages are returned as assets so the caller can expose them as a
// multi-page result.
func (s *ConverterService) convertToImage(ctx context.Context, fileData []byte, source, target string, category Category, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	pdfFilter, ok := GetFilter(category, "pdf")
	if !ok {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: "no pdf filter for " + string(category)}
	}

	loResult, err := s.lo.Convert(ctx, fileData, source, pdfFilter)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	defer loResult.Cleanup()

	pdfData, err := os.ReadFile(loResult.MainFile)
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: fmt.Sprintf("read pdf: %v", err)}
	}

	return s.renderPDFAsImages(ctx, pdfData, target, req, outDir, stem)
}

// renderPDFAsImages rasterises the given PDF bytes into one or more images and
// writes them into outDir. By default all pages are stitched top-to-bottom into
// a single long image; callers can opt into per-page output or first-page-only
// via ImageOptions.PageMode.
func (s *ConverterService) renderPDFAsImages(ctx context.Context, pdfData []byte, target string, req *v1.ConvertRequest, outDir, stem string) (*v1.ConvertResult, error) {
	imgFormat := target
	if imgFormat == "jpeg" {
		imgFormat = "jpg"
	}

	dpi := s.cfg.GetInt("pdftools.default_image_dpi")
	pageMode := ""
	maxWidth := 0
	maxHeight := 0
	if req != nil && req.ImageOptions != nil {
		if req.ImageOptions.DPI > 0 {
			dpi = req.ImageOptions.DPI
		}
		pageMode = strings.ToLower(strings.TrimSpace(req.ImageOptions.PageMode))
		maxWidth = req.ImageOptions.Width
		maxHeight = req.ImageOptions.Height
	}
	switch pageMode {
	case "", "long", "stitch", "split", "first":
	default:
		return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: "invalid image_options.page_mode"}
	}

	stageDir, err := NewWorkDir(s.cfg.GetString("libreoffice.tmp_dir"))
	if err != nil {
		return nil, &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}
	defer mustRemoveAll(stageDir)

	pageRange := ""
	if req != nil && req.PDFOptions != nil {
		pageRange = strings.TrimSpace(req.PDFOptions.PageRange)
	}

	var rendered []Asset
	switch {
	case pageRange != "":
		pages, parseErr := ParsePagesStrict(pageRange, 0)
		if parseErr != nil || len(pages) == 0 {
			message := "invalid page_range"
			if parseErr != nil {
				message += ": " + parseErr.Error()
			}
			return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: message}
		}
		if pageMode == "first" {
			pages = pages[:1]
		}
		rendered, err = s.pdfTool.RenderPages(ctx, pdfData, pages, dpi, imgFormat, stageDir)
	case pageMode == "first":
		rendered, err = s.pdfTool.RenderPages(ctx, pdfData, []int{1}, dpi, imgFormat, stageDir)
	default:
		rendered, err = s.pdfTool.RenderAllPages(ctx, pdfData, dpi, imgFormat, stageDir)
	}
	if err != nil {
		if errors.Is(err, errPDFPageOutOfRange) {
			return nil, &ConvertError{Code: v1.ErrInvalidRequest, Msg: err.Error()}
		}
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: err.Error()}
	}
	if len(rendered) == 0 {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: "no pages rendered"}
	}

	ct := "image/" + imgFormat
	if imgFormat == "jpg" {
		ct = "image/jpeg"
	}

	stitch := len(rendered) > 1 && pageMode != "split"
	if stitch {
		finalName := stem + "." + imgFormat
		finalPath, err := s.stitchRenderedPages(rendered, outDir, finalName, imgFormat)
		if err != nil {
			return nil, err
		}
		if err := resizeImageFile(finalPath, imgFormat, maxWidth, maxHeight); err != nil {
			_ = os.Remove(finalPath)
			return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("resize stitched image: %v", err)}
		}
		return &v1.ConvertResult{
			Format:      imgFormat,
			Path:        finalPath,
			ContentType: ct,
			Meta:        v1.Meta{Quality: "lossy"},
		}, nil
	}

	var primaryPath string
	var assets []v1.Asset
	for i, page := range rendered {
		pageNum := pageNumFromRenderedName(page.Name, i+1)
		var finalName string
		if len(rendered) == 1 {
			finalName = stem + "." + imgFormat
		} else {
			finalName = fmt.Sprintf("%s-%d.%s", stem, pageNum, imgFormat)
		}
		finalPath, pErr := resizeAndPromoteImage(page.Path, outDir, finalName, imgFormat, maxWidth, maxHeight)
		if pErr != nil {
			s.logger.Warn("promote page image",
				zap.Int("page", pageNum),
				zap.String("src", page.Path),
				zap.Error(pErr),
			)
			continue
		}
		if primaryPath == "" {
			primaryPath = finalPath
			continue
		}
		assets = append(assets, v1.Asset{
			Name:        filepath.Base(finalPath),
			ContentType: ct,
			Path:        finalPath,
		})
	}

	if primaryPath == "" {
		return nil, &ConvertError{Code: v1.ErrConvertFailed, Msg: "no images produced"}
	}

	return &v1.ConvertResult{
		Format:      imgFormat,
		Path:        primaryPath,
		ContentType: ct,
		Assets:      assets,
		Meta:        v1.Meta{Quality: "lossy"},
	}, nil
}

// stitchRenderedPages composes every rendered page into one tall image in
// outDir. The source per-page files are consumed.
func (s *ConverterService) stitchRenderedPages(pages []Asset, outDir, dstName, format string) (string, error) {
	if err := ensureDir(outDir); err != nil {
		return "", &ConvertError{Code: v1.ErrInternal, Msg: err.Error()}
	}

	paths := make([]string, 0, len(pages))
	for _, p := range pages {
		paths = append(paths, p.Path)
	}

	dstPath, err := uniquePath(filepath.Join(outDir, sanitizeOutputName(dstName)))
	if err != nil {
		return "", &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("reserve output path: %v", err)}
	}
	if err := stitchVertical(paths, dstPath, format, stitchVerticalParams{JPEGQuality: 85}); err != nil {
		return "", &ConvertError{Code: v1.ErrConvertFailed, Msg: fmt.Sprintf("stitch pages: %v", err)}
	}
	return dstPath, nil
}

// pageNumFromRenderedName parses the page number out of a "page-N.ext" name
// produced by PDFTools. Falls back to the provided default when parsing fails.
func pageNumFromRenderedName(name string, fallback int) int {
	if sub := pdftoppmPageNumRE.FindStringSubmatch(name); len(sub) == 2 {
		if n, err := strconv.Atoi(sub[1]); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

// ConvertError wraps a predefined API error with a specific human message
// and optional captured stderr. It satisfies the responseCodeProvider and
// responseDataProvider interfaces in api/v1 so v1.HandleError can render it
// as a `{code, message, data}` envelope directly.
type ConvertError struct {
	Code   error
	Msg    string
	Stderr string
}

func (e *ConvertError) Error() string {
	return e.Msg
}

// ResponseCode reports the numeric envelope code registered for e.Code.
func (e *ConvertError) ResponseCode() int {
	return v1.CodeFor(e.Code)
}

// ResponseData returns stderr diagnostics when present, otherwise nil so the
// envelope falls back to an empty object.
func (e *ConvertError) ResponseData() interface{} {
	if e.Stderr == "" {
		return nil
	}
	return map[string]string{"stderr": e.Stderr}
}

// HTTPStatus reports the HTTP status code associated with this error.
func (e *ConvertError) HTTPStatus() int {
	return v1.HTTPStatusForError(e.Code)
}
