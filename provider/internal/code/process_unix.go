//go:build !windows

package code

import (
	"os/exec"
	"syscall"
)

type processControl struct{ command *exec.Cmd }

func newProcessControl(command *exec.Cmd) (*processControl, error) {
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return &processControl{command: command}, nil
}

func (*processControl) started() error { return nil }
func (control *processControl) cancel() error {
	if control.command.Process == nil {
		return nil
	}
	return syscall.Kill(-control.command.Process.Pid, syscall.SIGKILL)
}
func (control *processControl) close() { _ = control.cancel() }
