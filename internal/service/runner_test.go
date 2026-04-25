package service

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/goconv/goconv/pkg/config"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestNewCommandRunnerDockerMode(t *testing.T) {
	t.Parallel()

	cfg := config.DefaultConfig()
	cfg.Set("runtime.mode", "docker")
	cfg.Set("runtime.docker.bin", "/bin/docker")
	cfg.Set("runtime.docker.image", "goconv-tools:test")

	runner := NewCommandRunner(cfg, zap.NewNop())
	if runner.Mode() != "docker" {
		t.Fatalf("runner mode = %q, want docker", runner.Mode())
	}
}

func TestDockerCommandRunnerRunAndCheck(t *testing.T) {
	tmpDir := t.TempDir()
	workDir := filepath.Join(tmpDir, "work")
	if err := os.MkdirAll(workDir, 0o755); err != nil {
		t.Fatalf("mkdir workdir: %v", err)
	}

	argsPath := filepath.Join(tmpDir, "args.txt")
	stdinPath := filepath.Join(tmpDir, "stdin.txt")
	dockerBin := writeExecutable(t, tmpDir, "docker", fmt.Sprintf(`#!/bin/sh
if [ "$1" = "image" ] && [ "$2" = "inspect" ]; then
  exit 0
fi
printf '%%s\n' "$@" > %q
cat > %q
printf 'docker-stdout'
printf 'docker-stderr' 1>&2
`, argsPath, stdinPath))

	runner := NewDockerCommandRunner(dockerBin, "goconv-tools:test", []string{"--network=none"}, zap.NewNop())
	result, err := runner.Run(context.Background(), CommandSpec{
		Bin:   "pdftohtml",
		Args:  []string{"input.pdf", "output.html"},
		Dir:   workDir,
		Env:   []string{"HELLO=WORLD"},
		Stdin: []byte("payload"),
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if string(result.Stdout) != "docker-stdout" || string(result.Stderr) != "docker-stderr" {
		t.Fatalf("unexpected runner result: %+v", result)
	}
	if result.Mode != "docker" {
		t.Fatalf("runner mode = %q, want docker", result.Mode)
	}
	if len(result.Command) == 0 || result.Command[0] != dockerBin {
		t.Fatalf("command = %#v, want docker command prefix", result.Command)
	}

	argsData, err := os.ReadFile(argsPath)
	if err != nil {
		t.Fatalf("read args: %v", err)
	}
	args := string(argsData)
	absWorkDir, _ := filepath.Abs(workDir)
	for _, fragment := range []string{
		"run",
		"--rm",
		"-i",
		"--network=none",
		"-e",
		"HELLO=WORLD",
		"-w",
		absWorkDir,
		"-v",
		absWorkDir + ":" + absWorkDir,
		"goconv-tools:test",
		"pdftohtml",
		"input.pdf",
		"output.html",
	} {
		if !strings.Contains(args, fragment) {
			t.Fatalf("docker args %q do not contain %q", args, fragment)
		}
	}

	stdinData, err := os.ReadFile(stdinPath)
	if err != nil {
		t.Fatalf("read stdin: %v", err)
	}
	if string(stdinData) != "payload" {
		t.Fatalf("stdin = %q, want payload", string(stdinData))
	}

	if err := runner.Check(context.Background(), "soffice"); err != nil {
		t.Fatalf("Check: %v", err)
	}
}

func TestLocalCommandRunnerLogsFullCommandAndResult(t *testing.T) {
	tmpDir := t.TempDir()
	bin := writeExecutable(t, tmpDir, "echoer", `#!/bin/sh
printf 'local-stdout'
printf 'local-stderr' 1>&2
`)

	core, logs := observer.New(zapcore.InfoLevel)
	runner := NewLocalCommandRunner(zap.New(core))

	result, err := runner.Run(context.Background(), CommandSpec{
		Bin:  bin,
		Args: []string{"hello", "two words"},
		Dir:  tmpDir,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if string(result.Stdout) != "local-stdout" || string(result.Stderr) != "local-stderr" {
		t.Fatalf("unexpected runner result: %+v", result)
	}

	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("log entries = %d, want 1", len(entries))
	}
	ctx := entries[0].ContextMap()
	if entries[0].Message != "command exec" {
		t.Fatalf("log message = %q, want command exec", entries[0].Message)
	}
	if ctx["mode"] != "local" {
		t.Fatalf("mode = %#v, want local", ctx["mode"])
	}
	command, _ := ctx["command"].(string)
	if !strings.Contains(command, bin) || !strings.Contains(command, `"two words"`) {
		t.Fatalf("command = %q, want full command with quoted arg", command)
	}
	if ctx["stdout"] != "local-stdout" {
		t.Fatalf("stdout = %#v, want local-stdout", ctx["stdout"])
	}
	if ctx["stderr"] != "local-stderr" {
		t.Fatalf("stderr = %#v, want local-stderr", ctx["stderr"])
	}
	if ctx["dir"] != tmpDir {
		t.Fatalf("dir = %#v, want %q", ctx["dir"], tmpDir)
	}
}
