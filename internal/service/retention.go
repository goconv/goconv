package service

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// RetentionJanitor periodically removes conversion artifacts from the output
// directory whose modification time exceeds the configured TTL. It implements
// the pkg/server.Server contract so it can be wired into the app lifecycle.
//
// Configuration keys (all optional):
//
//	storage.output_dir                (default ./storage/outputs)
//	storage.retention.ttl             (time.Duration, default 24h, <=0 disables)
//	storage.retention.sweep_interval  (time.Duration, default 15m)
type RetentionJanitor struct {
	cfg      *viper.Viper
	logger   *zap.Logger
	ttl      time.Duration
	interval time.Duration
	root     string

	mu      sync.Mutex
	cancel  context.CancelFunc
	stopped chan struct{}
}

func NewRetentionJanitor(cfg *viper.Viper, logger *zap.Logger) *RetentionJanitor {
	// If the key is unset, apply the 24h default. If the key is explicitly set
	// (including to 0 or a negative value), honor the configured value so that
	// operators can disable the janitor via `<=0 disables`.
	var ttl time.Duration
	if cfg.IsSet("storage.retention.ttl") {
		ttl = cfg.GetDuration("storage.retention.ttl")
	} else {
		ttl = 24 * time.Hour
	}
	interval := cfg.GetDuration("storage.retention.sweep_interval")
	if interval <= 0 {
		interval = 15 * time.Minute
	}
	root := cfg.GetString("storage.output_dir")
	if root == "" {
		root = "./storage/outputs"
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = abs
	}

	return &RetentionJanitor{
		cfg:      cfg,
		logger:   logger,
		ttl:      ttl,
		interval: interval,
		root:     root,
	}
}

// Start launches the background sweep loop. Safe to call once; additional
// calls are no-ops.
func (j *RetentionJanitor) Start(_ context.Context) error {
	j.mu.Lock()
	defer j.mu.Unlock()

	if j.cancel != nil {
		return nil
	}
	if j.ttl <= 0 {
		j.logger.Info("retention janitor disabled (ttl <= 0)")
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	j.cancel = cancel
	j.stopped = make(chan struct{})
	go j.loop(ctx)
	return nil
}

// Stop signals the loop to exit and waits for it to finish.
func (j *RetentionJanitor) Stop(_ context.Context) error {
	j.mu.Lock()
	cancel := j.cancel
	stopped := j.stopped
	j.cancel = nil
	j.mu.Unlock()

	if cancel == nil {
		return nil
	}
	cancel()
	if stopped != nil {
		<-stopped
	}
	return nil
}

func (j *RetentionJanitor) loop(ctx context.Context) {
	defer close(j.stopped)

	j.logger.Info("retention janitor starting",
		zap.String("root", j.root),
		zap.Duration("ttl", j.ttl),
		zap.Duration("interval", j.interval),
	)
	j.sweep()
	ticker := time.NewTicker(j.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			j.sweep()
		}
	}
}

func (j *RetentionJanitor) sweep() {
	entries, err := os.ReadDir(j.root)
	if err != nil {
		if !os.IsNotExist(err) {
			j.logger.Warn("retention janitor read dir failed", zap.Error(err))
		}
		return
	}
	cutoff := time.Now().Add(-j.ttl)
	removed := 0
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().After(cutoff) {
			continue
		}
		target := filepath.Join(j.root, entry.Name())
		if err := os.RemoveAll(target); err != nil {
			j.logger.Warn("retention janitor remove failed",
				zap.String("path", target),
				zap.Error(err),
			)
			continue
		}
		removed++
	}
	if removed > 0 {
		j.logger.Info("retention janitor sweep",
			zap.Int("removed", removed),
			zap.Duration("ttl", j.ttl),
		)
	}
}
