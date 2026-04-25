package router

import (
	"github.com/goconv/goconv/internal/handler"
	"github.com/goconv/goconv/pkg/log"

	"github.com/spf13/viper"
)

type RouterDeps struct {
	Config           *viper.Viper
	Logger           *log.Logger
	HealthHandler    *handler.HealthHandler
	ConvertHandler   *handler.ConvertHandler
	ThumbnailHandler *handler.ThumbnailHandler
	PDFHandler       *handler.PDFHandler
	FormatsHandler   *handler.FormatsHandler
	OutputsHandler   *handler.OutputsHandler
}
