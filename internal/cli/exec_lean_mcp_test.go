package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Twigpine/zero/internal/config"
)

func resolveMCPForLeanTest(t *testing.T, userConfig string) config.MCPConfig {
	t.Helper()
	options := config.ResolveOptions{}
	if userConfig != "" {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(userConfig), 0o600); err != nil {
			t.Fatal(err)
		}
		options.UserConfigPath = path
	}
	cfg, err := config.ResolveMCP(options)
	if err != nil {
		t.Fatalf("ResolveMCP: %v", err)
	}
	return cfg
}

// In lean mode a built-in default MCP server the user never configured is not
// started; anything the user wrote an entry for is kept.
func TestWithoutUnconfiguredDefaultMCPServers(t *testing.T) {
	untouched := resolveMCPForLeanTest(t, "")
	if _, ok := untouched.Servers["exa"]; !ok {
		t.Fatal("precondition: exa is a seeded default")
	}
	filtered := withoutUnconfiguredDefaultMCPServers(untouched)
	if _, ok := filtered.Servers["exa"]; ok {
		t.Fatal("an untouched exa default must not be started in lean mode")
	}
	if _, ok := untouched.Servers["exa"]; !ok {
		t.Fatal("the input config must not be modified")
	}

	enabled := resolveMCPForLeanTest(t, `{"mcp":{"servers":{"exa":{"disabled":false}}}}`)
	if _, ok := withoutUnconfiguredDefaultMCPServers(enabled).Servers["exa"]; !ok {
		t.Fatal("an exa entry the user wrote (zero mcp enable exa) must be kept")
	}

	custom := resolveMCPForLeanTest(t, `{"mcp":{"servers":{"internal":{"type":"http","url":"http://mcp.internal.example/mcp"}}}}`)
	kept := withoutUnconfiguredDefaultMCPServers(custom).Servers
	if _, ok := kept["internal"]; !ok {
		t.Fatal("a server the user configured must be kept")
	}
	if _, ok := kept["exa"]; ok {
		t.Fatal("exa must still be dropped next to a user-configured server")
	}
}
