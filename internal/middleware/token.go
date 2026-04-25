package middleware

import (
	"crypto/subtle"
	"net/http"
	"strings"

	v1 "github.com/goconv/goconv/api/v1"

	"github.com/gin-gonic/gin"
	"github.com/spf13/viper"
)

// healthExemptPaths are always accepted without authentication so probes and
// k8s readiness checks can succeed without the internal token.
var healthExemptPaths = map[string]struct{}{
	"/healthz":    {},
	"/readyz":     {},
	"/v1/healthz": {},
	"/v1/readyz":  {},
	"/v1/metrics": {},
}

// TokenAuth validates the X-Internal-Token header using a constant-time
// comparison and exempts health probes.
func TokenAuth(cfg *viper.Viper) gin.HandlerFunc {
	return func(c *gin.Context) {
		expectedToken := strings.TrimSpace(cfg.GetString("auth.token"))
		if expectedToken == "" {
			c.Next()
			return
		}
		if _, ok := healthExemptPaths[c.Request.URL.Path]; ok {
			c.Next()
			return
		}
		// Swagger UI and its generated JSON/YAML are always public so
		// operators can browse the API docs without provisioning a token.
		if strings.HasPrefix(c.Request.URL.Path, "/swagger/") {
			c.Next()
			return
		}

		token := c.GetHeader("X-Internal-Token")
		if token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(expectedToken)) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, v1.Response{
				Code:    v1.CodeFor(v1.ErrUnauthorized),
				Message: "invalid or missing X-Internal-Token",
				Data:    map[string]interface{}{},
			})
			return
		}
		c.Next()
	}
}
