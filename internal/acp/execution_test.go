package acp

import (
	"github.com/Twigpine/zero/internal/agent"
	"testing"
)

func TestExecutionMetadata(t *testing.T) {
	const key = "github.com/Twigpine/zero/execution"
	call := toolCallStart(agent.ToolCall{Name: "exec_command", ID: "one"})
	if _, ok := call.Meta[key]; ok {
		t.Fatal("advertisement marked as started")
	}
	for _, level := range []string{"files", "files-network", "outside"} {
		result := toolCallResult(agent.ToolResult{Name: "exec_command", ToolCallID: "one", Meta: map[string]string{"execution_started": level, "secret": "hidden"}})
		if string(result.Meta[key]) != "\""+level+"\"" || len(result.Meta) != 2 {
			t.Fatal(result.Meta)
		}
	}
}
