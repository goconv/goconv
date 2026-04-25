package service

import v1 "github.com/goconv/goconv/api/v1"

// SupportedFormatsInfo returns both coarse category groupings and the exact
// source->target mapping exposed by GET /v1/formats.
func SupportedFormatsInfo() *v1.FormatsInfo {
	return &v1.FormatsInfo{
		Categories: []v1.CategoryInfo{
			{
				Name:    "writer",
				Sources: []string{"doc", "docx", "odt", "rtf", "txt", "html", "xhtml", "md", "epub"},
				Targets: []string{"docx", "doc", "odt", "rtf", "txt", "html", "xhtml", "md", "pdf", "epub", "png", "jpg", "xlsx", "xls", "xlsm", "ods", "csv", "tsv", "pptx", "ppt", "odp"},
			},
			{
				Name:    "calc",
				Sources: []string{"xls", "xlsx", "xlsm", "ods", "csv", "tsv", "json"},
				Targets: []string{"xlsx", "xls", "xlsm", "ods", "csv", "tsv", "json", "html", "pdf", "png", "jpg", "docx", "doc", "odt", "rtf", "txt", "xhtml", "md", "epub", "pptx", "ppt", "odp"},
			},
			{
				Name:    "impress",
				Sources: []string{"ppt", "pptx", "odp"},
				Targets: []string{"pptx", "ppt", "odp", "html", "pdf", "png", "jpg", "svg", "docx", "doc", "odt", "rtf", "txt", "xhtml", "md", "epub", "xlsx", "xls", "xlsm", "ods", "csv", "tsv"},
			},
			{
				Name:    "draw",
				Sources: []string{"odg", "svg", "png", "jpg", "jpeg"},
				Targets: []string{"odg", "svg", "pdf", "png", "jpg", "jpeg", "html"},
			},
			{
				Name:    "pdf",
				Sources: []string{"pdf"},
				Targets: []string{"png", "jpg", "webp", "html"},
			},
		},
		Formats: []v1.SourceFormatInfo{
			{Source: "doc", Category: "writer", Targets: []string{"docx", "odt", "rtf", "txt", "html", "xhtml", "md", "pdf", "epub", "png", "jpg", "xls", "xlsx", "xlsm", "ods", "csv", "tsv", "ppt", "pptx", "odp"}},
			{Source: "docx", Category: "writer", Targets: []string{"doc", "odt", "rtf", "txt", "html", "xhtml", "md", "pdf", "epub", "png", "jpg", "xls", "xlsx", "xlsm", "ods", "csv", "tsv", "ppt", "pptx", "odp"}},
			{Source: "odt", Category: "writer", Targets: []string{"doc", "docx", "rtf", "txt", "html", "xhtml", "md", "pdf", "epub", "png", "jpg", "xls", "xlsx", "xlsm", "ods", "csv", "tsv", "ppt", "pptx", "odp"}},
			{Source: "rtf", Category: "writer", Targets: []string{"doc", "docx", "odt", "txt", "html", "xhtml", "md", "pdf", "epub", "png", "jpg", "xls", "xlsx", "xlsm", "ods", "csv", "tsv", "ppt", "pptx", "odp"}},
			{Source: "txt", Category: "writer", Targets: []string{"doc", "docx", "odt", "rtf", "html", "xhtml", "md", "pdf", "epub", "png", "jpg", "xls", "xlsx", "xlsm", "ods", "csv", "tsv", "ppt", "pptx", "odp"}},
			{Source: "html", Category: "writer", Targets: []string{"doc", "docx", "odt", "rtf", "txt", "xhtml", "md", "pdf", "epub", "png", "jpg", "xls", "xlsx", "xlsm", "ods", "csv", "tsv", "ppt", "pptx", "odp"}},
			{Source: "xhtml", Category: "writer", Targets: []string{"doc", "docx", "odt", "rtf", "txt", "html", "md", "pdf", "epub", "png", "jpg", "xls", "xlsx", "xlsm", "ods", "csv", "tsv", "ppt", "pptx", "odp"}},
			{Source: "md", Category: "writer", Targets: []string{"docx", "odt", "rtf", "txt", "html", "pdf", "epub"}},
			{Source: "epub", Category: "writer", Targets: []string{"doc", "docx", "odt", "rtf", "txt", "html", "xhtml", "md", "pdf", "png", "jpg", "xls", "xlsx", "xlsm", "ods", "csv", "tsv", "ppt", "pptx", "odp"}},

			{Source: "xls", Category: "calc", Targets: []string{"xlsx", "xlsm", "ods", "csv", "tsv", "json", "html", "pdf", "png", "jpg", "doc", "docx", "odt", "rtf", "txt", "xhtml", "md", "epub", "ppt", "pptx", "odp"}},
			{Source: "xlsx", Category: "calc", Targets: []string{"xls", "xlsm", "ods", "csv", "tsv", "json", "html", "pdf", "png", "jpg", "doc", "docx", "odt", "rtf", "txt", "xhtml", "md", "epub", "ppt", "pptx", "odp"}},
			{Source: "xlsm", Category: "calc", Targets: []string{"xls", "xlsx", "ods", "csv", "tsv", "json", "html", "pdf", "png", "jpg", "doc", "docx", "odt", "rtf", "txt", "xhtml", "md", "epub", "ppt", "pptx", "odp"}},
			{Source: "ods", Category: "calc", Targets: []string{"xls", "xlsx", "xlsm", "csv", "tsv", "json", "html", "pdf", "png", "jpg", "doc", "docx", "odt", "rtf", "txt", "xhtml", "md", "epub", "ppt", "pptx", "odp"}},
			{Source: "csv", Category: "calc", Targets: []string{"xls", "xlsx", "xlsm", "ods", "tsv", "json", "html", "pdf", "png", "jpg", "doc", "docx", "odt", "rtf", "txt", "xhtml", "md", "epub", "ppt", "pptx", "odp"}},
			{Source: "tsv", Category: "calc", Targets: []string{"xls", "xlsx", "xlsm", "ods", "csv", "json", "html", "pdf", "png", "jpg", "doc", "docx", "odt", "rtf", "txt", "xhtml", "md", "epub", "ppt", "pptx", "odp"}},
			{Source: "json", Category: "calc", Targets: []string{"xls", "xlsx", "xlsm", "ods", "csv", "tsv", "html", "pdf", "png", "jpg"}},

			{Source: "ppt", Category: "impress", Targets: []string{"pptx", "odp", "html", "pdf", "png", "jpg", "svg", "doc", "docx", "odt", "rtf", "txt", "xhtml", "md", "epub", "xls", "xlsx", "xlsm", "ods", "csv", "tsv"}},
			{Source: "pptx", Category: "impress", Targets: []string{"ppt", "odp", "html", "pdf", "png", "jpg", "svg", "doc", "docx", "odt", "rtf", "txt", "xhtml", "md", "epub", "xls", "xlsx", "xlsm", "ods", "csv", "tsv"}},
			{Source: "odp", Category: "impress", Targets: []string{"ppt", "pptx", "html", "pdf", "png", "jpg", "svg", "doc", "docx", "odt", "rtf", "txt", "xhtml", "md", "epub", "xls", "xlsx", "xlsm", "ods", "csv", "tsv"}},

			{Source: "odg", Category: "draw", Targets: []string{"svg", "pdf", "png", "jpg", "html"}},
			{Source: "svg", Category: "draw", Targets: []string{"odg", "pdf", "png", "jpg", "html"}},
			{Source: "png", Category: "draw", Targets: []string{"odg", "svg", "pdf", "jpg", "html"}},
			{Source: "jpg", Category: "draw", Targets: []string{"odg", "svg", "pdf", "png", "html"}},
			{Source: "jpeg", Category: "draw", Targets: []string{"odg", "svg", "pdf", "png", "html"}},

			{Source: "pdf", Category: "pdf", Targets: []string{"png", "jpg", "webp", "html"}},
		},
	}
}
