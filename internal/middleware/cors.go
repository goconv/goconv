package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

// CORSMiddleware returns a CORS handler whose behaviour is driven by viper
// configuration:
//
//   - cors.allowed_origins: comma-separated origin list; "*" allows all
//     origins (in which case credentials are never echoed back).
//   - cors.allow_credentials: whether Access-Control-Allow-Credentials is set.
//   - cors.allowed_methods / cors.allowed_headers: optional overrides; when
//     empty, the preflight request's echoed headers are returned.
func CORSMiddleware(cfg *viper.Viper) gin.HandlerFunc {
	allowed := parseOrigins(cfg.GetStringSlice("cors.allowed_origins"))
	if len(allowed) == 0 {
		allowed = parseOrigins([]string{cfg.GetString("cors.allowed_origins")})
	}
	allowAll := contains(allowed, "*")
	allowCredentials := cfg.GetBool("cors.allow_credentials")
	if allowAll {
		allowCredentials = false
	}
	methods := strings.Join(cfg.GetStringSlice("cors.allowed_methods"), ", ")
	headers := strings.Join(cfg.GetStringSlice("cors.allowed_headers"), ", ")

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			switch {
			case allowAll:
				c.Header("Access-Control-Allow-Origin", "*")
			case contains(allowed, origin):
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
			}
			if allowCredentials {
				c.Header("Access-Control-Allow-Credentials", "true")
			}
		}

		if c.Request.Method == http.MethodOptions {
			m := methods
			if m == "" {
				m = c.GetHeader("Access-Control-Request-Method")
			}
			h := headers
			if h == "" {
				h = c.GetHeader("Access-Control-Request-Headers")
			}
			if m != "" {
				c.Header("Access-Control-Allow-Methods", m)
			}
			if h != "" {
				c.Header("Access-Control-Allow-Headers", h)
			}
			c.Header("Access-Control-Max-Age", "7200")
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func parseOrigins(in []string) []string {
	out := make([]string, 0, len(in))
	for _, entry := range in {
		for _, raw := range strings.Split(entry, ",") {
			v := strings.TrimSpace(raw)
			if v != "" {
				out = append(out, v)
			}
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
