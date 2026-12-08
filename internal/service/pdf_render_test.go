package service

import (
	"reflect"
	"testing"
)

func TestParsePages(t *testing.T) {
	t.Parallel()

	tests := []struct {
		spec      string
		total     int
		wantPages []int
	}{
		{spec: "", total: 3, wantPages: []int{1, 2, 3}},
		{spec: "all", total: 2, wantPages: []int{1, 2}},
		{spec: "1, 3, 5-6", total: 10, wantPages: []int{1, 3, 5, 6}},
		{spec: "0, 2, nope", total: 10, wantPages: []int{2}},
	}

	for _, tt := range tests {
		if got := ParsePages(tt.spec, tt.total); !reflect.DeepEqual(got, tt.wantPages) {
			t.Fatalf("ParsePages(%q, %d) = %v, want %v", tt.spec, tt.total, got, tt.wantPages)
		}
	}
}

func TestParsePagesStrict(t *testing.T) {
	t.Parallel()

	got, err := ParsePagesStrict("3,1-2,2", 3)
	if err != nil {
		t.Fatalf("ParsePagesStrict valid selection: %v", err)
	}
	if want := []int{3, 1, 2}; !reflect.DeepEqual(got, want) {
		t.Fatalf("ParsePagesStrict = %v, want %v", got, want)
	}

	for _, spec := range []string{"0", "1,,2", "3-1", "1-nope", "1-2-3"} {
		if _, err := ParsePagesStrict(spec, 0); err == nil {
			t.Errorf("ParsePagesStrict(%q) unexpectedly succeeded", spec)
		}
	}
	if _, err := ParsePagesStrict("4", 3); err == nil {
		t.Error("ParsePagesStrict accepted a page beyond totalPages")
	}
}
