package agent

import (
	_ "embed"
	"strings"

	"github.com/Twigpine/zero/internal/tools"
	"github.com/Twigpine/zero/internal/zeroruntime"
)

// Lean mode (Options.Lean, `zero exec --lean`) trades instruction prose for
// context: a short core prompt, a short confirmation policy, a small default
// tool set and compact schemas for the two shell tools. It changes only what the
// model is TOLD. Everything Zero ENFORCES — permission modes, the sandbox, the
// write_file overwrite guard, the interactive-command guard, the turn limit —
// runs in the tool and sandbox code and is untouched.

//go:embed system_prompt_lean.md
var leanCoreSystemPrompt string

//go:embed confirmation_policy_lean.md
var leanConfirmationPolicy string

// LeanDefaultTools is the tool set a lean run exposes when the caller passes no
// --enabled-tools of its own: read, write, edit, shell (plus its poll/interrupt
// companion) and image viewing. Listing, globbing and searching go through the
// shell. An explicit --enabled-tools or --mode tool filter always wins.
var LeanDefaultTools = []string{
	"read_file", "write_file", "edit_file",
	tools.ExecCommandToolName, tools.WriteStdinToolName, "view_image",
}

// LeanInteractiveTools is the lean tool set for a session with a person at the
// keyboard: the default set plus the two tools that reach that person. Without
// request_permissions a prompt-gated tool that is denied is a dead end, since the
// model has no way to ask for access; ask_user lets it ask a question instead of
// guessing.
var LeanInteractiveTools = append(append([]string{}, LeanDefaultTools...),
	tools.RequestPermissionsToolName, "ask_user")

// leanInteractiveNote tells the model how to get access in an interactive lean
// session. It is added only when request_permissions is visible.
const leanInteractiveNote = "## Permissions\n\n" +
	"The user approves file writes and commands. When a tool answers that permission is required, " +
	"call `request_permissions` once with the access the task needs and a one-line reason, then retry. " +
	"Do not ask in prose and do not hand the work back to the user."

// leanSandboxNote replaces the long "Sandbox Permission Requests" section. It is
// added only while the sandbox is enforcing, because the parameters it describes
// have no effect otherwise.
const leanSandboxNote = "## Sandbox\n\n" +
	"Shell commands run inside a sandbox. When a command needs more access, prefer " +
	"`sandbox_permissions: \"with_additional_permissions\"` with only the `additional_permissions` it needs. " +
	"Use `\"require_escalated\"` with a short `justification` only when the command must run outside the sandbox. " +
	"Omit these parameters otherwise."

// leanSessionContext is the one-line form of sessionRuntimeContext.
func leanSessionContext(options Options) string {
	provider := strings.TrimSpace(options.ProviderName)
	model := strings.TrimSpace(options.Model)
	switch {
	case provider == "" && model == "":
		return ""
	case provider == "":
		return "Active model: " + model
	case model == "":
		return "Active provider: " + provider
	}
	return "Active provider/model: " + provider + " / " + model
}

// leanToolVisible reports whether name survives the run's tool filters, so
// prompt sections that only make sense with a given tool can be dropped.
func leanToolVisible(options Options, name string) bool {
	return ToolAllowedByFilters(name, options.EnabledTools, options.DisabledTools)
}

// leanToolDefinition returns a compact advertised definition for the tools whose
// full schema is dominated by rarely used parameters. The tool still ACCEPTS
// every parameter of its full schema; this only shortens what is sent each turn.
// Tools without a compact form are returned unchanged.
func leanToolDefinition(def zeroruntime.ToolDefinition) zeroruntime.ToolDefinition {
	switch def.Name {
	case tools.ExecCommandToolName:
		def.Description = "Run a shell command (/bin/sh syntax) and return its output. A command still running after the wait returns a session id to poll with write_stdin."
		def.Parameters = map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []any{"cmd"},
			"properties": map[string]any{
				"cmd":           map[string]any{"type": "string", "description": "Shell command to execute."},
				"workdir":       map[string]any{"type": "string", "description": "Working directory. Defaults to the workspace."},
				"yield_time_ms": map[string]any{"type": "integer", "description": "How long to wait for output, 250-30000 ms. Default 10000."},
				"tty":           map[string]any{"type": "boolean", "description": "Allocate a PTY. Only for commands that prompt for input."},
				"sandbox_permissions": map[string]any{
					"type":        "string",
					"enum":        []any{"use_default", "with_additional_permissions", "require_escalated"},
					"description": "Omit unless the sandbox blocked access the command needs.",
				},
				"additional_permissions": map[string]any{
					"type":        "object",
					"description": "Only with sandbox_permissions \"with_additional_permissions\". Example: {\"network\": {\"enabled\": true}} or {\"file_system\": {\"read\": [\"/path\"], \"write\": [\"/path\"]}}.",
				},
				"justification": map[string]any{"type": "string", "description": "Only with \"require_escalated\": the approval question shown to the user."},
				"prefix_rule": map[string]any{
					"type":        "array",
					"items":       map[string]any{"type": "string"},
					"description": "Only with \"require_escalated\": narrow reusable approval prefix, for example [\"git\", \"pull\"].",
				},
			},
		}
	case tools.WriteStdinToolName:
		def.Description = "Poll or interrupt a command that exec_command left running."
		def.Parameters = map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"required":             []any{"session_id"},
			"properties": map[string]any{
				"session_id":    map[string]any{"type": "integer", "description": "Session id returned by exec_command. Never guess one."},
				"chars":         map[string]any{"type": "string", "description": "Empty to poll; \"\\u0003\" to interrupt."},
				"yield_time_ms": map[string]any{"type": "integer", "description": "How long to wait for output, in ms."},
			},
		}
	}
	return def
}

// toolDefinitionFor renders the definition advertised for tool in this run:
// the cached full definition, compacted when the run is lean.
func toolDefinitionFor(defCache map[string]zeroruntime.ToolDefinition, tool tools.Tool, options Options) zeroruntime.ToolDefinition {
	def := cachedRuntimeToolDefinition(defCache, tool)
	if options.Lean {
		return leanToolDefinition(def)
	}
	return def
}
