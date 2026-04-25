package server

import (
	"time"

	"github.com/goconv/goconv/docs"
	"github.com/goconv/goconv/internal/middleware"
	"github.com/goconv/goconv/internal/router"
	serverhttp "github.com/goconv/goconv/pkg/server/http"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	swaggerfiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

func NewHTTPServer(deps router.RouterDeps) *serverhttp.Server {
	if deps.Config.GetString("env") == "prod" {
		gin.SetMode(gin.ReleaseMode)
	}
	bodyLogWhiteList := []string{
		"POST:/v1/convert",
		"POST:/v1/thumbnail",
		"POST:/v1/pdf/(pages|split|merge|compress)",
	}
	shutdownTimeout := deps.Config.GetDuration("http.shutdown_timeout")
	if shutdownTimeout <= 0 {
		shutdownTimeout = 15 * time.Second
	}
	s := serverhttp.NewServer(
		gin.New(),
		deps.Logger,
		serverhttp.WithServerHost(deps.Config.GetString("http.host")),
		serverhttp.WithServerPort(deps.Config.GetInt("http.port")),
		serverhttp.WithShutdownTimeout(shutdownTimeout),
	)
	// Register middlewares before any routes so every route (including
	// swagger) is protected by recovery, CORS, metrics, auth, and logging.
	s.Use(gin.Recovery())
	s.Use(
		middleware.CORSMiddleware(deps.Config),
		middleware.Metrics(),
		middleware.TokenAuth(deps.Config),
		middleware.ResponseLogMiddleware(deps.Logger, bodyLogWhiteList),
		middleware.RequestLogMiddleware(deps.Logger, bodyLogWhiteList),
	)

	// swagger doc
	docs.SwaggerInfo.BasePath = "/"
	s.GET("/swagger/*any", ginSwagger.WrapHandler(
		swaggerfiles.Handler,
		ginSwagger.DefaultModelsExpandDepth(-1),
		ginSwagger.PersistAuthorization(true),
	))

	s.GET("/v1/metrics", gin.WrapH(promhttp.Handler()))

	v1 := s.Group("/v1")
	router.InitHealthRouter(deps, v1)
	router.InitConvertRouter(deps, v1)
	router.InitThumbnailRouter(deps, v1)
	router.InitFormatsRouter(deps, v1)
	router.InitPDFRouter(deps, v1)
	router.InitOutputsRouter(deps, v1)

	return s
}
