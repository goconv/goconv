package service

import (
	"strings"
	"testing"
)

func TestGetFilter(t *testing.T) {
	t.Parallel()

	if got, ok := GetFilter(CategoryWriter, "pdf"); !ok || got != "pdf" {
		t.Fatalf("writer pdf filter = (%q, %v), want (pdf, true)", got, ok)
	}
	if _, ok := GetFilter(CategoryPDF, "pdf"); ok {
		t.Fatal("CategoryPDF should not have LibreOffice filters")
	}
}

func TestBuildCSVFilter(t *testing.T) {
	t.Parallel()

	got := BuildCSVFilter(";", "'", "42")
	if !strings.Contains(got, "59,39,42") {
		t.Fatalf("BuildCSVFilter custom result = %q, want delimiter/quote/encoding payload", got)
	}

	defaults := BuildCSVFilter("", "", "")
	if !strings.Contains(defaults, "44,34,76") {
		t.Fatalf("BuildCSVFilter defaults = %q, want UTF-8 comma filter", defaults)
	}
}

func TestBuildTSVFilterAndIsCSVTarget(t *testing.T) {
	t.Parallel()

	if got := BuildTSVFilter("76"); !strings.Contains(got, "9,34,76") {
		t.Fatalf("BuildTSVFilter = %q, want tab delimiter", got)
	}
	if !IsCSVTarget("csv") || !IsCSVTarget("tsv") || IsCSVTarget("pdf") {
		t.Fatal("IsCSVTarget returned unexpected result")
	}
}

func TestLibreOfficeFilterMatrix(t *testing.T) {
	t.Parallel()

	want := map[Category][]string{
		CategoryWriter:  {"docx", "doc", "odt", "rtf", "txt", "html", "xhtml", "pdf", "epub", "png", "jpg"},
		CategoryCalc:    {"xlsx", "xls", "xlsm", "ods", "html", "pdf", "png", "jpg"},
		CategoryImpress: {"pptx", "ppt", "odp", "html", "pdf", "png", "jpg", "svg"},
		CategoryDraw:    {"odg", "svg", "pdf", "png", "jpg"},
	}
	for category, targets := range want {
		for _, target := range targets {
			filter, ok := GetFilter(category, target)
			if !ok || filter == "" {
				t.Errorf("GetFilter(%q, %q) = (%q, %v), want a filter", category, target, filter, ok)
			}
		}
	}
}
