package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewProfileAndCleanup(t *testing.T) {
	t.Parallel()

	profile, err := NewProfile(t.TempDir())
	if err != nil {
		t.Fatalf("NewProfile: %v", err)
	}

	if !strings.HasPrefix(profile.UserInstallationArg(), "-env:UserInstallation=file://") {
		t.Fatalf("unexpected user installation arg: %q", profile.UserInstallationArg())
	}
	if !filepath.IsAbs(profile.Dir) {
		t.Fatalf("profile dir should be absolute: %q", profile.Dir)
	}
	if _, err := os.Stat(profile.Dir); err != nil {
		t.Fatalf("profile dir should exist: %v", err)
	}

	profile.Cleanup()
	if _, err := os.Stat(profile.Dir); !os.IsNotExist(err) {
		t.Fatalf("profile dir should be removed, got: %v", err)
	}
}

func TestNewWorkDir(t *testing.T) {
	t.Parallel()

	dir, err := NewWorkDir(t.TempDir())
	if err != nil {
		t.Fatalf("NewWorkDir: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("work dir should exist: %v", err)
	}
	if !filepath.IsAbs(dir) {
		t.Fatalf("work dir should be absolute: %q", dir)
	}
}

func TestNewProfileAndWorkDirCreateMissingBase(t *testing.T) {
	t.Parallel()

	base := t.TempDir() + "/missing/subdir"

	profile, err := NewProfile(base)
	if err != nil {
		t.Fatalf("NewProfile with missing base: %v", err)
	}
	if _, err := os.Stat(profile.Dir); err != nil {
		t.Fatalf("profile dir should exist: %v", err)
	}
	profile.Cleanup()

	workDir, err := NewWorkDir(base)
	if err != nil {
		t.Fatalf("NewWorkDir with missing base: %v", err)
	}
	if _, err := os.Stat(workDir); err != nil {
		t.Fatalf("work dir should exist: %v", err)
	}
	if !filepath.IsAbs(workDir) {
		t.Fatalf("work dir should be absolute: %q", workDir)
	}
}
