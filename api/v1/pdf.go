package v1

// PDFPagesRequest represents the parameters for rendering PDF pages to images.
type PDFPagesRequest struct {
	Pages  string `json:"pages"`
	Format string `json:"format,omitempty"`
	DPI    int    `json:"dpi,omitempty"`
}

// PDFSplitRequest represents the parameters for splitting a PDF.
type PDFSplitRequest struct {
	Ranges string `json:"ranges"`
}

// PDFMergeRequest represents the parameters for merging multiple PDFs.
type PDFMergeRequest struct {
	Order string `json:"order,omitempty"`
}

// PDFCompressRequest represents the parameters for compressing a PDF.
type PDFCompressRequest struct {
	Quality string `json:"quality,omitempty"`
}

// AssetsResponse wraps generated assets such as rendered page images or split
// PDFs. URL is the download link for the first asset (convenience for clients
// that only need one file); Assets lists every produced artifact.
type AssetsResponse struct {
	URL    string          `json:"url,omitempty"`
	Assets []AssetResponse `json:"assets"`
}
