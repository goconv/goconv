package handler

import (
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	v1 "github.com/goconv/goconv/api/v1"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/spf13/viper"
)

const (
	defaultConvertOutputDir = "./storage/outputs"
	outputsRoutePrefix      = "/v1/outputs"
)

// newJobDir returns an absolute path under the configured storage.output_dir
// that is unique for this request. The caller (or service layer) is responsible
// for creating the directory.
func newJobDir(cfg *viper.Viper) (string, string, error) {
	absRoot, err := outputsRoot(cfg)
	if err != nil {
		return "", "", err
	}
	jobID := uuid.NewString()
	return filepath.Join(absRoot, jobID), jobID, nil
}

// outputsRoot returns the configured storage.output_dir resolved to an
// absolute path.
func outputsRoot(cfg *viper.Viper) (string, error) {
	root := cfg.GetString("storage.output_dir")
	if root == "" {
		root = defaultConvertOutputDir
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve output dir: %w", err)
	}
	return absRoot, nil
}

// publicBaseURL returns the externally visible base URL used when building
// download links. When http.public_url is configured it wins; otherwise we
// reconstruct the base URL from the incoming request (honouring common reverse
// proxy headers).
func publicBaseURL(c *gin.Context, cfg *viper.Viper) string {
	if cfg != nil {
		if cfgURL := strings.TrimSpace(cfg.GetString("http.public_url")); cfgURL != "" {
			return strings.TrimRight(cfgURL, "/")
		}
	}

	scheme := "http"
	if c.Request != nil && c.Request.TLS != nil {
		scheme = "https"
	}
	if c != nil {
		if forwarded := firstHeaderValue(c.GetHeader("X-Forwarded-Proto")); forwarded != "" {
			scheme = strings.ToLower(forwarded)
		}
	}

	host := ""
	if c != nil {
		if forwardedHost := firstHeaderValue(c.GetHeader("X-Forwarded-Host")); forwardedHost != "" {
			host = forwardedHost
		} else if c.Request != nil {
			host = c.Request.Host
		}
	}
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}

func firstHeaderValue(h string) string {
	if h == "" {
		return ""
	}
	if idx := strings.Index(h, ","); idx >= 0 {
		h = h[:idx]
	}
	return strings.TrimSpace(h)
}

// buildDownloadURL converts an absolute path under the outputs root into a
// public download URL served by /v1/outputs/{job}/{file}. It returns an empty
// string when the path does not live under the outputs root.
func buildDownloadURL(c *gin.Context, cfg *viper.Viper, absPath string) string {
	if absPath == "" {
		return ""
	}
	absRoot, err := outputsRoot(cfg)
	if err != nil {
		return ""
	}

	cleanTarget := filepath.Clean(absPath)
	prefix := absRoot + string(filepath.Separator)
	if !strings.HasPrefix(cleanTarget, prefix) {
		return ""
	}

	rel := strings.TrimPrefix(cleanTarget, prefix)
	parts := strings.SplitN(filepath.ToSlash(rel), "/", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return ""
	}
	job := parts[0]
	file := parts[1]

	base := publicBaseURL(c, cfg)
	path := outputsRoutePrefix + "/" + url.PathEscape(job) + "/" + url.PathEscape(file)
	if base == "" {
		return path
	}
	return base + path
}

// assetResponses converts internal assets (with local paths) into public
// asset responses (with download URLs).
func assetResponses(c *gin.Context, cfg *viper.Viper, assets []v1.Asset) []v1.AssetResponse {
	if len(assets) == 0 {
		return nil
	}
	out := make([]v1.AssetResponse, 0, len(assets))
	for _, a := range assets {
		out = append(out, v1.AssetResponse{
			Name:        a.Name,
			ContentType: a.ContentType,
			URL:         buildDownloadURL(c, cfg, a.Path),
		})
	}
	return out
}
