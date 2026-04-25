package service

import "testing"

func TestClassify(t *testing.T) {
	t.Parallel()

	tests := []struct {
		ext  string
		want Category
		ok   bool
	}{
		{ext: "docx", want: CategoryWriter, ok: true},
		{ext: "xlsx", want: CategoryCalc, ok: true},
		{ext: "json", want: CategoryCalc, ok: true},
		{ext: "pptx", want: CategoryImpress, ok: true},
		{ext: "svg", want: CategoryDraw, ok: true},
		{ext: "png", want: CategoryDraw, ok: true},
		{ext: "jpeg", want: CategoryDraw, ok: true},
		{ext: "pdf", want: CategoryPDF, ok: true},
		{ext: "unknown", ok: false},
	}

	for _, tt := range tests {
		got, ok := Classify(tt.ext)
		if ok != tt.ok || got != tt.want {
			t.Fatalf("Classify(%q) = (%q, %v), want (%q, %v)", tt.ext, got, ok, tt.want, tt.ok)
		}
	}
}

func TestResolveCategory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		source string
		target string
		want   Category
		ok     bool
	}{
		{source: "pdf", target: "png", want: CategoryPDF, ok: true},
		{source: "png", target: "pdf", want: CategoryDraw, ok: true},
		{source: "jpeg", target: "svg", want: CategoryDraw, ok: true},
		{source: "html", target: "xlsx", want: CategoryCalc, ok: true},
		{source: "json", target: "csv", want: CategoryCalc, ok: true},
		{source: "html", target: "pptx", want: CategoryImpress, ok: true},
		{source: "html", target: "pdf", want: CategoryWriter, ok: true},
		{source: "docx", target: "pdf", want: CategoryWriter, ok: true},
		{source: "unknown", target: "pdf", ok: false},
	}

	for _, tt := range tests {
		got, ok := ResolveCategory(tt.source, tt.target)
		if ok != tt.ok || got != tt.want {
			t.Fatalf("ResolveCategory(%q, %q) = (%q, %v), want (%q, %v)", tt.source, tt.target, got, ok, tt.want, tt.ok)
		}
	}
}
