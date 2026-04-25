package service

import (
	"fmt"
	"os"
	"path/filepath"
)

// Profile manages isolated LibreOffice UserInstallation directories.
type Profile struct {
	Dir string
}

// NewProfile creates a temporary UserInstallation directory.
func NewProfile(tmpBase string) (*Profile, error) {
	if err := ensureTmpBaseExists(tmpBase); err != nil {
		return nil, fmt.Errorf("create profile dir: %w", err)
	}
	dir, err := os.MkdirTemp(tmpBase, "goconv-profile-")
	if err != nil {
		return nil, fmt.Errorf("create profile dir: %w", err)
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("create profile dir: %w", err)
	}
	return &Profile{Dir: dir}, nil
}

// Cleanup removes the profile directory.
func (p *Profile) Cleanup() {
	if p.Dir != "" {
		os.RemoveAll(p.Dir)
	}
}

// UserInstallationArg returns the soffice -env:UserInstallation=file:// argument.
func (p *Profile) UserInstallationArg() string {
	return "-env:UserInstallation=file://" + filepath.ToSlash(p.Dir)
}

// NewWorkDir creates a temporary working directory for conversion I/O.
func NewWorkDir(tmpBase string) (string, error) {
	if err := ensureTmpBaseExists(tmpBase); err != nil {
		return "", fmt.Errorf("create work dir: %w", err)
	}
	dir, err := os.MkdirTemp(tmpBase, "goconv-work-")
	if err != nil {
		return "", fmt.Errorf("create work dir: %w", err)
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("create work dir: %w", err)
	}
	return dir, nil
}

func ensureTmpBaseExists(tmpBase string) error {
	if tmpBase == "" {
		return nil
	}
	absBase, err := filepath.Abs(tmpBase)
	if err != nil {
		return err
	}
	return os.MkdirAll(absBase, 0o755)
}
