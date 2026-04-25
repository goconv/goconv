package service

// Category represents a document type family.
type Category string

const (
	CategoryWriter  Category = "writer"
	CategoryCalc    Category = "calc"
	CategoryImpress Category = "impress"
	CategoryDraw    Category = "draw"
	CategoryPDF     Category = "pdf"
)

func normalizeFormatExt(ext string) string {
	switch ext {
	case "jpeg":
		return "jpg"
	default:
		return ext
	}
}

var extToCategory = map[string]Category{
	// Writer
	"doc":   CategoryWriter,
	"docx":  CategoryWriter,
	"odt":   CategoryWriter,
	"rtf":   CategoryWriter,
	"txt":   CategoryWriter,
	"html":  CategoryWriter, // also calc/impress, resolved by target
	"xhtml": CategoryWriter,
	"md":    CategoryWriter,
	"epub":  CategoryWriter,

	// Calc
	"xls":  CategoryCalc,
	"xlsx": CategoryCalc,
	"xlsm": CategoryCalc,
	"ods":  CategoryCalc,
	"csv":  CategoryCalc,
	"tsv":  CategoryCalc,
	"json": CategoryCalc,

	// Impress
	"ppt":  CategoryImpress,
	"pptx": CategoryImpress,
	"odp":  CategoryImpress,

	// Draw
	"odg": CategoryDraw,
	"svg": CategoryDraw,
	"png": CategoryDraw,
	"jpg": CategoryDraw,

	// PDF
	"pdf": CategoryPDF,
}

// Classify returns the category for a given file extension (without dot).
func Classify(ext string) (Category, bool) {
	ext = normalizeFormatExt(ext)
	cat, ok := extToCategory[ext]
	return cat, ok
}

// writerExts lists extensions that belong to Writer.
var writerExts = map[string]bool{
	"doc": true, "docx": true, "odt": true, "rtf": true, "txt": true,
	"html": true, "xhtml": true, "epub": true,
}

// calcExts lists extensions that belong to Calc.
var calcExts = map[string]bool{
	"xls": true, "xlsx": true, "xlsm": true, "ods": true,
	"csv": true, "tsv": true, "json": true,
}

// impressExts lists extensions that belong to Impress.
var impressExts = map[string]bool{
	"ppt": true, "pptx": true, "odp": true,
}

// drawExts lists extensions that belong to Draw.
var drawExts = map[string]bool{
	"odg": true, "svg": true, "png": true, "jpg": true,
}

// ResolveCategory resolves the correct category when source extension
// is ambiguous (e.g. html, pdf). Uses target to disambiguate.
func ResolveCategory(sourceExt, targetExt string) (Category, bool) {
	sourceExt = normalizeFormatExt(sourceExt)
	targetExt = normalizeFormatExt(targetExt)

	// PDF as source is special
	if sourceExt == "pdf" {
		return CategoryPDF, true
	}

	// For html/xhtml as source, route by target
	if sourceExt == "html" || sourceExt == "xhtml" {
		if calcExts[targetExt] {
			return CategoryCalc, true
		}
		if impressExts[targetExt] {
			return CategoryImpress, true
		}
		return CategoryWriter, true
	}

	cat, ok := extToCategory[sourceExt]
	return cat, ok
}
