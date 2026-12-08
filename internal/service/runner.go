package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/viper"
	"go.uber.org/zap"
)

type CommandSpec struct {
	Bin    string
	Args   []string
	Dir    string
	Env    []string
	Stdin  []byte
	Mounts []string
}

type CommandResult struct {
	Stdout   []byte
	Stderr   []byte
	Command  []string
	Dir      string
	Mode     string
	ExitCode int
	Duration time.Duration
}

type CommandRunner interface {
	Run(ctx context.Context, spec CommandSpec) (*CommandResult, error)
	Check(ctx context.Context, bin string) error
	Mode() string
}

type LocalCommandRunner struct {
	logger *zap.Logger
}

func NewLocalCommandRunner(logger ...*zap.Logger) *LocalCommandRunner {
	var l *zap.Logger
	if len(logger) > 0 {
		l = logger[0]
	}
	if l == nil {
		l = zap.NewNop()
	}
	return &LocalCommandRunner{logger: l}
}

func (r *LocalCommandRunner) Mode() string {
	return "local"
}

func (r *LocalCommandRunner) Run(ctx context.Context, spec CommandSpec) (*CommandResult, error) {
	command := append([]string{spec.Bin}, spec.Args...)
	cmd := exec.CommandContext(ctx, spec.Bin, spec.Args...)
	setLocalCommandCancellation(cmd)
	cmd.WaitDelay = 2 * time.Second
	if spec.Dir != "" {
		cmd.Dir = spec.Dir
	}
	if len(spec.Env) > 0 {
		cmd.Env = append(os.Environ(), spec.Env...)
	}
	if spec.Stdin != nil {
		cmd.Stdin = bytes.NewReader(spec.Stdin)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	err := cmd.Run()
	result := &CommandResult{
		Stdout:   stdout.Bytes(),
		Stderr:   stderr.Bytes(),
		Command:  command,
		Dir:      spec.Dir,
		Mode:     r.Mode(),
		ExitCode: commandExitCode(cmd, err),
		Duration: time.Since(start),
	}
	logCommandExecution(r.logger, spec, result, err)
	return result, err
}

func (r *LocalCommandRunner) Check(ctx context.Context, bin string) error {
	return checkLocalExecutable(bin)
}

type DockerCommandRunner struct {
	dockerBin string
	image     string
	extraArgs []string
	logger    *zap.Logger
}

func NewDockerCommandRunner(dockerBin, image string, extraArgs []string, logger *zap.Logger) *DockerCommandRunner {
	return &DockerCommandRunner{
		dockerBin: resolveToolBinary(dockerBin, "docker"),
		image:     resolveToolBinary(image, "goconv-tools:latest"),
		extraArgs: append([]string(nil), extraArgs...),
		logger:    logger,
	}
}

func (r *DockerCommandRunner) Mode() string {
	return "docker"
}

func (r *DockerCommandRunner) Run(ctx context.Context, spec CommandSpec) (*CommandResult, error) {
	if err := checkLocalExecutable(r.dockerBin); err != nil {
		return nil, fmt.Errorf("docker unavailable: %w", err)
	}

	args := []string{"run", "--rm"}
	if spec.Stdin != nil {
		args = append(args, "-i")
	}

	for _, mount := range collectMountDirs(append([]string{spec.Dir}, spec.Mounts...)...) {
		args = append(args, "-v", mount+":"+mount)
	}

	if spec.Dir != "" {
		absDir, err := filepath.Abs(spec.Dir)
		if err != nil {
			return nil, fmt.Errorf("resolve work dir: %w", err)
		}
		args = append(args, "-w", absDir)
	}

	for _, env := range spec.Env {
		args = append(args, "-e", env)
	}

	args = append(args, r.extraArgs...)
	args = append(args, r.image, spec.Bin)
	args = append(args, spec.Args...)

	cmd := exec.CommandContext(ctx, r.dockerBin, args...)
	if spec.Stdin != nil {
		cmd.Stdin = bytes.NewReader(spec.Stdin)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	start := time.Now()
	err := cmd.Run()
	result := &CommandResult{
		Stdout:   stdout.Bytes(),
		Stderr:   stderr.Bytes(),
		Command:  append([]string{r.dockerBin}, args...),
		Dir:      spec.Dir,
		Mode:     r.Mode(),
		ExitCode: commandExitCode(cmd, err),
		Duration: time.Since(start),
	}
	logCommandExecution(r.logger, spec, result, err)
	return result, err
}

func (r *DockerCommandRunner) Check(ctx context.Context, bin string) error {
	if err := checkLocalExecutable(r.dockerBin); err != nil {
		return fmt.Errorf("docker unavailable: %w", err)
	}
	if err := r.inspectImage(ctx); err != nil {
		return err
	}

	_, err := r.Run(ctx, CommandSpec{
		Bin: "sh",
		Args: []string{
			"-c",
			`if [ -x "$1" ]; then exit 0; fi; command -v "$1" >/dev/null 2>&1`,
			"sh",
			bin,
		},
	})
	if err != nil {
		return fmt.Errorf("%s not available in docker image %s: %w", bin, r.image, err)
	}
	return nil
}

func (r *DockerCommandRunner) inspectImage(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, r.dockerBin, "image", "inspect", r.image)
	var stderr bytes.Buffer
	cmd.Stdout = &bytes.Buffer{}
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("docker image %s unavailable: %s", r.image, msg)
	}
	return nil
}

