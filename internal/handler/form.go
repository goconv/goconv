package handler

import (
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// errFileTooLarge is returned by readCapped when the uploaded payload
// exceeds the configured maximum size.
var errFileTooLarge = errors.New("uploaded file exceeds maximum size")

// readCapped reads from r into memory while enforcing a hard upper bound.
// It returns errFileTooLarge if the stream contains more than maxBytes
// regardless of what the multipart header claimed.
func readCapped(r io.Reader, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		return io.ReadAll(r)
	}
	limited := io.LimitReader(r, maxBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, errFileTooLarge
	}
	return data, nil
}

func formValue(c *gin.Context, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(c.PostForm(key)); value != "" {
			return value
		}
	}
	return ""
}

func formBool(c *gin.Context, defaultValue bool, keys ...string) (bool, error) {
	for _, key := range keys {
		value := strings.TrimSpace(c.PostForm(key))
		if value == "" {
			continue
		}
		if parsed, err := strconv.ParseBool(value); err == nil {
			return parsed, nil
		}
		switch strings.ToLower(value) {
		case "on", "yes", "y":
			return true, nil
		case "off", "no", "n":
			return false, nil
		}
		return false, fmt.Errorf("%s must be a boolean", key)
	}
	return defaultValue, nil
}

func uploadedFile(c *gin.Context) (multipart.File, *multipart.FileHeader, error) {
	file, header, err := c.Request.FormFile("file")
	if err == nil {
		return file, header, nil
	}

	form, formErr := c.MultipartForm()
	if formErr != nil {
		// Surface the MultipartForm failure (the reason we actually
		// could not find a file) instead of the original FormFile
		// "no such file" error which is only informational.
		return nil, nil, formErr
	}

	for _, headers := range form.File {
		if len(headers) == 0 {
			continue
		}
		file, openErr := headers[0].Open()
		if openErr != nil {
			return nil, nil, openErr
		}
		return file, headers[0], nil
	}

	return nil, nil, errors.New("no uploaded file found")
}
