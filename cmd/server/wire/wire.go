//go:build wireinject
// +build wireinject

package wire

import (
	"goconv/internal/handler"
	"goconv/internal/router"
	"goconv/internal/server"
	"goconv/internal/service"
	"goconv/pkg/app"
	"goconv/pkg/log"
	serverhttp "goconv/pkg/server/http"

	"github.com/google/wire"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

var serviceSet = wire.NewSet(
	service.NewConverterService,
	service.NewRetentionJanitor,
)

var handlerSet = wire.NewSet(
	handler.NewHealthHandler,
	handler.NewConvertHandler,
	handler.NewThumbnailHandler,
	handler.NewPDFHandler,
	handler.NewFormatsHandler,
	handler.NewOutputsHandler,
)

var serverSet = wire.NewSet(
	server.NewHTTPServer,
)

func newApp(httpServer *serverhttp.Server, janitor *service.RetentionJanitor) (*app.App, func(), error) {
	return app.NewApp(
		app.WithServer(httpServer, janitor),
		app.WithName("goconv"),
	), func() {}, nil
}

func newZapLogger(logger *log.Logger) *zap.Logger {
	return logger.Logger
}

func NewWire(conf *viper.Viper, logger *log.Logger) (*app.App, func(), error) {
	panic(wire.Build(
		newZapLogger,
		serviceSet,
		handlerSet,
		serverSet,
		wire.Struct(new(router.RouterDeps), "*"),
		newApp,
	))
}
