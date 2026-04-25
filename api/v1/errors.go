package v1

import "net/http"

// Predefined API errors. Each entry is registered in errorCodeMap with a
// stable numeric code so HandleError/HandleSuccess can resolve both the code
// and the human message from the error value alone.
var (
	ErrSuccess = newError(0, "success")

	ErrInvalidRequest        = newError(40001, "invalid request")
	ErrUnsupportedConversion = newError(40002, "unsupported conversion")
	ErrEncryptedFile         = newError(40003, "encrypted file")
	ErrUnauthorized          = newError(40100, "unauthorized")
	ErrFileTooLarge          = newError(41300, "file too large")
	ErrConvertFailed         = newError(50001, "convert failed")
	ErrConvertTimeout        = newError(50401, "convert timeout")
	ErrQueueFull             = newError(50301, "queue full")
	ErrInternal              = newError(50000, "internal error")
)

// HTTPStatusForError maps a predefined API error value to the HTTP status
// that should be returned alongside the envelope.
func HTTPStatusForError(err error) int {
	switch err {
	case nil, ErrSuccess:
		return http.StatusOK
	case ErrInvalidRequest, ErrUnsupportedConversion, ErrEncryptedFile:
		return http.StatusBadRequest
	case ErrUnauthorized:
		return http.StatusUnauthorized
	case ErrFileTooLarge:
		return http.StatusRequestEntityTooLarge
	case ErrConvertTimeout:
		return http.StatusGatewayTimeout
	case ErrQueueFull:
		return http.StatusServiceUnavailable
	case ErrConvertFailed, ErrInternal:
		return http.StatusInternalServerError
	default:
		return http.StatusInternalServerError
	}
}

// CodeFor returns the numeric envelope code registered for a predefined
// error, or 500 when the value is unknown.
func CodeFor(err error) int {
	if err == nil {
		return errorCodeMap[ErrSuccess]
	}
	if code, ok := errorCodeMap[err]; ok {
		return code
	}
	return 500
}
