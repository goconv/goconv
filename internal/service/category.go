package service

import "strings"

// Category represents a document type family.
type Category string

const (
	CategoryWriter  Category = "writer"
	CategoryCalc    Category = "calc"
	CategoryImpress Category = "impress"
	CategoryDraw    Category = "draw"
	CategoryPDF     Category = "pdf"
)

// ConversionKind describes how a supported source/target pair is executed.
type ConversionKind string

const (
	ConversionDirect     ConversionKind = "direct"
	ConversionHTMLBridge ConversionKind = "html_bridge"
)

// ConversionRoute is the authoritative dispatch decision for one conversion.
// HandlerCategory is the converter implementation that receives the input.
type ConversionRoute struct {
	Source          string
	Target          string
	SourceCategory  Category
	HandlerCategory Category
	Kind            ConversionKind
}

type formatDefinition struct {
	extension string
	category  Category
	aliases   []string
	limitedTo []string
}

// The order in these tables is API-visible and intentionally stable.
var categoryOrder = []Category{
	CategoryWriter,
	CategoryCalc,
	CategoryImpress,
	CategoryDraw,
	CategoryPDF,
}

var formatDefinitions = []formatDefinition{
	{extension: "doc", category: CategoryWriter},
	{extension: "docx", category: CategoryWriter},
	{extension: "odt", category: CategoryWriter},
	{extension: "rtf", category: CategoryWriter},
	{extension: "txt", category: CategoryWriter},
	{extension: "html", category: CategoryWriter},
	{extension: "xhtml", category: CategoryWriter},
	{extension: "md", category: CategoryWriter, limitedTo: []string{"docx", "odt", "rtf", "txt", "html", "pdf", "epub"}},
	{extension: "epub", category: CategoryWriter},

	{extension: "xls", category: CategoryCalc},
	{extension: "xlsx", category: CategoryCalc},
	{extension: "xlsm", category: CategoryCalc},
	{extension: "ods", category: CategoryCalc},
	{extension: "csv", category: CategoryCalc},
	{extension: "tsv", category: CategoryCalc},
	{extension: "json", category: CategoryCalc, limitedTo: []string{"xlsx", "xls", "xlsm", "ods", "csv", "tsv", "html", "pdf", "png", "jpg"}},

	{extension: "ppt", category: CategoryImpress},
	{extension: "pptx", category: CategoryImpress},
	{extension: "odp", category: CategoryImpress},

	{extension: "odg", category: CategoryDraw},
	{extension: "svg", category: CategoryDraw},
	{extension: "png", category: CategoryDraw},
	{extension: "jpg", category: CategoryDraw, aliases: []string{"jpeg"}},

	{extension: "pdf", category: CategoryPDF},
}

// directTargets are capabilities implemented by each category converter.
// They are also used by those converters for defensive internal validation.
var directTargets = map[Category][]string{
	CategoryWriter:  {"docx", "doc", "odt", "rtf", "txt", "html", "xhtml", "md", "pdf", "epub", "png", "jpg"},
	CategoryCalc:    {"xlsx", "xls", "xlsm", "ods", "csv", "tsv", "json", "html", "pdf", "png", "jpg"},
	CategoryImpress: {"pptx", "ppt", "odp", "html", "pdf", "png", "jpg", "svg"},
	CategoryDraw:    {"odg", "svg", "pdf", "png", "jpg", "html"},
	CategoryPDF:     {"png", "jpg", "html"},
}

// bridgeTargets deliberately omit generic outputs (html/pdf/images) already
// handled natively by every office category, and omit json because converting
// arbitrary documents or slides to structured JSON has no rigorous semantics.
var bridgeTargets = map[Category][]string{
	CategoryWriter:  {"docx", "doc", "odt", "rtf", "txt", "xhtml", "md", "epub"},
	CategoryCalc:    {"xlsx", "xls", "xlsm", "ods", "csv", "tsv"},
	CategoryImpress: {"pptx", "ppt", "odp"},
}

var (
	definitionsByFormat map[string]formatDefinition
	aliasesToCanonical  map[string]string
	targetsBySource     map[string][]string
)

