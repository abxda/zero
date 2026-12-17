//go:build windows

package sandbox

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPortableCommands(t *testing.T) {
	r := os.Getenv("ZERO_TEST_RUNTIME")
	if r == "" {
		t.Skip("set ZERO_TEST_RUNTIME to a portable runtime")
	}
	runner := realSmokeExecutable(t, "ZERO_WINDOWS_COMMAND_RUNNER_EXE", WindowsSandboxCommandRunnerName)
	root := t.TempDir()
	dirs := []string{}
	for _, sub := range []string{"python", "R/bin", "go/bin", "git/cmd", "w64devkit/bin"} {
		dirs = append(dirs, filepath.Join(r, sub))
	}
	t.Setenv("PATH", strings.Join(dirs, ";")+";"+os.Getenv("SystemRoot")+`\System32`)
	t.Setenv("TEMP", root)
	t.Setenv("TMP", root)
	for _, command := range []string{"echo hello", "python -c \"print(42)\"", "Rscript --vanilla -e print(42)", "go version", "git --version", "gcc --version"} {
		t.Run(command, func(t *testing.T) {
			args, err := BuildWindowsSandboxCommandArgs(WindowsSandboxCommandArgsOptions{
				SandboxHome: t.TempDir(), CommandCWD: root, WorkspaceRoots: []string{root},
				PermissionProfile: PermissionProfile{FileSystem: FileSystemPolicy{Kind: FileSystemRestricted, WriteRoots: []WritableRoot{{Root: root}}}, Network: NetworkPolicy{Mode: NetworkDeny}},
				Env:               []string{"PATH=" + os.Getenv("PATH"), "SystemRoot=" + os.Getenv("SystemRoot"), "TEMP=" + root, "TMP=" + root}, SandboxLevel: WindowsSandboxLevelUnelevated, Command: []string{"cmd.exe", "/d", "/c", command}})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, runner, args...).CombinedOutput()
			if err != nil {
				t.Errorf("%v: %s", err, out)
			} else {
				t.Log(string(out))
			}
		})
	}
}
