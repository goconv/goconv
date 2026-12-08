package goconv

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// NamedFile is a reusable in-memory file payload for SDK requests.
type NamedFile struct {
	Name string
	Data []byte
}

// File constructs a NamedFile from an in-memory payload.
func File(name string, data []byte) NamedFile {
	return NamedFile{Name: name, Data: data}
}

// FileFromPath reads a file from disk and uses the base name as the upload name.
func FileFromPath(path string) (NamedFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return NamedFile{}, fmt.Errorf("read %s: %w", path, err)
	}
	return NamedFile{Name: filepath.Base(path), Data: data}, nil
}

// ConvertRequest is the request for document conversion.
type ConvertRequest struct {
	FileData     []byte
	FileName     string
	SourceFormat string
	TargetFormat string
	BundleAssets bool
	CSVOptions   *CSVOptions
	PDFOptions   *PDFOptions
	ImageOptions *ImageOptions
	Sheet        *SheetSelector
}

// NewConvertRequest creates a conversion request from a reusable file payload.
func NewConvertRequest(file NamedFile, targetFormat string) ConvertRequest {
	return ConvertRequest{
		FileName:     file.Name,
		FileData:     file.Data,
		TargetFormat: targetFormat,
	}
}

func (r ConvertRequest) WithSourceFormat(source string) ConvertRequest {
	r.SourceFormat = source
	return r
}

func (r ConvertRequest) WithBundleAssets(enabled bool) ConvertRequest {
	r.BundleAssets = enabled
	return r
}

func (r ConvertRequest) WithCSVOptions(opts CSVOptions) ConvertRequest {
	r.CSVOptions = &opts
	return r
}

func (r ConvertRequest) WithPDFOptions(opts PDFOptions) ConvertRequest {
	r.PDFOptions = &opts
	return r
}

func (r ConvertRequest) WithImageOptions(opts ImageOptions) ConvertRequest {
	r.ImageOptions = &opts
	return r
}

func (r ConvertRequest) WithSheetName(name string) ConvertRequest {
	r.Sheet = &SheetSelector{Name: name}
	return r
}

func (r ConvertRequest) WithSheetIndex(index int) ConvertRequest {
	r.Sheet = &SheetSelector{Index: &index}
	return r
}

type CSVOptions struct {
	Delimiter   string `json:"delimiter,omitempty"`
	Encoding    string `json:"encoding,omitempty"`
	Quote       string `json:"quote,omitempty"`
	SplitSheets bool   `json:"split_sheets,omitempty"`
}

type PDFOptions struct {
	Quality   string `json:"quality,omitempty"`
	PageRange string `json:"page_range,omitempty"`
}

type ImageOptions struct {
	Format   string `json:"format,omitempty"`
	DPI      int    `json:"dpi,omitempty"`
	Width    int    `json:"width,omitempty"`
	Height   int    `json:"height,omitempty"`
	PageMode string `json:"page_mode,omitempty"`
}

type SheetSelector struct {
	Name  string `json:"name,omitempty"`
	Index *int   `json:"index,omitempty"`
}

// ConvertResult is the response from a conversion. URL is an HTTP download
// link served by the goconv /v1/outputs/{job}/{file} endpoint.
type ConvertResult struct {
	Format      string  `json:"format"`
	URL         string  `json:"url,omitempty"`
	ContentType string  `json:"content_type"`
	Assets      []Asset `json:"assets,omitempty"`
	Meta        Meta    `json:"meta"`

	// Cleanup, when non-nil, releases any local working directories backing
	// the URL (e.g. temporary directories created by LocalFallback). It is
	// safe to call multiple times. Callers that receive a result with a
	// `file://` URL should defer this to avoid leaking disk space.
	Cleanup func() `json:"-"`
}

// Asset is an auxiliary file produced by a conversion. URL is an HTTP download
// link served by the goconv /v1/outputs/{job}/{file} endpoint.
type Asset struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	URL         string `json:"url,omitempty"`
}

type Meta struct {
	SourceFormat string `json:"source_format"`
	Quality      string `json:"quality,omitempty"`
	DurationMs   int64  `json:"duration_ms"`
}

// ThumbnailRequest is the request for thumbnail generation.
type ThumbnailRequest struct {
	FileData []byte
	FileName string
	Width    int
	Height   int
	Format   string
}

// NewThumbnailRequest creates a thumbnail request from a reusable file payload.
func NewThumbnailRequest(file NamedFile) ThumbnailRequest {
	return ThumbnailRequest{FileData: file.Data, FileName: file.Name}
}