func init() {
	definitionsByFormat = make(map[string]formatDefinition, len(formatDefinitions))
	aliasesToCanonical = make(map[string]string)
	targetsBySource = make(map[string][]string, len(formatDefinitions))
	for _, definition := range formatDefinitions {
		definitionsByFormat[definition.extension] = definition
		for _, alias := range definition.aliases {
			aliasesToCanonical[alias] = definition.extension
		}
	}
	for _, definition := range formatDefinitions {
		targetsBySource[definition.extension] = targetsForDefinition(definition)
	}
}

// normalizeFormatExt canonicalises API format values and filename extensions.
func normalizeFormatExt(ext string) string {
	ext = strings.ToLower(strings.TrimSpace(ext))
	ext = strings.TrimLeft(ext, ".")
	if canonical, ok := aliasesToCanonical[ext]; ok {
		return canonical
	}
	return ext
}

// Classify returns the category for a file extension (without a dot).
func Classify(ext string) (Category, bool) {
	definition, ok := definitionsByFormat[normalizeFormatExt(ext)]
	return definition.category, ok
}

func isKnownFormat(ext string) bool {
	_, ok := definitionsByFormat[normalizeFormatExt(ext)]
	return ok
}

func containsFormat(formats []string, target string) bool {
	for _, format := range formats {
		if format == target {
			return true
		}
	}
	return false
}

func hasDirectTarget(category Category, target string) bool {
	return containsFormat(directTargets[category], normalizeFormatExt(target))
}

func isOfficeBridgeCategory(category Category) bool {
	return category == CategoryWriter || category == CategoryCalc || category == CategoryImpress
}

func targetsForDefinition(definition formatDefinition) []string {
	if definition.limitedTo != nil {
		return append([]string(nil), definition.limitedTo...)
	}

	targets := append([]string(nil), directTargets[definition.category]...)
	if isOfficeBridgeCategory(definition.category) {
		for _, category := range categoryOrder {
			if category == definition.category {
				continue
			}
			targets = append(targets, bridgeTargets[category]...)
		}
	}

	result := make([]string, 0, len(targets))
	seen := make(map[string]struct{}, len(targets))
	for _, target := range targets {
		if target == definition.extension {
			continue
		}
		if _, exists := seen[target]; exists {
			continue
		}
		seen[target] = struct{}{}
		result = append(result, target)
	}
	return result
}

// ResolveConversion returns an exact, executable route. It is the single
// source of truth used by request validation, dispatch and GET /v1/formats.
func ResolveConversion(sourceExt, targetExt string) (ConversionRoute, bool) {
	source := normalizeFormatExt(sourceExt)
	target := normalizeFormatExt(targetExt)
	definition, sourceOK := definitionsByFormat[source]
	if !sourceOK || !isKnownFormat(target) || source == target || !containsFormat(targetsBySource[source], target) {
		return ConversionRoute{}, false
	}

	route := ConversionRoute{
		Source:          source,
		Target:          target,
		SourceCategory:  definition.category,
		HandlerCategory: definition.category,
		Kind:            ConversionDirect,
	}

	if hasDirectTarget(definition.category, target) {
		return route, true
	}

	targetDefinition := definitionsByFormat[target]
	if !isOfficeBridgeCategory(definition.category) || !isOfficeBridgeCategory(targetDefinition.category) {
		return ConversionRoute{}, false
	}

	// HTML/XHTML are already bridge documents. Route them straight into the
	// destination office importer and avoid a redundant html -> html export.
	if source == "html" || source == "xhtml" {
		route.HandlerCategory = targetDefinition.category
		return route, true
	}

	route.HandlerCategory = targetDefinition.category
	route.Kind = ConversionHTMLBridge
	return route, true
}

// ResolveCategory is kept for callers that only need the dispatch category.
func ResolveCategory(sourceExt, targetExt string) (Category, bool) {
	if route, ok := ResolveConversion(sourceExt, targetExt); ok {
		return route.HandlerCategory, true
	}
	return Classify(sourceExt)
}
