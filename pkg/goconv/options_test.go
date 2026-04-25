package goconv

import "testing"

func TestOptionsApplyToHTTPClient(t *testing.T) {
	t.Parallel()

	c := &HTTPClient{}
	WithToken("secret")(c)
	WithLocalFallback(true)(c)

	if c.token != "secret" {
		t.Fatalf("token = %q, want secret", c.token)
	}
	if !c.fallbackEnabled {
		t.Fatal("fallback should be enabled")
	}
}

func TestErrorResponseError(t *testing.T) {
	t.Parallel()

	if got := (&ErrorResponse{Code: "X", Message: "broken"}).Error(); got != "X: broken" {
		t.Fatalf("Error() = %q, want %q", got, "X: broken")
	}
	if got := (&ErrorResponse{Code: "X", Message: "broken", Stderr: "stderr"}).Error(); got != "X: broken (stderr)" {
		t.Fatalf("Error() with stderr = %q", got)
	}
}
