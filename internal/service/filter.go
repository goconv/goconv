package service

import "fmt"

// LibreOffice export filter strings keyed by target extension.
var writerFilters = map[string]string{
	"docx":  "docx:Office Open XML Text",
	"doc":   "doc:MS Word 97",
	"odt":   "odt",
	"rtf":   "rtf:Rich Text Format",
	"txt":   "txt:Text (encoded):UTF8",
	"html":  "html:HTML (StarWriter)",
	"xhtml": "xhtml",
	"pdf":   "pdf",
	"epub":  "epub",
	"png":   "png",
	"jpg":   "jpeg_Export",
}

var calcFilters = map[string]string{
	"xlsx": "xlsx:Calc Office Open XML",
	"xls":  "xls:MS Excel 97",
	"xlsm": "xlsm:Calc MS Excel 2007 VBA XML",
	"ods":  "ods",
	"html": "html:HTML (StarCalc)",
	"pdf":  "pdf",
	"png":  "png",
	"jpg":  "jpeg_Export",
	// csv and tsv are built at runtime via BuildCSVFilter
}

var impressFilters = map[string]string{
	"pptx": "pptx:Impress Office Open XML",
	"ppt":  "ppt:MS PowerPoint 97",
	"odp":  "odp",
	"html": "impress_html_Export",
	"pdf":  "pdf",
	"png":  "png",
	"jpg":  "jpeg_Export",
	"svg":  "impress_svg_Export",
}

var drawFilters = map[string]string{
	"odg": "odg",
	"svg": "draw_svg_Export",
	"pdf": "pdf",
	"png": "png",
	"jpg": "jpeg_Export",
}

// GetFilter returns the LibreOffice --convert-to filter string for a category + target.
func GetFilter(cat Category, target string) (string, bool) {
	var m map[string]string
	switch cat {
	case CategoryWriter:
		m = writerFilters
	case CategoryCalc:
		m = calcFilters
	case CategoryImpress:
		m = impressFilters
	case CategoryDraw:
		m = drawFilters
	default:
		return "", false
	}
	f, ok := m[target]
	return f, ok
}

// BuildCSVFilter constructs a LibreOffice CSV export filter string.
// delimiter: field separator (ASCII code), quote: text qualifier char,
// encoding: charset code (e.g. 76=UTF8).
func BuildCSVFilter(delimiter, quote, encoding string) string {
	if delimiter == "" {
		delimiter = ","
	}
	if quote == "" {
		quote = "\""
	}
	if encoding == "" {
		encoding = "76" // UTF-8
	}

	delimCode := int([]rune(delimiter)[0])
	quoteCode := int([]rune(quote)[0])

	return fmt.Sprintf("csv:Text - txt - csv (StarCalc):%d,%d,%s,1,,0,false,true,false,false,false,-1",
		delimCode, quoteCode, encoding)
}

// BuildTSVFilter constructs a tab-separated CSV filter.
func BuildTSVFilter(encoding string) string {
	return BuildCSVFilter("\t", "\"", encoding)
}

// IsCSVTarget returns true if the target is csv or tsv.
func IsCSVTarget(target string) bool {
	return target == "csv" || target == "tsv"
}
