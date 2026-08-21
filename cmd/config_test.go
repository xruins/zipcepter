package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func writeConfigFile(t *testing.T, dir, content string) {
	t.Helper()
	configDir := filepath.Join(dir, ".config")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("failed to create config dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "zipcepter.yaml"), []byte(content), 0o644); err != nil {
		t.Fatalf("failed to write config file: %v", err)
	}
}

func TestApplyFileConfig_UsesConfigWhenFlagNotSet(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	writeConfigFile(t, dir, `
destination: /from/config
on-failure: abort
conflict: overwrite
concurrency: 7
delete-on-success: true
encoding: Shift_JIS
exclude-extensions:
  - tmp
  - bak
map:
  heic: convert-heic
`)

	destination = ""
	extensionAndCommandMap = nil
	excludeExtensions = nil
	deleteSourceFileWhenSuccess = false
	concurrency = 4
	encoding = ""
	onFailure = "keep"
	conflict = "ignore"

	cmd := RootCmd
	cmd.ParseFlags([]string{})

	if err := applyFileConfig(cmd); err != nil {
		t.Fatalf("applyFileConfig returned error: %v", err)
	}

	if destination != "/from/config" {
		t.Errorf("destination = %q, want /from/config", destination)
	}
	if onFailure != "abort" {
		t.Errorf("onFailure = %q, want abort", onFailure)
	}
	if conflict != "overwrite" {
		t.Errorf("conflict = %q, want overwrite", conflict)
	}
	if concurrency != 7 {
		t.Errorf("concurrency = %d, want 7", concurrency)
	}
	if !deleteSourceFileWhenSuccess {
		t.Errorf("deleteSourceFileWhenSuccess = false, want true")
	}
	if encoding != "Shift_JIS" {
		t.Errorf("encoding = %q, want Shift_JIS", encoding)
	}
	if diff := cmp.Diff([]string{"tmp", "bak"}, excludeExtensions); diff != "" {
		t.Errorf("excludeExtensions mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(map[string]string{"heic": "convert-heic"}, extensionAndCommandMap); diff != "" {
		t.Errorf("extensionAndCommandMap mismatch (-want +got):\n%s", diff)
	}
}

func TestApplyFileConfig_CLIFlagTakesPrecedence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	writeConfigFile(t, dir, `
destination: /from/config
on-failure: abort
concurrency: 7
`)

	destination = ""
	onFailure = "keep"
	concurrency = 4
	extensionAndCommandMap = nil
	excludeExtensions = nil
	deleteSourceFileWhenSuccess = false
	encoding = ""
	conflict = "ignore"

	cmd := RootCmd
	if err := cmd.ParseFlags([]string{"--destination", "/from/cli", "--on-failure", "discard"}); err != nil {
		t.Fatalf("ParseFlags error: %v", err)
	}

	if err := applyFileConfig(cmd); err != nil {
		t.Fatalf("applyFileConfig returned error: %v", err)
	}

	if destination != "/from/cli" {
		t.Errorf("destination = %q, want /from/cli (CLI should take precedence)", destination)
	}
	if onFailure != "discard" {
		t.Errorf("onFailure = %q, want discard (CLI should take precedence)", onFailure)
	}
	if concurrency != 7 {
		t.Errorf("concurrency = %d, want 7 (config should fill unset flag)", concurrency)
	}
}

func TestApplyFileConfig_NoConfigFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	destination = "unchanged"
	cmd := RootCmd
	cmd.ParseFlags([]string{})

	if err := applyFileConfig(cmd); err != nil {
		t.Fatalf("applyFileConfig returned error for missing config file: %v", err)
	}
	if destination != "unchanged" {
		t.Errorf("destination = %q, want unchanged", destination)
	}
}
