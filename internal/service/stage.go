package service

import (
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// defaultContentType returns an RFC 2046 content type for the given extension,
// falling back to application/octet-stream when the extension is unknown.
func defaultContentType(ext string) string {
	ext = strings.TrimPrefix(strings.ToLower(ext), ".")
	if ext == "" {
		return "application/octet-stream"
	}
	if ct := mime.TypeByExtension("." + ext); ct != "" {
		return ct
	}
	switch ext {
	case "md":
		return "text/markdown; charset=utf-8"
	case "xhtml":
		return "application/xhtml+xml; charset=utf-8"
	case "tsv":
		return "text/tab-separated-values; charset=utf-8"
	case "epub":
		return "application/epub+zip"
	}
	return "application/octet-stream"
}

// ensureDir creates dir with standard permissions if it does not exist.
func ensureDir(dir string) error {
	if dir == "" {
		return fmt.Errorf("empty directory")
	}
	return os.MkdirAll(dir, 0o755)
}

// promoteFile moves srcPath into dstDir using the provided dstName, falling
// back to a byte-copy when os.Rename cannot cross filesystems. The resulting
// file path is returned. If dstName is empty, the source basename is used.
func promoteFile(srcPath, dstDir, dstName string) (string, error) {
	if err := ensureDir(dstDir); err != nil {
		return "", err
	}
	if dstName == "" {
		dstName = filepath.Base(srcPath)
	}
	dstName = sanitizeOutputName(dstName)
	dstPath, err := uniquePath(filepath.Join(dstDir, dstName))
	if err != nil {
		return "", err
	}

	if err := os.Rename(srcPath, dstPath); err == nil {
		return dstPath, nil
	}
	if err := copyFile(srcPath, dstPath); err != nil {
		return "", err
	}
	_ = os.Remove(srcPath)
	return dstPath, nil
}

// writeBytes writes data into dstDir/dstName, returning the final path.
func writeBytes(dstDir, dstName string, data []byte) (string, error) {
	if err := ensureDir(dstDir); err != nil {
		return "", err
	}
	dstName = sanitizeOutputName(dstName)
	dstPath, err := uniquePath(filepath.Join(dstDir, dstName))
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(dstPath, data, 0o644); err != nil {
		return "", err
	}
	return dstPath, nil
}

func copyFile(srcPath, dstPath string) error {
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dstPath)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dstPath)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(dstPath)
		return err
	}
	return nil
}

// uniquePath atomically reserves a filesystem path under the same directory
// as p, appending a numeric suffix when the target already exists so that
// simultaneous exporters do not overwrite one another. The returned path is
// created as an empty placeholder; callers immediately overwrite it (via
// os.Rename or os.WriteFile) which closes the TOCTOU window present in a
// plain stat-based check. An error is returned only when the parent directory
// is inaccessible or when MaxUniquePathAttempts candidates are all taken.
func uniquePath(p string) (string, error) {
	const flags = os.O_CREATE | os.O_EXCL | os.O_WRONLY
	const attempts = 1000
	ext := filepath.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	tryOpen := func(name string) (string, bool, error) {
		f, err := os.OpenFile(name, flags, 0o644)
		if err == nil {
			_ = f.Close()
			return name, true, nil
		}
		if os.IsExist(err) {
			return "", false, nil
		}
		return "", false, err
	}
	if name, ok, err := tryOpen(p); err != nil {
		return "", err
	} else if ok {
		return name, nil
	}
	for i := 1; i < attempts; i++ {
		candidate := fmt.Sprintf("%s-%d%s", stem, i, ext)
		if name, ok, err := tryOpen(candidate); err != nil {
			return "", err
		} else if ok {
			return name, nil
		}
	}
	return "", fmt.Errorf("uniquePath: exhausted candidates for %s", p)
}

// sanitizeOutputName strips path separators and a small set of filesystem-hostile
// characters while preserving Unicode letters, digits, and common separators.
// It deliberately keeps CJK and other scripts intact.
func sanitizeOutputName(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." || name == ".." {
		return "output"
	}
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|', 0:
			b.WriteRune('_')
		default:
			if unicode.IsControl(r) {
				b.WriteRune('_')
			} else {
				b.WriteRune(r)
			}
		}
	}
	out := strings.Trim(b.String(), " .")
	if out == "" {
		return "output"
	}
	return out
}

// stemOf returns the filename stem without extension.
func stemOf(name string) string {
	base := filepath.Base(name)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	stem = sanitizeOutputName(stem)
	if stem == "" {
		return "output"
	}
	return stem
}

// outputFileName builds a final filename from an input name and a target format.
func outputFileName(inputName, targetExt string) string {
	stem := stemOf(inputName)
	targetExt = strings.TrimPrefix(strings.ToLower(targetExt), ".")
	if targetExt == "" {
		return stem
	}
	return stem + "." + targetExt
}

// mustRemoveAll deletes dir, swallowing errors (best-effort cleanup).
func mustRemoveAll(dir string) {
	if dir != "" {
		_ = os.RemoveAll(dir)
	}
}
