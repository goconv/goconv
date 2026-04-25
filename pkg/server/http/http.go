package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/goconv/goconv/pkg/log"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const (
	defaultShutdownTimeout   = 15 * time.Second
	defaultReadHeaderTimeout = 10 * time.Second
	defaultReadTimeout       = 5 * time.Minute
	defaultWriteTimeout      = 10 * time.Minute
	defaultIdleTimeout       = 2 * time.Minute
)

type Server struct {
	*gin.Engine
	httpSrv           *http.Server
	host              string
	port              int
	shutdownTimeout   time.Duration
	readHeaderTimeout time.Duration
	readTimeout       time.Duration
	writeTimeout      time.Duration
	idleTimeout       time.Duration
	logger            *log.Logger
}

type Option func(s *Server)

func NewServer(engine *gin.Engine, logger *log.Logger, opts ...Option) *Server {
	s := &Server{
		Engine:            engine,
		logger:            logger,
		shutdownTimeout:   defaultShutdownTimeout,
		readHeaderTimeout: defaultReadHeaderTimeout,
		readTimeout:       defaultReadTimeout,
		writeTimeout:      defaultWriteTimeout,
		idleTimeout:       defaultIdleTimeout,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func WithServerHost(host string) Option {
	return func(s *Server) {
		s.host = host
	}
}

func WithServerPort(port int) Option {
	return func(s *Server) {
		s.port = port
	}
}

func WithShutdownTimeout(d time.Duration) Option {
	return func(s *Server) {
		if d > 0 {
			s.shutdownTimeout = d
		}
	}
}

// WithReadHeaderTimeout bounds how long the server will wait for request
// headers. A non-positive value leaves the default untouched.
func WithReadHeaderTimeout(d time.Duration) Option {
	return func(s *Server) {
		if d > 0 {
			s.readHeaderTimeout = d
		}
	}
}

// WithReadTimeout bounds how long the server will wait to read an entire
// request (including body). A non-positive value disables the timeout.
func WithReadTimeout(d time.Duration) Option {
	return func(s *Server) {
		s.readTimeout = d
	}
}

// WithWriteTimeout bounds how long the server will spend writing a response.
// A non-positive value disables the timeout.
func WithWriteTimeout(d time.Duration) Option {
	return func(s *Server) {
		s.writeTimeout = d
	}
}

// WithIdleTimeout bounds how long an idle keep-alive connection is kept open.
// A non-positive value disables the timeout.
func WithIdleTimeout(d time.Duration) Option {
	return func(s *Server) {
		s.idleTimeout = d
	}
}

func (s *Server) Start(ctx context.Context) error {
	s.httpSrv = &http.Server{
		Addr:              fmt.Sprintf("%s:%d", s.host, s.port),
		Handler:           s,
		ReadHeaderTimeout: s.readHeaderTimeout,
		ReadTimeout:       s.readTimeout,
		WriteTimeout:      s.writeTimeout,
		IdleTimeout:       s.idleTimeout,
	}

	// Honour caller-provided ctx: when it is cancelled before Stop is called
	// we trigger a graceful shutdown so the blocking ListenAndServe returns.
	// The watcher also exits once ListenAndServe returns so we don't leak a
	// goroutine when Start/Stop is driven entirely by the lifecycle manager.
	stopped := make(chan struct{})
	if ctx != nil {
		go func() {
			select {
			case <-ctx.Done():
				if s.httpSrv == nil {
					return
				}
				shutdownCtx, cancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
				defer cancel()
				_ = s.httpSrv.Shutdown(shutdownCtx)
			case <-stopped:
			}
		}()
	}

	err := s.httpSrv.ListenAndServe()
	close(stopped)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		s.logger.Error("http server listen failed", zap.Error(err))
		return err
	}

	return nil
}

func (s *Server) Stop(ctx context.Context) error {
	if s.httpSrv == nil {
		return nil
	}
	s.logger.Info("shutting down http server", zap.Duration("timeout", s.shutdownTimeout))

	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
	defer cancel()
	if err := s.httpSrv.Shutdown(shutdownCtx); err != nil {
		s.logger.Error("http server forced shutdown", zap.Error(err))
		return err
	}

	s.logger.Info("http server stopped")
	return nil
}
