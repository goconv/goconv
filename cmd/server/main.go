package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/goconv/goconv/cmd/server/wire"
	"github.com/goconv/goconv/pkg/config"
	"github.com/goconv/goconv/pkg/log"

	"go.uber.org/zap"
)

// @title           GoConv API
// @version         1.0.0
// @description     Headless document conversion API powered by LibreOffice, Pandoc, Poppler, and Ghostscript.
// @termsOfService  https://github.com/goconv/goconv
// @contact.name    GoConv
// @contact.url     https://github.com/goconv/goconv
// @contact.email   opensource@goconv.dev
// @license.name    MIT
// @license.url     https://opensource.org/licenses/MIT
// @host            localhost:8000
// @BasePath        /
// @securityDefinitions.apikey ApiKeyAuth
// @in              header
// @name            X-Internal-Token
// @description     Set this header when token auth is enabled.
// @externalDocs.description  Project repository
// @externalDocs.url          https://github.com/goconv/goconv
func main() {
	envConf := flag.String("conf", "config/local.yml", "config path, eg: -conf ./config/local.yml")
	flag.Parse()

	conf := config.NewConfig(*envConf)
	logger := log.NewLog(conf)

	if err := validateConfig(conf, logger); err != nil {
		logger.Error("invalid configuration", zap.Error(err))
		os.Exit(1)
	}

	app, cleanup, err := wire.NewWire(conf, logger)
	if err != nil {
		logger.Error("wire initialization failed", zap.Error(err))
		os.Exit(1)
	}
	defer cleanup()

	logger.Info("server start",
		zap.String("host", fmt.Sprintf("http://%s:%d", conf.GetString("http.host"), conf.GetInt("http.port"))))
	logger.Info("docs addr",
		zap.String("addr", fmt.Sprintf("http://%s:%d/swagger/index.html", conf.GetString("http.host"), conf.GetInt("http.port"))))

	if err := app.Run(context.Background()); err != nil {
		logger.Error("server exited with error", zap.Error(err))
		os.Exit(1)
	}
}
