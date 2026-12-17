//go:build !windows && !linux

package tools

import (
	"github.com/Twigpine/zero/internal/sandbox"
	"os/exec"
)

func executionSignal(cmd *exec.Cmd, plan sandbox.CommandPlan) (func() bool, func()) {
	return func() bool { return !plan.Wrapped }, func() {}
}
