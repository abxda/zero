package config

import (
	"path/filepath"
	"testing"
)

func TestUserConfigDirHonoursZeroConfigHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZERO_CONFIG_HOME", dir)
	got, err := UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if got != dir {
		t.Fatalf("UserConfigDir() = %q, want %q", got, dir)
	}
	path, err := DefaultUserConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "zero", "config.json"); path != want {
		t.Fatalf("DefaultUserConfigPath() = %q, want %q", path, want)
	}
}
