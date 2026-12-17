package tools

import (
	"github.com/Twigpine/zero/internal/sandbox"
	"golang.org/x/sys/windows"
	"os/exec"
	"strconv"
	"syscall"
)

// The runner signals a private event only after CreateProcessAsUser succeeds.
// The command itself never inherits this handle.
func executionSignal(cmd *exec.Cmd, plan sandbox.CommandPlan) (func() bool, func()) {
	if !plan.Wrapped {
		return func() bool { return true }, func() {}
	}
	if plan.Backend.Name != sandbox.BackendWindowsRestrictedToken {
		return func() bool { return false }, func() {}
	}
	h, err := windows.CreateEvent(&windows.SecurityAttributes{InheritHandle: 1}, 1, 0, nil)
	if err != nil {
		return func() bool { return false }, func() {}
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.AdditionalInheritedHandles = append(cmd.SysProcAttr.AdditionalInheritedHandles, syscall.Handle(h))
	cmd.Env = append(cmd.Environ(), "ZERO_STARTED_EVENT="+strconv.FormatUint(uint64(h), 10))
	return func() bool {
		handles := []windows.Handle{h}
		if proc, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(cmd.Process.Pid)); err == nil {
			defer windows.CloseHandle(proc)
			handles = append(handles, proc)
		}
		status, err := windows.WaitForMultipleObjects(handles, false, 4000)
		return err == nil && status == windows.WAIT_OBJECT_0
	}, func() { windows.CloseHandle(h) }
}
