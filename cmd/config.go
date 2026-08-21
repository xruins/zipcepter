package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// fileConfig represents the structure of ~/.config/zipcepter.yaml.
// Values are pointers/nil-able so unset keys can be distinguished from
// explicitly-set zero values.
type fileConfig struct {
	Destination       *string           `yaml:"destination"`
	Map               map[string]string `yaml:"map"`
	ExcludeExtensions []string          `yaml:"exclude-extensions"`
	DeleteOnSuccess   *bool             `yaml:"delete-on-success"`
	Concurrency       *int64            `yaml:"concurrency"`
	Encoding          *string           `yaml:"encoding"`
	OnFailure         *string           `yaml:"on-failure"`
	Conflict          *string           `yaml:"conflict"`
}

// configFilePath returns the path to the user config file (~/.config/zipcepter.yaml).
func configFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to determine home directory: %w", err)
	}
	return filepath.Join(home, ".config", "zipcepter.yaml"), nil
}

// loadFileConfig reads and parses the user config file.
// If the file does not exist, it returns a zero-value fileConfig without error.
func loadFileConfig() (*fileConfig, error) {
	path, err := configFilePath()
	if err != nil {
		return nil, err
	}

	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &fileConfig{}, nil
		}
		return nil, fmt.Errorf("failed to read config file %s: %w", path, err)
	}

	var cfg fileConfig
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config file %s: %w", path, err)
	}
	return &cfg, nil
}

// applyFileConfig loads ~/.config/zipcepter.yaml and applies its values to
// flags that were not explicitly set on the command line. Command-line
// options always take precedence over the config file.
func applyFileConfig(cmd *cobra.Command) error {
	cfg, err := loadFileConfig()
	if err != nil {
		return err
	}

	flags := cmd.Flags()

	if cfg.Destination != nil && !flags.Changed("destination") {
		destination = *cfg.Destination
	}
	if cfg.Map != nil && !flags.Changed("map") {
		extensionAndCommandMap = cfg.Map
	}
	if cfg.ExcludeExtensions != nil && !flags.Changed("exclude-extensions") {
		excludeExtensions = cfg.ExcludeExtensions
	}
	if cfg.DeleteOnSuccess != nil && !flags.Changed("delete-on-success") {
		deleteSourceFileWhenSuccess = *cfg.DeleteOnSuccess
	}
	if cfg.Concurrency != nil && !flags.Changed("concurrency") {
		concurrency = *cfg.Concurrency
	}
	if cfg.Encoding != nil && !flags.Changed("encoding") {
		encoding = *cfg.Encoding
	}
	if cfg.OnFailure != nil && !flags.Changed("on-failure") {
		onFailure = *cfg.OnFailure
	}
	if cfg.Conflict != nil && !flags.Changed("conflict") {
		conflict = *cfg.Conflict
	}

	return nil
}
