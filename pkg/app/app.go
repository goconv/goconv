package app

import (
	"context"
	"fmt"
	wlog "github.com/goconv/goconv/pkg/log"
	"github.com/goconv/goconv/pkg/server"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"
)

type App struct {
	name    string
	servers []server.Server
}

type Option func(a *App)

func NewApp(opts ...Option) *App {
	a := &App{}
	for _, opt := range opts {
		opt(a)
	}
	return a
}

func WithServer(servers ...server.Server) Option {
	return func(a *App) {
		a.servers = servers
	}
}

func WithName(name string) Option {
	return func(a *App) {
		a.name = name
	}
}

func (a *App) Run(ctx context.Context) error {
	logger := wlog.Default()
	var cancel context.CancelFunc
	ctx, cancel = context.WithCancel(ctx)
	defer cancel()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)

	for _, srv := range a.servers {
		go func(srv server.Server) {
			err := srv.Start(ctx)
			if err != nil {
				logger.Error("server start failed", zap.String("app", a.name), zap.String("server", fmt.Sprintf("%T", srv)), zap.Error(err))
			}
		}(srv)
	}

	select {
	case <-signals:
		logger.Info("received termination signal", zap.String("app", a.name))
	case <-ctx.Done():
		logger.Info("context canceled", zap.String("app", a.name))
	}

	// Gracefully stop the servers using a fresh context so that a cancelled
	// parent context (e.g. from ctx.Done above) does not prevent shutdown
	// hooks that rely on context from doing any work.
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer stopCancel()
	for _, srv := range a.servers {
		err := srv.Stop(stopCtx)
		if err != nil {
			logger.Error("server stop failed", zap.String("app", a.name), zap.String("server", fmt.Sprintf("%T", srv)), zap.Error(err))
		}
	}

	return nil
}