func (r ThumbnailRequest) WithFormat(format string) ThumbnailRequest {
	r.Format = format
	return r
}

func (r ThumbnailRequest) WithSize(width, height int) ThumbnailRequest {
	r.Width = width
	r.Height = height
	return r
}

// PDFPagesRequest is the request for rendering PDF pages.
type PDFPagesRequest struct {
	FileData []byte
	Pages    string
	Format   string
	DPI      int
}

func NewPDFPagesRequest(file NamedFile, pages string) PDFPagesRequest {
	return PDFPagesRequest{FileData: file.Data, Pages: pages}
}

func (r PDFPagesRequest) WithFormat(format string) PDFPagesRequest {
	r.Format = format
	return r
}

func (r PDFPagesRequest) WithDPI(dpi int) PDFPagesRequest {
	r.DPI = dpi
	return r
}

// PDFSplitRequest is the request for splitting a PDF.
type PDFSplitRequest struct {
	FileData []byte
	Ranges   string
}

func NewPDFSplitRequest(file NamedFile, ranges string) PDFSplitRequest {
	return PDFSplitRequest{FileData: file.Data, Ranges: ranges}
}

// PDFMergeRequest is the request for merging PDFs.
type PDFMergeRequest struct {
	Files      [][]byte
	NamedFiles []NamedFile
	Order      string
}

func NewPDFMergeRequest(files ...NamedFile) PDFMergeRequest {
	return PDFMergeRequest{NamedFiles: append([]NamedFile(nil), files...)}
}

func (r PDFMergeRequest) WithOrder(order string) PDFMergeRequest {
	r.Order = order
	return r
}

func (r PDFMergeRequest) uploadFiles() []NamedFile {
	if len(r.NamedFiles) > 0 {
		files := make([]NamedFile, 0, len(r.NamedFiles))
		for _, file := range r.NamedFiles {
			name := strings.TrimSpace(file.Name)
			if name == "" {
				name = "input.pdf"
			}
			files = append(files, NamedFile{Name: name, Data: file.Data})
		}
		return files
	}
	files := make([]NamedFile, 0, len(r.Files))
	for i, data := range r.Files {
		files = append(files, NamedFile{
			Name: fmt.Sprintf("file-%d.pdf", i),
			Data: data,
		})
	}
	return files
}

// PDFCompressRequest is the request for compressing a PDF.
type PDFCompressRequest struct {
	FileData []byte
	Quality  string
}

func NewPDFCompressRequest(file NamedFile) PDFCompressRequest {
	return PDFCompressRequest{FileData: file.Data}
}

func (r PDFCompressRequest) WithQuality(quality string) PDFCompressRequest {
	r.Quality = quality
	return r
}

// FormatsInfo describes the supported formats.
type FormatsInfo struct {
	Categories []CategoryInfo     `json:"categories"`
	Formats    []SourceFormatInfo `json:"formats,omitempty"`
}

type CategoryInfo struct {
	Name    string   `json:"name"`
	Sources []string `json:"sources"`
	Targets []string `json:"targets"`
}

type SourceFormatInfo struct {
	Source   string   `json:"source"`
	Category string   `json:"category"`
	Targets  []string `json:"targets"`
}

// TargetsFor returns the exact targets for a single source format.
func (f FormatsInfo) TargetsFor(source string) []string {
	source = normalizeFormat(source)
	for _, format := range f.Formats {
		if normalizeFormat(format.Source) == source {
			return append([]string(nil), format.Targets...)
		}
	}
	return nil
}

// Supports reports whether the exact source->target pair is available.
func (f FormatsInfo) Supports(source, target string) bool {
	target = normalizeFormat(target)
	for _, candidate := range f.TargetsFor(source) {
		if normalizeFormat(candidate) == target {
			return true
		}
	}
	return false
}

func normalizeFormat(format string) string {
	format = strings.TrimLeft(strings.ToLower(strings.TrimSpace(format)), ".")
	if format == "jpeg" {
		return "jpg"
	}
	return format
}

// ErrorResponse is the error body returned by goconv.
type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Stderr  string `json:"stderr,omitempty"`
}

func (e *ErrorResponse) Error() string {
	if e.Stderr != "" {
		return e.Code + ": " + e.Message + " (" + e.Stderr + ")"
	}
	return e.Code + ": " + e.Message
}
