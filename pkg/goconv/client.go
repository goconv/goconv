package goconv

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// HTTPClient is the concrete goconv HTTP client.
type HTTPClient struct {
	baseURL         string
	token           string
	httpClient      *http.Client
	fallbackEnabled bool
	fallback        *LocalFallback
	maxRetries      int
	retryBackoff    time.Duration
}

// New creates a goconv HTTP client with request helpers and artifact download
// support.
func New(baseURL string, opts ...Option) *HTTPClient {
	c := &HTTPClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 150 * time.Second,
		},
		maxRetries:   1,
		retryBackoff: 200 * time.Millisecond,
	}
	for _, opt := range opts {
		opt(c)
	}
	if c.fallbackEnabled {
		c.fallback = NewLocalFallback()
	}
	return c
}

func (c *HTTPClient) Convert(ctx context.Context, req ConvertRequest) (*ConvertResult, error) {
	bodyFn, contentType, err := convertMultipartBody(req)
	if err != nil {
		return nil, err
	}

	var result ConvertResult
	if err := c.doRequest(ctx, http.MethodPost, "/v1/convert", contentType, bodyFn, &result); err != nil {
		if c.fallback != nil && isConnectionError(err) {
			return c.fallback.Convert(ctx, req)
		}
		return nil, err
	}
	return &result, nil
}

func convertMultipartBody(req ConvertRequest) (bodyFactory, string, error) {
	buf := &bytes.Buffer{}
	writer := multipart.NewWriter(buf)

	part, err := writer.CreateFormFile("file", req.FileName)
	if err != nil {
		return nil, "", fmt.Errorf("create form file: %w", err)
	}
	if _, err := part.Write(req.FileData); err != nil {
		return nil, "", fmt.Errorf("write file data: %w", err)
	}

	_ = writer.WriteField("target_format", req.TargetFormat)
	if req.SourceFormat != "" {
		_ = writer.WriteField("source_format", req.SourceFormat)
	}
	if req.BundleAssets {
		_ = writer.WriteField("bundle_assets", "true")
	}
	if req.CSVOptions != nil {
		data, _ := json.Marshal(req.CSVOptions)
		_ = writer.WriteField("csv_options", string(data))
	}
	if req.PDFOptions != nil {
		data, _ := json.Marshal(req.PDFOptions)
		_ = writer.WriteField("pdf_options", string(data))
	}
	if req.ImageOptions != nil {
		data, _ := json.Marshal(req.ImageOptions)
		_ = writer.WriteField("image_options", string(data))
	}
	if req.Sheet != nil {
		data, _ := json.Marshal(req.Sheet)
		_ = writer.WriteField("sheet", string(data))
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}

	payload := buf.Bytes()
	return func() io.Reader { return bytes.NewReader(payload) }, writer.FormDataContentType(), nil
}

