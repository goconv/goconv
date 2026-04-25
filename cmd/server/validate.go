package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/goconv/goconv/pkg/log"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// validateConfig performs basic sanity checks on the configuration so we can
// fail fast with a clear error message rather than halfway through startup.
func validateConfig(cfg *viper.Viper, logger *log.Logger) error {
	var errs []string

	if host := cfg.GetString("http.host"); host == "" {
		errs = append(errs, "http.host must not be empty")
	}
	if port := cfg.GetInt("http.port"); port <= 0 || port > 65535 {
		errs = append(errs, fmt.Sprintf("http.port %d is out of range (1-65535)", port))
	}

	mode := strings.ToLower(cfg.GetString("runtime.mode"))
	switch mode {
	case "", "local", "docker":
	default:
		errs = append(errs, fmt.Sprintf("runtime.mode %q must be 'local' or 'docker'", mode))
	}

	if mode == "docker" {
		if img := cfg.GetString("runtime.docker.image"); img == "" {
			errs = append(errs, "runtime.docker.image must be set when runtime.mode=docker")
		}
		if bin := cfg.GetString("runtime.docker.bin"); bin == "" {
			errs = append(errs, "runtime.docker.bin must be set when runtime.mode=docker")
		}
	}

	if out := cfg.GetString("storage.output_dir"); out == "" {
		logger.Warn("storage.output_dir not set; falling back to ./storage/outputs")
	}

	if max := cfg.GetInt64("limits.max_file_size"); max <= 0 {
		errs = append(errs, "limits.max_file_size must be greater than zero")
	}

	if env := cfg.GetString("env"); env == "prod" {
		if token := strings.TrimSpace(cfg.GetString("auth.token")); token == "" {
			logger.Warn("auth.token is empty in prod; endpoints will be unauthenticated")
		}
	}

	if len(errs) > 0 {
		logger.Error("configuration validation failed",
			zap.Strings("errors", errs),
		)
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}
