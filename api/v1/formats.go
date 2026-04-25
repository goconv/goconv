package v1

// FormatsInfo describes the supported conversion matrix.
type FormatsInfo struct {
	Categories []CategoryInfo     `json:"categories"`
	Formats    []SourceFormatInfo `json:"formats,omitempty"`
}

// CategoryInfo describes supported source and target formats within one category.
type CategoryInfo struct {
	Name    string   `json:"name"`
	Sources []string `json:"sources"`
	Targets []string `json:"targets"`
}

// SourceFormatInfo describes the exact target formats for a single source format.
type SourceFormatInfo struct {
	Source   string   `json:"source"`
	Category string   `json:"category"`
	Targets  []string `json:"targets"`
}
