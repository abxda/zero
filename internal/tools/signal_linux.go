package tools

import (
	"encoding/json"
	"os"
	"os/exec"
	"time"

	"github.com/Twigpine/zero/internal/sandbox"
)

// Ask bubblewrap for its child pid over a dedicated pipe, never stdout.
func executionSignal(cmd *exec.Cmd, plan sandbox.CommandPlan) (func() bool, func()) {
	if !plan.Wrapped {
		return func() bool { return true }, func() {}
	}
	unknown := func() bool { return false }
	if plan.Backend.Name != sandbox.BackendLinuxBwrap || len(cmd.ExtraFiles) > 0 {
		return unknown, func() {}
	}
	r, w, err := os.Pipe()
	if err != nil {
		return unknown, func() {}
	}
	cmd.ExtraFiles = []*os.File{w}
	cmd.Env = append(cmd.Environ(), "ZERO_BWRAP_INFO_FD=3")
	return func() bool {
		_ = w.Close()
		if r.SetReadDeadline(time.Now().Add(4*time.Second)) != nil {
			return false
		}
		var info struct {
			PID int `json:"child-pid"`
		}
		return json.NewDecoder(r).Decode(&info) == nil && info.PID > 0
	}, func() { r.Close(); w.Close() }
}
