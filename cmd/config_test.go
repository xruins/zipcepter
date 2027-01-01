package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/xruins/zipcepter/pkg/extractor"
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

const testConvertCommands = `
convert_commands:
  to_jxl:
    ext: jxl
    command: cjxl - -
  to_webp:
    ext: .webp
    command: ["sh", "-c", "cwebp -o - -- -"]
    preserve_original_ext: true
  to_txt:
    ext: txt
    command: describe --name={{ .FileName }}  -
`

func TestApplyFileConfig_ConvertRules(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	writeConfigFile(t, dir, testConvertCommands+`
convert_rules:
  jpg: to_jxl
  jpeg: to_jxl
  .PNG: to_jxl
  gif: to_webp
  bmp: to_txt
`)
	if err := applyFileConfig(RootCmd); err != nil {
		t.Fatalf("applyFileConfig returned error: %v", err)
	}
	want := []extractor.ConvertRule{
		{FromExt: "png", ToExt: "jxl", Args: []string{"cjxl", "-", "-"}},
		{FromExt: "bmp", ToExt: "txt", Args: []string{"describe", "--name={{ .FileName }}", "-"}},
		{FromExt: "gif", ToExt: "webp", Args: []string{"sh", "-c", "cwebp -o - -- -"}, PreserveOriginalExt: true},
		{FromExt: "jpeg", ToExt: "jxl", Args: []string{"cjxl", "-", "-"}},
	}
	if diff := cmp.Diff(want, convertRules); diff != "" {
		t.Errorf("convertRules mismatch (-want +got):\n%s", diff)
	}
}

func TestLoadFileConfig_Invalid(t *testing.T) {
	for name, content := range map[string]string{
		"undefined command": "convert_rules: {jpg: nope}",
		"missing ext":       "convert_commands: {a: {command: cat}}\nconvert_rules: {jpg: a}",
		"missing command":   "convert_commands: {a: {ext: jxl}}\nconvert_rules: {jpg: a}",
		"jpg/jpeg conflict": testConvertCommands + "convert_rules: {jpg: to_jxl, jpeg: to_webp}",
		"unknown field":     "convert_rule: {jpg: a}",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("HOME", dir)
			writeConfigFile(t, dir, content)
			if _, _, err := loadFileConfig(); err == nil {
				t.Error("want error")
			}
		})
	}
}

func TestReadConfigFile_Precedence(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	configDir := filepath.Join(dir, ".config")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// .yml is used when it's the only one, and .yaml wins when both exist. Empty files are allowed.
	for _, name := range []string{"zipcepter.yml", "zipcepter.yaml"} {
		want := filepath.Join(configDir, name)
		if err := os.WriteFile(want, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		got, _, err := readConfigFile()
		if err != nil || got != want {
			t.Errorf("path = %q, err = %v, want %q", got, err, want)
		}
		if _, _, err := loadFileConfig(); err != nil {
			t.Errorf("loadFileConfig returned error for empty file: %v", err)
		}
	}
}
