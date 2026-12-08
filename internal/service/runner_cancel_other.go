//go:build !unix

package service

import "os/exec"

func setLocalCommandCancellation(cmd *exec.Cmd) {}
