package code

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunnerChildHelper(t *testing.T) {
	args := flag.Args()
	if len(args) == 0 {
		return
	}
	switch args[0] {
	case "emit":
		_, _ = fmt.Fprint(os.Stdout, "before prod:cloud|\x1b[31msecret-")
		_, _ = fmt.Fprint(os.Stdout, "sentinel\x1b[0m after\n")
		_, _ = fmt.Fprint(os.Stderr, "bare secret-sentinel\n")
	case "overflow":
		_, _ = fmt.Fprint(os.Stdout, strings.Repeat("x", diagnosticLimit-4)+"secret-sentinel"+strings.Repeat("x", captureLimit))
	case "fail":
		_, _ = fmt.Fprint(os.Stderr, "secret-sentinel")
		os.Exit(7)
	case "environment":
		_, _ = fmt.Fprint(os.Stdout, os.Getenv("NODE_OPTIONS")+os.Getenv("CONVEX_ACCESS_TOKEN"))
	case "tree":
		executable, err := os.Executable()
		if err != nil {
			os.Exit(8)
		}
		child := exec.CommandContext(context.Background(), executable, "-test.run=^TestRunnerChildHelper$", "--", "heartbeat", args[1])
		child.Env = probeEnvironment()
		if err := child.Start(); err != nil {
			os.Exit(8)
		}
		_ = child.Wait()
	case "heartbeat":
		for counter := 0; ; counter++ {
			if err := os.WriteFile(filepath.Join(args[1], "heartbeat"), []byte(fmt.Sprint(counter)), 0o600); err != nil {
				os.Exit(9)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	os.Exit(0)
}

func helperCommand(t *testing.T, mode string, additional ...string) Command {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"-test.run=^TestRunnerChildHelper$", "--", mode}
	args = append(args, additional...)
	return Command{Executable: executable, Arguments: args, Directory: t.TempDir(), SecretValues: []string{"prod:cloud|secret-sentinel"}}
}

func TestBoundedCaptureDropsControlBytesAndPartialSecretSuffix(t *testing.T) {
	t.Parallel()
	capture := &boundedCapture{truncated: true}
	if _, err := capture.Write([]byte("safe\x00\x01 prefix secret-")); err != nil {
		t.Fatal(err)
	}
	safe := capture.safe([]string{"", "prod:cloud|secret-sentinel"})
	if strings.Contains(safe, "secret-") || strings.ContainsAny(safe, "\x00\x01") ||
		!strings.Contains(safe, "[redacted]") || !strings.Contains(safe, "[output truncated]") {
		t.Fatal("bounded diagnostics exposed partial secret/control bytes")
	}
}

func TestRunnerBoundedRedactionAndSanitizedFailureWithoutRetry(t *testing.T) {
	runner := NewProcessRunner()
	for _, mode := range []string{"emit", "overflow", "fail"} {
		command := helperCommand(t, mode)
		result, err := runner.Run(t.Context(), command)
		if (err != nil) != (mode == "fail") {
			t.Fatalf("unexpected controlled process result: %v", err)
		}
		for _, text := range []string{result.Stdout, result.Stderr, fmt.Sprint(err), fmt.Sprintf("%v %#v", command, command)} {
			if strings.Contains(text, "secret-sentinel") || strings.Contains(text, "prod:cloud|") {
				t.Fatal("subprocess diagnostics/command formatting exposed full or bare credential")
			}
		}
		if len(result.Stdout) > diagnosticLimit+100 || len(result.Stderr) > diagnosticLimit+100 {
			t.Fatal("subprocess diagnostics unbounded")
		}
		if mode == "overflow" && !strings.Contains(result.Stdout, "[output truncated]") {
			t.Fatal("overflow did not visibly truncate")
		}
		if mode == "fail" && !IsUncertainExecution(err) {
			t.Fatal("started failed process claimed no remote work")
		}
	}
	t.Setenv("NODE_OPTIONS", "ambient-preload-secret")
	t.Setenv("CONVEX_ACCESS_TOKEN", "ambient-management-secret")
	result, err := runner.Run(t.Context(), helperCommand(t, "environment"))
	if err != nil || result.Stdout != "" {
		t.Fatal("runtime probe inherited preload/management authentication")
	}
	missing := helperCommand(t, "emit")
	missing.Executable = filepath.Join(t.TempDir(), "absent")
	if _, err := runner.Run(t.Context(), missing); err == nil || IsUncertainExecution(err) {
		t.Fatal("unstarted process classified as remote work")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := runner.Run(ctx, helperCommand(t, "emit")); err == nil || IsUncertainExecution(err) {
		t.Fatal("pre-canceled process executed or fabricated uncertainty")
	}
}

func TestRunnerCancellationTerminatesDescendantTree(t *testing.T) {
	runner := NewProcessRunner()
	directory := t.TempDir()
	command := helperCommand(t, "tree", directory)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	type completion struct {
		result Result
		err    error
	}
	done := make(chan completion, 1)
	go func() { result, err := runner.Run(ctx, command); done <- completion{result: result, err: err} }()
	ready := time.NewTimer(5 * time.Second)
	defer ready.Stop()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	found := false
	for !found {
		select {
		case <-ready.C:
			cancel()
			<-done
			t.Fatal("controlled descendant did not start")
		case <-ticker.C:
			_, err := os.ReadFile(filepath.Join(directory, "heartbeat"))
			found = err == nil
		case result := <-done:
			t.Fatalf("controlled process exited before cancellation: %v", result.err)
		}
	}
	cancel()
	select {
	case result := <-done:
		var failure *ExecutionError
		if !errors.As(result.err, &failure) || !failure.Started || !failure.Canceled {
			t.Fatal("canceled started process lost uncertain outcome")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("process-tree cancellation did not return within bound")
	}
	before, err := os.ReadFile(filepath.Join(directory, "heartbeat"))
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	after, err := os.ReadFile(filepath.Join(directory, "heartbeat"))
	if err != nil || string(after) != string(before) {
		t.Fatal("credential-bearing descendant survived cancellation")
	}
}
