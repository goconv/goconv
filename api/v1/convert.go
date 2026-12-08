package v1

// ConvertRequest represents the parameters for a conversion request.
type ConvertRequest struct {
	SourceFormat string         `json:"source_format,omitempty"`
	TargetFormat string         `json:"target_format"`
	BundleAssets bool           `json:"bundle_assets"`
	CSVOptions   *CSVOptions    `json:"csv_options,omitempty"`
	PDFOptions   *PDFOptions    `json:"pdf_options,omitempty"`
	ImageOptions *ImageOptions  `json:"image_options,omitempty"`
	Sheet        *SheetSelector `json:"sheet,omitempty"`
}

// CSVOptions controls CSV conversion details.
type CSVOptions struct {
	Delimiter   string `json:"delimiter,omitempty"`
	Encoding    string `json:"encoding,omitempty"`
	Quote       string `json:"quote,omitempty"`
	SplitSheets bool   `json:"split_sheets,omitempty"`
}

// PDFOptions controls PDF conversion details.
type PDFOptions struct {
	Quality   string `json:"quality,omitempty"`
	PageRange string `json:"page_range,omitempty"`
}

// ImageOptions controls image rendering details.
type ImageOptions struct {
	Format string `json:"format,omitempty"`
	DPI    int    `json:"dpi,omitempty"`
	// Width and Height are optional maximum output bounds. Images are never
	// upscaled and their original aspect ratio is preserved.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// PageMode controls how multi-page sources are rasterised:
	//   - "" or "long": stitch all pages vertically into one long image (default)
	//   - "split":      return one image per page (page 1 as primary, rest as assets)
	//   - "first":      render only the first page
	PageMode string `json:"page_mode,omitempty"`
}

// SheetSelector identifies a spreadsheet sheet by name or index.
type SheetSelector struct {
	Name  string `json:"name,omitempty"`
	Index *int   `json:"index,omitempty"`
}

// ConvertResult is the internal representation of a conversion. Path is the
// absolute path to the generated file on the server's local storage; handlers
// convert it into a public download URL before returning the response.
type ConvertResult struct {
	Format      string  `json:"format"`
	Path        string  `json:"path,omitempty"`
	ContentType string  `json:"content_type"`
	Assets      []Asset `json:"assets,omitempty"`
	Meta        Meta    `json:"meta"`
}

// ConvertResponse is the API response body for a conversion request. URL is
// an HTTP download link served by /v1/outputs/{job}/{file}.
type ConvertResponse struct {
	Format      string          `json:"format"`
	URL         string          `json:"url,omitempty"`
	ContentType string          `json:"content_type"`
	Assets      []AssetResponse `json:"assets,omitempty"`
	Meta        Meta            `json:"meta"`
}

// ThumbnailResponse is the API response body for a thumbnail request.
type ThumbnailResponse struct {
	Format      string `json:"format"`
	URL         string `json:"url,omitempty"`
	ContentType string `json:"content_type"`
	Meta        Meta   `json:"meta"`
}

// Asset is an auxiliary generated file (internal representation).
// Path is an absolute path on the server's local storage.
type Asset struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Path        string `json:"path,omitempty"`
}

// AssetResponse is the public representation of an auxiliary generated file.
// URL is an HTTP download link served by /v1/outputs/{job}/{file}.
type AssetResponse struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	URL         string `json:"url,omitempty"`
}

// Meta captures metadata about a conversion result.
type Meta struct {
	SourceFormat string `json:"source_format"`
	Quality      string `json:"quality,omitempty"`
	DurationMs   int64  `json:"duration_ms"`
}

// ContentResponse is a single generated file response without assets or meta.
type ContentResponse struct {
	Format      string `json:"format"`
	URL         string `json:"url,omitempty"`
	ContentType string `json:"content_type"`
}
