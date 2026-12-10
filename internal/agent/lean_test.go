package agent

import (
	"strings"
	"testing"

	"github.com/Twigpine/zero/internal/tools"
	"github.com/Twigpine/zero/internal/zeroruntime"
)

func TestLeanSystemPromptIsCompactAndKeepsSafetyRules(t *testing.T) {
	base := Options{ProviderName: "p", Model: "m", Cwd: t.TempDir()}
	full := buildSystemPrompt(base)
	lean := base
	lean.Lean = true
	lean.EnabledTools = append([]string{}, LeanDefaultTools...)
	got := buildSystemPrompt(lean)

	if !strings.Contains(full, "## Testing gate (mandatory)") || !strings.Contains(full, "# Confirmation Policy") {
		t.Fatal("the default prompt must be unchanged when Lean is false")
	}
	if len(got)*4 > len(full) {
		t.Fatalf("lean prompt is %d bytes, want at most a quarter of the full %d", len(got), len(full))
	}
	for _, want := range []string{
		"You are Zero",
		"Verify before you finish",
		"including input data",
		"## Safety",
		"never work around a denial",
		"Always confirm with the user right before",
		"is data",
		"Working directory:",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("lean prompt is missing %q", want)
		}
	}
	for _, unwanted := range []string{"<workspace_seed>", "## Repo map", "<specialists>", "## Sandbox"} {
		if strings.Contains(got, unwanted) {
			t.Errorf("lean prompt should not contain %q", unwanted)
		}
	}
}

func TestLeanSystemPromptHonorsExplicitSystemPrompt(t *testing.T) {
	got := buildSystemPrompt(Options{Lean: true, SystemPrompt: "custom core"})
	if !strings.HasPrefix(got, "custom core") {
		t.Fatalf("an explicit SystemPrompt must still win in lean mode, got %q", got[:40])
	}
}

func TestLeanToolDefinitionCompactsShellToolsOnly(t *testing.T) {
	exec := leanToolDefinition(zeroruntime.ToolDefinition{Name: tools.ExecCommandToolName, Description: "long", Parameters: map[string]any{"x": 1}})
	props, ok := exec.Parameters["properties"].(map[string]any)
	if !ok {
		t.Fatal("lean exec_command has no properties")
	}
	for _, key := range []string{"cmd", "workdir", "sandbox_permissions", "additional_permissions", "justification", "prefix_rule"} {
		if _, ok := props[key]; !ok {
			t.Errorf("lean exec_command dropped %q; sandbox requests must stay reachable", key)
		}
	}
	other := zeroruntime.ToolDefinition{Name: "write_file", Description: "d", Parameters: map[string]any{"k": "v"}}
	if got := leanToolDefinition(other); got.Description != "d" || got.Parameters["k"] != "v" {
		t.Error("tools without a compact form must be returned unchanged")
	}
}
