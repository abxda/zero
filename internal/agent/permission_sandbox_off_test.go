package agent

import (
	"testing"

	"github.com/Twigpine/zero/internal/sandbox"
	"github.com/Twigpine/zero/internal/tools"
)

// With the sandbox switched off its "allow" must not be read as "no prompt
// needed": a prompt-gated tool still has to be put to the user.
func TestPermissionPromptDecisionIgnoresADisabledSandbox(t *testing.T) {
	allow := &sandbox.Decision{Action: sandbox.ActionAllow}
	tool := tools.NewScopedBashTool(t.TempDir(), nil)

	disabledPolicy := sandbox.DefaultPolicy()
	disabledPolicy.Mode = sandbox.ModeDisabled
	disabled := Options{Sandbox: sandbox.NewEngine(sandbox.EngineOptions{WorkspaceRoot: t.TempDir(), Policy: disabledPolicy})}
	if got := permissionPromptDecision(disabled, allow); got != nil {
		t.Fatalf("a disabled sandbox's decision must be dropped, got %+v", got)
	}
	if !shouldRequestPermission(tool, map[string]any{"command": "echo hi"}, false, permissionPromptDecision(disabled, allow)) {
		t.Fatal("with the sandbox off, a prompt tool without a grant must be put to the user")
	}
	if shouldRequestPermission(tool, map[string]any{"command": "echo hi"}, true, permissionPromptDecision(disabled, allow)) {
		t.Fatal("an already granted call must not prompt again")
	}

	enforcing := Options{Sandbox: sandbox.NewEngine(sandbox.EngineOptions{WorkspaceRoot: t.TempDir(), Policy: sandbox.DefaultPolicy()})}
	if got := permissionPromptDecision(enforcing, allow); got != allow {
		t.Fatal("an enforcing sandbox's decision must be passed through unchanged")
	}
	if got := permissionPromptDecision(Options{}, allow); got != allow {
		t.Fatal("without an engine the decision is passed through unchanged")
	}
}
