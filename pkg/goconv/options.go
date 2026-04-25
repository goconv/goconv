package goconv

import (
	"net/http"
	"time"
)

// Option configures an HTTPClient.
type Option func(*HTTPClient)

// WithToken sets the authentication token.
func WithToken(token string) Option {
	return func(c *HTTPClient) {
		c.token = token
	}
}

// WithLocalFallback enables local soffice fallback when goconv is unreachable.
func WithLocalFallback(enable bool) Option {
	return func(c *HTTPClient) {
		c.fallbackEnabled = enable
	}
}

// WithHTTPClient overrides the underlying HTTP client.
func WithHTTPClient(client *http.Client) Option {
	return func(c *HTTPClient) {
		if client != nil {
			c.httpClient = client
		}
	}
}

// WithTimeout sets the default HTTP request timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *HTTPClient) {
		if d > 0 && c.httpClient != nil {
			c.httpClient.Timeout = d
		}
	}
}

// WithRetries controls how many times transient network errors are retried.
func WithRetries(n int) Option {
	return func(c *HTTPClient) {
		if n >= 0 {
			c.maxRetries = n
		}
	}
}

// WithRetryBackoff sets the delay between retries.
func WithRetryBackoff(d time.Duration) Option {
	return func(c *HTTPClient) {
		if d > 0 {
			c.retryBackoff = d
		}
	}
}