func (c *HTTPClient) Thumbnail(ctx context.Context, req ThumbnailRequest) (*ConvertResult, error) {
	buf := &bytes.Buffer{}
	writer := multipart.NewWriter(buf)

	part, err := writer.CreateFormFile("file", req.FileName)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(req.FileData); err != nil {
		return nil, err
	}

	if req.Format != "" {
		_ = writer.WriteField("format", req.Format)
	}
	if req.Width > 0 {
		_ = writer.WriteField("width", strconv.Itoa(req.Width))
	}
	if req.Height > 0 {
		_ = writer.WriteField("height", strconv.Itoa(req.Height))
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	payload := buf.Bytes()
	bodyFn := func() io.Reader { return bytes.NewReader(payload) }

	var result ConvertResult
	if err := c.doRequest(ctx, http.MethodPost, "/v1/thumbnail", writer.FormDataContentType(), bodyFn, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *HTTPClient) PDFPages(ctx context.Context, req PDFPagesRequest) ([]Asset, error) {
	bodyFn, contentType, err := simplePDFBody(req.FileData, map[string]string{
		"pages":  req.Pages,
		"format": req.Format,
		"dpi":    optionalInt(req.DPI),
	})
	if err != nil {
		return nil, err
	}

	var resp struct {
		URL    string  `json:"url,omitempty"`
		Assets []Asset `json:"assets"`
	}
	if err := c.doRequest(ctx, http.MethodPost, "/v1/pdf/pages", contentType, bodyFn, &resp); err != nil {
		return nil, err
	}
	return resp.Assets, nil
}

func (c *HTTPClient) PDFSplit(ctx context.Context, req PDFSplitRequest) ([]Asset, error) {
	bodyFn, contentType, err := simplePDFBody(req.FileData, map[string]string{
		"ranges": req.Ranges,
	})
	if err != nil {
		return nil, err
	}

	var resp struct {
		URL    string  `json:"url,omitempty"`
		Assets []Asset `json:"assets"`
	}
	if err := c.doRequest(ctx, http.MethodPost, "/v1/pdf/split", contentType, bodyFn, &resp); err != nil {
		return nil, err
	}
	return resp.Assets, nil
}

func (c *HTTPClient) PDFMerge(ctx context.Context, req PDFMergeRequest) (*Asset, error) {
	buf := &bytes.Buffer{}
	writer := multipart.NewWriter(buf)

	for _, file := range req.uploadFiles() {
		part, err := writer.CreateFormFile("files", file.Name)
		if err != nil {
			return nil, err
		}
		if _, err := part.Write(file.Data); err != nil {
			return nil, err
		}
	}
	if req.Order != "" {
		_ = writer.WriteField("order", req.Order)
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}

	payload := buf.Bytes()
	bodyFn := func() io.Reader { return bytes.NewReader(payload) }

	var resp struct {
		Format      string `json:"format"`
		URL         string `json:"url,omitempty"`
		ContentType string `json:"content_type"`
	}
	if err := c.doRequest(ctx, http.MethodPost, "/v1/pdf/merge", writer.FormDataContentType(), bodyFn, &resp); err != nil {
		return nil, err
	}
	return &Asset{Name: "merged.pdf", ContentType: resp.ContentType, URL: resp.URL}, nil
}

func (c *HTTPClient) PDFCompress(ctx context.Context, req PDFCompressRequest) (*Asset, error) {
	bodyFn, contentType, err := simplePDFBody(req.FileData, map[string]string{
		"quality": req.Quality,
	})
	if err != nil {
		return nil, err
	}

	var resp struct {
		Format      string `json:"format"`
		URL         string `json:"url,omitempty"`
		ContentType string `json:"content_type"`
	}
	if err := c.doRequest(ctx, http.MethodPost, "/v1/pdf/compress", contentType, bodyFn, &resp); err != nil {
		return nil, err
	}
	return &Asset{Name: "compressed.pdf", ContentType: resp.ContentType, URL: resp.URL}, nil
}

func (c *HTTPClient) Formats(ctx context.Context) (*FormatsInfo, error) {
	var info FormatsInfo
	if err := c.doRequest(ctx, http.MethodGet, "/v1/formats", "", nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func (c *HTTPClient) HealthCheck(ctx context.Context) error {
	return c.doRequest(ctx, http.MethodGet, "/v1/healthz", "", nil, nil)
}

// Download fetches artifact bytes from a fully-qualified URL using the same
// token and underlying HTTP client as the API calls.
func (c *HTTPClient) Download(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	if c.token != "" {
		req.Header.Set("X-Internal-Token", c.token)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if err := decodeStatusError(resp.StatusCode, body); err != nil {
		return nil, err
	}
	return body, nil
}

// DownloadResult downloads the primary artifact referenced by a ConvertResult.
func (c *HTTPClient) DownloadResult(ctx context.Context, result *ConvertResult) ([]byte, error) {
	if result == nil || result.URL == "" {
		return nil, fmt.Errorf("convert result has no download url")
	}
	return c.Download(ctx, result.URL)
}

// DownloadAsset downloads an auxiliary artifact referenced by an Asset.
func (c *HTTPClient) DownloadAsset(ctx context.Context, asset Asset) ([]byte, error) {
	if asset.URL == "" {
		return nil, fmt.Errorf("asset %q has no download url", asset.Name)
	}
	return c.Download(ctx, asset.URL)
}

// bodyFactory produces a fresh reader on every invocation so the client can
// safely retry requests without rewinding a consumed reader.
type bodyFactory func() io.Reader

// simplePDFBody builds a multipart body with a single file + string fields.
func simplePDFBody(fileData []byte, fields map[string]string) (bodyFactory, string, error) {
	buf := &bytes.Buffer{}
	writer := multipart.NewWriter(buf)
	part, err := writer.CreateFormFile("file", "input.pdf")
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(fileData); err != nil {
		return nil, "", err
	}
	for k, v := range fields {
		if v == "" {
			continue
		}
		if err := writer.WriteField(k, v); err != nil {
			return nil, "", err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	payload := buf.Bytes()
	return func() io.Reader { return bytes.NewReader(payload) }, writer.FormDataContentType(), nil
}

func optionalInt(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func (c *HTTPClient) doRequest(ctx context.Context, method, path, contentType string, bodyFn bodyFactory, dest interface{}) error {
	retries := c.maxRetries
	if retries < 0 {
		retries = 0
	}
	return c.doRequestWithRetry(ctx, method, path, contentType, bodyFn, dest, retries)
}

func (c *HTTPClient) doRequestWithRetry(ctx context.Context, method, path, contentType string, bodyFn bodyFactory, dest interface{}, retriesLeft int) error {
	url := c.baseURL + path

	var body io.Reader
	if bodyFn != nil {
		body = bodyFn()
	}

	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.token != "" {
		req.Header.Set("X-Internal-Token", c.token)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if retriesLeft > 0 && isRetryable(err) {
			if werr := waitBackoff(ctx, c.retryBackoff); werr != nil {
				return werr
			}
			return c.doRequestWithRetry(ctx, method, path, contentType, bodyFn, dest, retriesLeft-1)
		}
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode == http.StatusServiceUnavailable && retriesLeft > 0 {
		if werr := waitBackoff(ctx, c.retryBackoff); werr != nil {
			return werr
		}
		return c.doRequestWithRetry(ctx, method, path, contentType, bodyFn, dest, retriesLeft-1)
	}

	return decodeAPIResponse(resp.StatusCode, respBody, dest)
}

type apiEnvelope struct {
	Code    *int            `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

func (e apiEnvelope) responseError() *ErrorResponse {
	result := &ErrorResponse{Code: strconv.Itoa(*e.Code), Message: e.Message}
	var details struct {
		Stderr string `json:"stderr"`
	}
	if json.Unmarshal(e.Data, &details) == nil {
		result.Stderr = details.Stderr
	}
	return result
}

func decodeAPIResponse(statusCode int, body []byte, dest interface{}) error {
	if err := decodeStatusError(statusCode, body); err != nil {
		return err
	}
	var envelope apiEnvelope
	if json.Unmarshal(body, &envelope) == nil && envelope.Code != nil {
		if *envelope.Code != 0 {
			return envelope.responseError()
		}
		if dest != nil && (len(envelope.Data) == 0 || bytes.Equal(envelope.Data, []byte("null"))) {
			return fmt.Errorf("decode response: missing result data")
		}
		body = envelope.Data
	}
	if dest != nil {
		if err := json.Unmarshal(body, dest); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	}
	return nil
}

func decodeStatusError(statusCode int, respBody []byte) error {
	if statusCode < 400 {
		return nil
	}
	var errResp ErrorResponse
	if json.Unmarshal(respBody, &errResp) == nil && errResp.Code != "" {
		return &errResp
	}
	var envelope apiEnvelope
	if json.Unmarshal(respBody, &envelope) == nil && envelope.Code != nil {
		return envelope.responseError()
	}
	return fmt.Errorf("goconv error %d: %s", statusCode, string(respBody))
}

func isRetryable(err error) bool {
	return isConnectionError(err)
}

// waitBackoff sleeps for d or returns immediately if ctx is cancelled.
func waitBackoff(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("request cancelled during retry backoff: %w", ctx.Err())
	}
}

func isConnectionError(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "connection refused") ||
		strings.Contains(s, "no such host") ||
		strings.Contains(s, "dial tcp") ||
		strings.Contains(s, "EOF") ||
		strings.Contains(s, "context deadline exceeded") ||
		strings.Contains(s, "connection reset")
}
