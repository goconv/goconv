package v1

// ThumbnailRequest represents the parameters for thumbnail generation.
type ThumbnailRequest struct {
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	Format string `json:"format,omitempty"`
}
