//go:build windows

package code

import (
	"errors"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type processControl struct {
	mu       sync.Mutex
	command  *exec.Cmd
	job      windows.Handle
	assigned bool
}

func newProcessControl(command *exec.Cmd) (*processControl, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	// Start suspended so no application instruction/child can run before job
	// containment is established. Failed containment kills the suspended parent.
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_SUSPENDED}
	return &processControl{command: command, job: job}, nil
}

func (control *processControl) started() error {
	control.mu.Lock()
	defer control.mu.Unlock()
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(control.command.Process.Pid))
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(process) }()
	if err := windows.AssignProcessToJobObject(control.job, process); err != nil {
		return err
	}
	control.assigned = true
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return err
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	for err := windows.Thread32First(snapshot, &entry); err == nil; err = windows.Thread32Next(snapshot, &entry) {
		if entry.OwnerProcessID != uint32(control.command.Process.Pid) {
			continue
		}
		thread, err := windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		if err != nil {
			return err
		}
		_, resumeErr := windows.ResumeThread(thread)
		_ = windows.CloseHandle(thread)
		return resumeErr
	}
	return errors.New("cannot locate suspended code-execution thread")
}

func (control *processControl) cancel() error {
	control.mu.Lock()
	defer control.mu.Unlock()
	if control.job == 0 {
		return nil
	}
	if control.assigned {
		return windows.TerminateJobObject(control.job, 1)
	}
	if control.command.Process != nil {
		return control.command.Process.Kill()
	}
	return nil
}

func (control *processControl) close() {
	control.mu.Lock()
	defer control.mu.Unlock()
	if control.job != 0 {
		_ = windows.CloseHandle(control.job)
		control.job = 0
	}
}
