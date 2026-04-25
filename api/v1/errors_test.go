package v1

import (
	"errors"
	"net/http"
	"testing"
)

func TestHTTPStatusForError(t *testing.T) {
	t.Parallel()

	tests := map[error]int{
		ErrSuccess:               http.StatusOK,
		ErrInvalidRequest:        http.StatusBadRequest,
		ErrUnsupportedConversion: http.StatusBadRequest,
		ErrEncryptedFile:         http.StatusBadRequest,
		ErrUnauthorized:          http.StatusUnauthorized,
		ErrFileTooLarge:          http.StatusRequestEntityTooLarge,
		ErrConvertTimeout:        http.StatusGatewayTimeout,
		ErrQueueFull:             http.StatusServiceUnavailable,
		ErrConvertFailed:         http.StatusInternalServerError,
		ErrInternal:              http.StatusInternalServerError,
		errors.New("UNKNOWN"):    http.StatusInternalServerError,
	}

	for err, want := range tests {
		if got := HTTPStatusForError(err); got != want {
			t.Fatalf("HTTPStatusForError(%v) = %d, want %d", err, got, want)
		}
	}

	if got := HTTPStatusForError(nil); got != http.StatusOK {
		t.Fatalf("HTTPStatusForError(nil) = %d, want 200", got)
	}
}

func TestCodeFor(t *testing.T) {
	t.Parallel()

	if code := CodeFor(ErrSuccess); code != 0 {
		t.Fatalf("CodeFor(ErrSuccess) = %d, want 0", code)
	}
	if code := CodeFor(ErrInvalidRequest); code != 40001 {
		t.Fatalf("CodeFor(ErrInvalidRequest) = %d, want 40001", code)
	}
	if code := CodeFor(errors.New("UNKNOWN")); code != 500 {
		t.Fatalf("CodeFor(unknown) = %d, want 500", code)
	}
	if code := CodeFor(nil); code != 0 {
		t.Fatalf("CodeFor(nil) = %d, want 0", code)
	}
}
