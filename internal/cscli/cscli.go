// Package cscli runs a fixed set of CrowdSec commands, never through a shell.
package cscli

import (
	"context"
	"errors"
	"os/exec"
	"regexp"
	"syscall"
	"time"
)

var typeRe = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,64}$`)

func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	return string(out), err
}

// Explain shows which parsers and scenarios match a single log line.
func Explain(ctx context.Context, line, logType string) (string, error) {
	if line == "" || len(line) > 16*1024 {
		return "", errors.New("log line must be 1 to 16384 bytes")
	}
	if !typeRe.MatchString(logType) {
		return "", errors.New("invalid log type")
	}
	return run(ctx, "cscli", "explain", "--log", line, "--type", logType, "-v", "--color", "no")
}

// Validate loads the whole configuration without starting the service.
func Validate(ctx context.Context) (string, error) {
	return run(ctx, "crowdsec", "-t")
}

// Reload sends SIGHUP to crowdsec, which is PID 1 in this image.
func Reload() error {
	return syscall.Kill(1, syscall.SIGHUP)
}
