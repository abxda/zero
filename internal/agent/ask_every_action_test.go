package agent

import (
	"testing"

	"github.com/Twigpine/zero/internal/sandbox"
)

// A host that keeps its own permission policy asks to see every action. The
// sandbox allowing one must then not silence the prompt, while a sandbox prompt
// has to survive, because it carries the block an approval lifts.
func TestAskEveryActionDropsOnlySandboxAllows(t *testing.T) {
	allow := &sandbox.Decision{Action: sandbox.ActionAllow}
	prompt := &sandbox.Decision{Action: sandbox.ActionPrompt}
	deny := &sandbox.Decision{Action: sandbox.ActionDeny}

	if got := permissionPromptDecision(Options{}, allow); got != allow {
		t.Fatal("without the option, an allow must pass through unchanged")
	}
	asking := Options{AskEveryAction: true}
	if got := permissionPromptDecision(asking, allow); got != nil {
		t.Fatal("with the option, an allow must be dropped so the tool's own permission asks")
	}
	if got := permissionPromptDecision(asking, prompt); got != prompt {
		t.Fatal("a sandbox prompt must be kept")
	}
	if got := permissionPromptDecision(asking, deny); got != deny {
		t.Fatal("a sandbox denial must be kept")
	}
}
