package middleware

import (
	"bytes"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/goconv/goconv/pkg/log"

	"github.com/duke-git/lancet/v2/cryptor"
	"github.com/duke-git/lancet/v2/random"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	requestBodyLogLimit  = 4 * 1024
	responseBodyLogLimit = 4 * 1024
)

type compiledPattern struct {
	method string
	re     *regexp.Regexp
}

// compileWhiteList pre-compiles patterns once so per-request matching does not
// recompile regex. Malformed patterns are skipped with a warning via logger.
func compileWhiteList(patterns []string, logger *log.Logger) []compiledPattern {
	out := make([]compiledPattern, 0, len(patterns))
	for _, p := range patterns {
		method := ""
		pat := p
		if parts := strings.SplitN(p, ":", 2); len(parts) == 2 {
			method = parts[0]
			pat = parts[1]
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			if logger != nil {
				logger.Error("invalid log whitelist pattern", zap.String("pattern", p), zap.Error(err))
			}
			continue
		}
		out = append(out, compiledPattern{method: method, re: re})
	}
	return out
}

func matchCompiledWhiteList(ctx *gin.Context, list []compiledPattern) bool {
	for _, c := range list {
		if c.method != "" && ctx.Request.Method != c.method {
			continue
		}
		if c.re.MatchString(ctx.Request.URL.Path) {
			return true
		}
	}
	return false
}

func RequestLogMiddleware(logger *log.Logger, whiteList []string) gin.HandlerFunc {
	compiled := compileWhiteList(whiteList, logger)
	return func(ctx *gin.Context) {
		skipBody := matchCompiledWhiteList(ctx, compiled)

		uuid, err := random.UUIdV4()
		if err != nil {
			logger.WithContext(ctx).Warn("failed to generate trace uuid", zap.Error(err))
			ctx.Next()
			return
		}
		trace := cryptor.Md5String(uuid)
		logger.WithValue(ctx, zap.String("trace", trace))
		logger.WithValue(ctx, zap.String("request_method", ctx.Request.Method))
		logger.WithValue(ctx, zap.Any("request_headers", ctx.Request.Header))
		logger.WithValue(ctx, zap.String("request_url", ctx.Request.URL.String()))

		if !skipBody && ctx.Request.Body != nil && isLoggableContentType(ctx.Request.Header.Get("Content-Type")) {
			bodyBytes, readErr := ctx.GetRawData()
			if readErr != nil {
				logger.WithContext(ctx).Warn("failed to read request body for logging", zap.Error(readErr))
			}
			ctx.Request.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
			if readErr == nil {
				logger.WithValue(ctx, zap.String("request_params", truncate(bodyBytes, requestBodyLogLimit)))
			}
		}
		logger.WithContext(ctx).Info("Request")
		ctx.Next()
	}
}

func ResponseLogMiddleware(logger *log.Logger, whiteList []string) gin.HandlerFunc {
	compiled := compileWhiteList(whiteList, logger)
	return func(ctx *gin.Context) {
		skipBody := matchCompiledWhiteList(ctx, compiled)
		var blw *bodyLogWriter
		if !skipBody {
			blw = &bodyLogWriter{body: bytes.NewBuffer(nil), limit: responseBodyLogLimit, ResponseWriter: ctx.Writer}
			ctx.Writer = blw
		}
		startTime := time.Now()
		ctx.Next()
		duration := time.Since(startTime).String()
		ctx.Header("X-Response-Time", duration)

		if !skipBody && blw != nil && isLoggableContentType(ctx.Writer.Header().Get("Content-Type")) {
			logger.WithContext(ctx).Info("Response",
				zap.String("response_body", blw.body.String()),
				zap.Int("response_size", blw.written),
				zap.String("time", duration))
		} else {
			logger.WithContext(ctx).Info("Response", zap.String("time", duration))
		}
	}
}

// isLoggableContentType returns true when the body is textual and worth
// emitting to the structured log stream.
func isLoggableContentType(ct string) bool {
	if ct == "" {
		return true
	}
	ct = strings.ToLower(ct)
	if i := strings.Index(ct, ";"); i >= 0 {
		ct = strings.TrimSpace(ct[:i])
	}
	if strings.HasPrefix(ct, "text/") {
		return true
	}
	switch ct {
	case "application/json", "application/xml", "application/x-www-form-urlencoded":
		return true
	}
	return false
}

func truncate(b []byte, limit int) string {
	if len(b) <= limit {
		return string(b)
	}
	return string(b[:limit]) + "...[truncated]"
}

type bodyLogWriter struct {
	gin.ResponseWriter
	body    *bytes.Buffer
	limit   int
	written int
}

func (w *bodyLogWriter) Write(b []byte) (int, error) {
	w.written += len(b)
	if remaining := w.limit - w.body.Len(); remaining > 0 {
		if len(b) <= remaining {
			w.body.Write(b)
		} else {
			w.body.Write(b[:remaining])
			w.body.WriteString("...[truncated]")
		}
	}
	return w.ResponseWriter.Write(b)
}