func NewCommandRunner(cfg *viper.Viper, logger *zap.Logger) CommandRunner {
	switch strings.ToLower(strings.TrimSpace(cfg.GetString("runtime.mode"))) {
	case "", "local":
		return NewLocalCommandRunner(logger)
	case "docker":
		return NewDockerCommandRunner(
			cfg.GetString("runtime.docker.bin"),
			cfg.GetString("runtime.docker.image"),
			cfg.GetStringSlice("runtime.docker.extra_args"),
			logger,
		)
	default:
		if logger != nil {
			logger.Warn("unknown runtime mode, falling back to local", zap.String("mode", cfg.GetString("runtime.mode")))
		}
		return NewLocalCommandRunner(logger)
	}
}

func commandExitCode(cmd *exec.Cmd, err error) int {
	if cmd != nil && cmd.ProcessState != nil {
		return cmd.ProcessState.ExitCode()
	}
	var exitErr *exec.ExitError
	if err != nil && errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

func logCommandExecution(logger *zap.Logger, spec CommandSpec, result *CommandResult, err error) {
	if logger == nil {
		return
	}

	fields := []zap.Field{
		zap.String("mode", result.Mode),
		zap.String("command", formatCommand(result.Command)),
		zap.Strings("argv", result.Command),
		zap.String("dir", result.Dir),
		zap.Int("stdin_bytes", len(spec.Stdin)),
		zap.Int("exit_code", result.ExitCode),
		zap.Duration("duration", result.Duration),
	}
	fields = appendCommandOutputField(fields, "stdout", result.Stdout)
	fields = appendCommandOutputField(fields, "stderr", result.Stderr)
	if err != nil {
		fields = append(fields, zap.Error(err))
		logger.Warn("command exec", fields...)
		return
	}
	logger.Info("command exec", fields...)
}

func appendCommandOutputField(fields []zap.Field, key string, data []byte) []zap.Field {
	fields = append(fields, zap.Int(key+"_bytes", len(data)))
	if len(data) == 0 {
		return fields
	}
	if utf8.Valid(data) {
		return append(fields, zap.String(key, string(data)))
	}
	return append(fields,
		zap.String(key+"_encoding", "base64"),
		zap.String(key, base64.StdEncoding.EncodeToString(data)),
	)
}

func formatCommand(args []string) string {
	parts := make([]string, 0, len(args))
	for _, arg := range args {
		if arg == "" {
			parts = append(parts, `""`)
			continue
		}
		if strings.ContainsAny(arg, " \t\n\"'`$&|;<>()[]{}*?!#~\\") {
			parts = append(parts, strconv.Quote(arg))
			continue
		}
		parts = append(parts, arg)
	}
	return strings.Join(parts, " ")
}

func commandOutputSnippet(result *CommandResult) string {
	if result == nil {
		return ""
	}
	output := append([]byte(nil), result.Stderr...)
	if len(output) == 0 {
		output = append(output, result.Stdout...)
	} else if len(result.Stdout) > 0 {
		output = append(output, '\n')
		output = append(output, result.Stdout...)
	}

	snippet := strings.TrimSpace(string(output))
	if len(snippet) > 500 {
		snippet = snippet[:500]
	}
	return snippet
}

func checkLocalExecutable(bin string) error {
	bin = strings.TrimSpace(bin)
	if bin == "" {
		return fmt.Errorf("empty executable")
	}

	if filepath.IsAbs(bin) || strings.ContainsRune(bin, os.PathSeparator) {
		info, err := os.Stat(bin)
		if err != nil {
			return err
		}
		if info.IsDir() {
			return fmt.Errorf("%s is a directory", bin)
		}
		return nil
	}

	_, err := exec.LookPath(bin)
	return err
}

func collectMountDirs(paths ...string) []string {
	seen := make(map[string]struct{})
	var mounts []string

	for _, path := range paths {
		if strings.TrimSpace(path) == "" {
			continue
		}
		absPath, err := filepath.Abs(path)
		if err != nil {
			continue
		}
		info, err := os.Stat(absPath)
		if err == nil && !info.IsDir() {
			absPath = filepath.Dir(absPath)
		}
		if _, ok := seen[absPath]; ok {
			continue
		}
		seen[absPath] = struct{}{}
		mounts = append(mounts, absPath)
	}

	sort.Strings(mounts)
	return mounts
}
