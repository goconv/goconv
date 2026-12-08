package service

import (
	"reflect"
	"sort"
	"testing"
)

func TestConversionRegistryCompleteMatrix(t *testing.T) {
	t.Parallel()

	writerDirect := []string{"docx", "doc", "odt", "rtf", "txt", "html", "xhtml", "md", "pdf", "epub", "png", "jpg"}
	writerBridge := []string{"docx", "doc", "odt", "rtf", "txt", "xhtml", "md", "epub"}
	calcDirect := []string{"xlsx", "xls", "xlsm", "ods", "csv", "tsv", "json", "html", "pdf", "png", "jpg"}
	calcBridge := []string{"xlsx", "xls", "xlsm", "ods", "csv", "tsv"}
	impressDirect := []string{"pptx", "ppt", "odp", "html", "pdf", "png", "jpg", "svg"}
	impressBridge := []string{"pptx", "ppt", "odp"}
	drawDirect := []string{"odg", "svg", "pdf", "png", "jpg", "html"}

	want := make(map[string][]string)
	for _, source := range []string{"doc", "docx", "odt", "rtf", "txt", "html", "xhtml", "epub"} {
		want[source] = without(source, writerDirect, calcBridge, impressBridge)
	}
	want["md"] = []string{"docx", "odt", "rtf", "txt", "html", "pdf", "epub"}

	for _, source := range []string{"xls", "xlsx", "xlsm", "ods", "csv", "tsv"} {
		want[source] = without(source, calcDirect, writerBridge, impressBridge)
	}
	want["json"] = []string{"xlsx", "xls", "xlsm", "ods", "csv", "tsv", "html", "pdf", "png", "jpg"}

	for _, source := range []string{"ppt", "pptx", "odp"} {
		want[source] = without(source, impressDirect, writerBridge, calcBridge)
	}
	for _, source := range []string{"odg", "svg", "png", "jpg", "jpeg"} {
		want[source] = without(normalizeFormatExt(source), drawDirect)
	}
	want["pdf"] = []string{"png", "jpg", "html"}

	info := SupportedFormatsInfo()
	advertised := make(map[string][]string, len(info.Formats))
	for _, format := range info.Formats {
		if _, duplicate := advertised[format.Source]; duplicate {
			t.Fatalf("duplicate advertised source %q", format.Source)
		}
		advertised[format.Source] = format.Targets
	}

	if len(advertised) != len(want) {
		t.Fatalf("advertised %d sources, want %d", len(advertised), len(want))
	}

	allTargets := []string{
		"doc", "docx", "odt", "rtf", "txt", "html", "xhtml", "md", "epub",
		"xls", "xlsx", "xlsm", "ods", "csv", "tsv", "json",
		"ppt", "pptx", "odp", "odg", "svg", "png", "jpg", "pdf",
	}
	for source, targets := range want {
		assertSameFormatSet(t, source+" advertised targets", advertised[source], targets)
		for _, target := range allTargets {
			_, got := ResolveConversion(source, target)
			expected := containsFormat(targets, target)
			if got != expected {
				t.Errorf("ResolveConversion(%q, %q) supported = %v, want %v", source, target, got, expected)
			}
		}
		_, jpegSupported := ResolveConversion(source, "jpeg")
		if expected := containsFormat(targets, "jpg"); jpegSupported != expected {
			t.Errorf("ResolveConversion(%q, %q) supported = %v, want %v", source, "jpeg", jpegSupported, expected)
		}
	}
}

func TestConversionRegistryRouteStrategies(t *testing.T) {
	t.Parallel()

	tests := []struct {
		source    string
		target    string
		kind      ConversionKind
		handler   Category
		supported bool
	}{
		{source: "docx", target: "pdf", kind: ConversionDirect, handler: CategoryWriter, supported: true},
		{source: "xlsx", target: "json", kind: ConversionDirect, handler: CategoryCalc, supported: true},
		{source: "pptx", target: "svg", kind: ConversionDirect, handler: CategoryImpress, supported: true},
		{source: "png", target: "pdf", kind: ConversionDirect, handler: CategoryDraw, supported: true},
		{source: "pdf", target: "html", kind: ConversionDirect, handler: CategoryPDF, supported: true},
		{source: "docx", target: "xlsx", kind: ConversionHTMLBridge, handler: CategoryCalc, supported: true},
		{source: "xlsx", target: "pptx", kind: ConversionHTMLBridge, handler: CategoryImpress, supported: true},
		{source: "pptx", target: "md", kind: ConversionHTMLBridge, handler: CategoryWriter, supported: true},
		{source: "html", target: "xlsx", kind: ConversionDirect, handler: CategoryCalc, supported: true},
		{source: "xhtml", target: "pptx", kind: ConversionDirect, handler: CategoryImpress, supported: true},
		{source: "md", target: "xlsx", supported: false},
		{source: "json", target: "docx", supported: false},
		{source: "pdf", target: "webp", supported: false},
		{source: "docx", target: "docx", supported: false},
	}

	for _, test := range tests {
		route, ok := ResolveConversion(test.source, test.target)
		if ok != test.supported {
			t.Fatalf("ResolveConversion(%q, %q) supported = %v, want %v", test.source, test.target, ok, test.supported)
		}
		if !ok {
			continue
		}
		if route.Kind != test.kind || route.HandlerCategory != test.handler {
			t.Fatalf("ResolveConversion(%q, %q) = %+v, want kind=%q handler=%q", test.source, test.target, route, test.kind, test.handler)
		}
	}
}

func TestNormalizeFormatExt(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		" DOCX ":  "docx",
		".PDF":    "pdf",
		"...JpEg": "jpg",
		"":        "",
	}
	for input, expected := range tests {
		if got := normalizeFormatExt(input); got != expected {
			t.Errorf("normalizeFormatExt(%q) = %q, want %q", input, got, expected)
		}
	}
}

func TestDirectTargetsHaveImplementations(t *testing.T) {
	t.Parallel()

	for category, targets := range directTargets {
		for _, target := range targets {
			implementedWithoutFilter := false
			switch category {
			case CategoryWriter:
				implementedWithoutFilter = target == "md" || isImageTarget(target)
			case CategoryCalc:
				implementedWithoutFilter = target == "json" || IsCSVTarget(target) || isImageTarget(target)
			case CategoryImpress:
				implementedWithoutFilter = isImageTarget(target)
			case CategoryDraw:
				implementedWithoutFilter = target == "html" || isImageTarget(target)
			case CategoryPDF:
				implementedWithoutFilter = target == "html" || isImageTarget(target)
			}
			if implementedWithoutFilter {
				continue
			}
			if _, ok := GetFilter(category, target); !ok {
				t.Errorf("direct target %s -> %s has no implementation or LibreOffice filter", category, target)
			}
		}
	}
}

func without(excluded string, groups ...[]string) []string {
	var result []string
	seen := make(map[string]struct{})
	for _, group := range groups {
		for _, format := range group {
			if format == excluded {
				continue
			}
			if _, exists := seen[format]; exists {
				continue
			}
			seen[format] = struct{}{}
			result = append(result, format)
		}
	}
	return result
}

func assertSameFormatSet(t *testing.T, label string, got, want []string) {
	t.Helper()
	gotCopy := append([]string(nil), got...)
	wantCopy := append([]string(nil), want...)
	sort.Strings(gotCopy)
	sort.Strings(wantCopy)
	if !reflect.DeepEqual(gotCopy, wantCopy) {
		t.Errorf("%s = %v, want %v", label, gotCopy, wantCopy)
	}
}
