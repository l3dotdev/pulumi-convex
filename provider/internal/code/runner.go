package code

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

const diagnosticLimit = 32 << 10
const captureLimit = 256 << 10

type ExecutionError struct {
	Started  bool
	Canceled bool
}

func (failure *ExecutionError) Error() string {
	if failure.Canceled {
		if failure.Started {
			return "code execution canceled after process start; remote result may be uncertain, no automatic retry"
		}
		return "code execution canceled before process start; no automatic retry"
	}
	if failure.Started {
		return "code execution failed after process start; remote result may be uncertain, no automatic retry"
	}
	return "code execution could not start; inspect the installed runtime and staged workspace"
}

type ProcessRunner struct{}

func NewProcessRunner() Runner { return &ProcessRunner{} }

func (*ProcessRunner) Run(ctx context.Context, command Command) (Result, error) {
	if err := ctx.Err(); err != nil {
		return Result{}, &ExecutionError{Canceled: true}
	}
	process := exec.CommandContext(ctx, command.Executable, command.Arguments...)
	process.Dir, process.Env = command.Directory, command.Environment
	if process.Env == nil {
		// Runtime probes must not inherit NODE_OPTIONS/preloads, management
		// credentials or ambient CI variables either.
		process.Env = probeEnvironment()
	}
	process.Stdin = strings.NewReader("")
	process.WaitDelay = 5 * time.Second
	stdout, stderr := new(boundedCapture), new(boundedCapture)
	process.Stdout, process.Stderr = stdout, stderr
	control, err := newProcessControl(process)
	if err != nil {
		return Result{}, &ExecutionError{}
	}
	defer control.close()
	process.Cancel = control.cancel
	if err := process.Start(); err != nil {
		return Result{}, &ExecutionError{Canceled: ctx.Err() != nil}
	}
	if err := control.started(); err != nil {
		_ = control.cancel()
		_ = process.Wait()
		return Result{}, &ExecutionError{Started: true, Canceled: ctx.Err() != nil}
	}
	waitErr := process.Wait()
	// A successful parent must not leave credential-bearing descendants.
	_ = control.cancel()
	result := Result{Stdout: stdout.safe(command.SecretValues), Stderr: stderr.safe(command.SecretValues)}
	if waitErr != nil {
		return result, &ExecutionError{Started: true, Canceled: ctx.Err() != nil}
	}
	return result, nil
}

func probeEnvironment() []string {
	result := []string{}
	for _, key := range []string{"PATH", "SystemRoot", "WINDIR", "SystemDrive", "COMSPEC", "PATHEXT", "LANG", "LC_ALL", "TZ"} {
		if value := os.Getenv(key); value != "" {
			result = append(result, key+"="+value)
		}
	}
	return result
}

type boundedCapture struct {
	mu        sync.Mutex
	bytes     bytes.Buffer
	truncated bool
}

func (capture *boundedCapture) Write(data []byte) (int, error) {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	length := len(data)
	remaining := captureLimit - capture.bytes.Len()
	if len(data) > remaining {
		capture.truncated = true
		data = data[:remaining]
	}
	_, _ = capture.bytes.Write(data)
	return length, nil
}

var ansiSequence = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")

func (capture *boundedCapture) safe(secrets []string) string {
	capture.mu.Lock()
	defer capture.mu.Unlock()
	text := ansiSequence.ReplaceAllString(capture.bytes.String(), "")
	text = strings.Map(func(char rune) rune {
		if unicode.IsControl(char) && char != '\n' && char != '\t' {
			return -1
		}
		return char
	}, strings.ToValidUTF8(text, "�"))
	variants := []string{}
	for _, secret := range secrets {
		if secret == "" {
			continue
		}
		variants = append(variants, secret, url.QueryEscape(secret), url.PathEscape(secret))
		if _, token, ok := strings.Cut(secret, "|"); ok && token != "" {
			variants = append(variants, token, url.QueryEscape(token), url.PathEscape(token))
		}
	}
	slices.SortFunc(variants, func(a, b string) int { return len(b) - len(a) })
	for _, secret := range variants {
		text = strings.ReplaceAll(text, secret, "[redacted]")
		if capture.truncated {
			// A bounded capture can end midway through a secret. Remove that
			// partial suffix before anything is logged or clipped for display.
			for length := min(len(secret)-1, len(text)); length > 0; length-- {
				if strings.HasSuffix(text, secret[:length]) {
					text = strings.TrimSuffix(text, secret[:length]) + "[redacted]"
					break
				}
			}
		}
	}
	if len(text) > diagnosticLimit {
		text = text[:diagnosticLimit]
		capture.truncated = true
	}
	if capture.truncated {
		text += "\n[output truncated]"
	}
	return text
}

func IsUncertainExecution(err error) bool {
	var failure *ExecutionError
	return errors.As(err, &failure) && failure.Started
}
