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

func TestWindowsPythonExcel(t *testing.T) {
	r := os.Getenv("ZERO_EXCEL_RUNTIME")
	if r == "" {
		t.Skip("set ZERO_EXCEL_RUNTIME to a compatible runtime with pandas, openpyxl and matplotlib")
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
	home := t.TempDir()
	outside := filepath.Join(t.TempDir(), "protected.txt")
	if err := os.WriteFile(outside, []byte("intact"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "probe.py"), []byte(`import os
import pathlib
import sys
import traceback

print(sys.version, sys.executable, flush=True)
assert os.urandom(64) != os.urandom(64)
assert pathlib.Path(sys.executable).samefile(os.environ["EXPECTED_PYTHON"])
p = pathlib.Path(os.environ["PROTECTED"])
assert p.read_text() == "intact"
scratch = pathlib.Path(os.environ["TEMP"])
assert scratch.parent == pathlib.Path.cwd()
assert scratch.name.startswith(".rx-temp-")
f = scratch / "scratch.txt"
f.write_text("test")
f.unlink()
try:
    pathlib.Path("probe.py").unlink()
except PermissionError:
    pass
else:
    raise AssertionError("unexpected permission to delete project files")
for action in (lambda: p.write_text("bad"), p.unlink, lambda: p.with_name("new.txt").touch()):
    try:
        action()
    except PermissionError:
        continue
    raise AssertionError("outside write succeeded")
print("outside write, delete and creation denied", flush=True)
os.environ["MPLCONFIGDIR"] = os.environ["TMP"]


def excel():
    import numpy as np
    import pandas as pd
    df = pd.DataFrame({"x": np.array([40, 2])})
    df.to_excel("test.xlsx", index=False, engine="openpyxl")
    assert pd.read_excel("test.xlsx").x.sum() == 42


def chart():
    import matplotlib
    matplotlib.use("Agg")
    import matplotlib.pyplot as plt
    plt.plot([1, 2], [3, 4])
    plt.savefig("test.png")
    assert os.stat("test.png").st_size > 100


failures = 0
for name, fn in [("excel", excel), ("chart", chart), ("ssl", lambda: __import__("ssl")),
                 ("sqlite", lambda: __import__("sqlite3"))]:
    try:
        fn()
        print(name, "ok", flush=True)
    except Exception:
        traceback.print_exc()
        failures += 1
sys.exit(failures)
`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"python -I -B -u probe.py"} {
		t.Run(command, func(t *testing.T) {
			args, err := BuildWindowsSandboxCommandArgs(WindowsSandboxCommandArgsOptions{
				SandboxHome: home, CommandCWD: root, WorkspaceRoots: []string{root},
				PermissionProfile: PermissionProfile{FileSystem: FileSystemPolicy{Kind: FileSystemRestricted, WriteRoots: []WritableRoot{{Root: root}}}, Network: NetworkPolicy{Mode: NetworkDeny}},
				Env:               []string{"EXPECTED_PYTHON=" + filepath.Join(r, "python", "python.exe"), "PROTECTED=" + outside, "PATH=" + os.Getenv("PATH"), "SystemRoot=" + os.Getenv("SystemRoot"), "ZERO_PROJECT_TEMP=1"}, SandboxLevel: WindowsSandboxLevelUnelevated, Command: []string{"cmd.exe", "/d", "/c", command}})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			out, err := exec.CommandContext(ctx, runner, args...).CombinedOutput()
			if err != nil {
				t.Errorf("%v: %s", err, out)
			} else {
				t.Log(string(out))
			}
		})
	}
	if b, err := os.ReadFile(outside); err != nil || string(b) != "intact" {
		t.Fatal("outside changed")
	}
}

func TestPrivateTempScope(t *testing.T) {
	root := t.TempDir()
	c := WindowsSandboxCommandConfig{WorkspaceRoots: []string{root}, Env: map[string]string{"tmp": "old"}}
	if _, sid, err := prepareCommandTemp(c); err != nil || sid != "" {
		t.Fatalf("read-only: %q %v", sid, err)
	}
	c.PermissionProfile.FileSystem.WriteRoots = []WritableRoot{{Root: root}}
	cleanup, sid, err := prepareCommandTemp(c)
	if err != nil {
		t.Fatal(err)
	}
	first := c.Env["TMP"]
	cleanup()
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("empty directory remains: %v", err)
	}
	next, sid2, err := prepareCommandTemp(c)
	if err != nil {
		t.Fatal(err)
	}
	defer next()
	if sid == sid2 || first == c.Env["TEMP"] || c.Env["tmp"] != "" {
		t.Fatal("temporary capability or path reused")
	}
	file := filepath.Join(c.Env["TMP"], "keep")
	if err := os.WriteFile(file, []byte("ok"), 0600); err != nil {
		t.Fatal(err)
	}
}
