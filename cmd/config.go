package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/xruins/zipcepter/pkg/extractor"
	"gopkg.in/yaml.v3"
)

// configFileNames are the names of the config file in order of precedence.
var configFileNames = []string{"zipcepter.yaml", "zipcepter.yml"}

// fileConfig represents the structure of ~/.config/zipcepter.yaml (or .yml).
// Values are pointers/nil-able so unset keys can be distinguished from
// explicitly-set zero values.
//
// Conversion rules can be written as follows:
//
//	convert_commands:
//	  to_jxl:
//	    ext: jxl
//	    command: cjxl - -
//	    preserve_original_ext: true # default: false (replace the extension)
//	convert_rules:
//	  jpg: to_jxl
//	  png: to_jxl
type fileConfig struct {
	Destination       *string           `yaml:"destination"`
	Map               map[string]string `yaml:"map"`
	ExcludeExtensions []string          `yaml:"exclude-extensions"`
	DeleteOnSuccess   *bool             `yaml:"delete-on-success"`
	Concurrency       *int64            `yaml:"concurrency"`
	Encoding          *string           `yaml:"encoding"`
	OnFailure         *string           `yaml:"on-failure"`
	Conflict          *string           `yaml:"conflict"`

	// ConvertCommands maps names of conversion commands to their definitions.
	ConvertCommands map[string]convertCommand `yaml:"convert_commands"`
	// ConvertRules maps source extensions to names of conversion commands.
	ConvertRules map[string]string `yaml:"convert_rules"`
}

type convertCommand struct {
	Ext                 string      `yaml:"ext"`
	Command             commandArgs `yaml:"command"`
	PreserveOriginalExt bool        `yaml:"preserve_original_ext"`
}

// commandArgs is a command and its arguments.
// It can be written as a whitespace-separated string or a list.
type commandArgs []string

// commandArgPattern matches an argument, keeping templates such as `{{ .FileName }}` unsplit.
var commandArgPattern = regexp.MustCompile(`(?:\{\{.*?\}\}|\S)+`)

func (a *commandArgs) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.SequenceNode {
		return node.Decode((*[]string)(a))
	}
	var s string
	if err := node.Decode(&s); err != nil {
		return err
	}
	*a = commandArgPattern.FindAllString(s, -1)
	return nil
}

// rules resolves convert_rules into conversion rules.
func (c *fileConfig) rules() ([]extractor.ConvertRule, error) {
	var rules []extractor.ConvertRule
	seen := make(map[string]string, len(c.ConvertRules))
	for _, key := range slices.Sorted(maps.Keys(c.ConvertRules)) {
		name := c.ConvertRules[key]
		from := cleanExt(key)
		if from == "" {
			return nil, errors.New("convert_rules: source extension is empty")
		}
		command, ok := c.ConvertCommands[name]
		if !ok {
			return nil, fmt.Errorf("convert_rules.%s: command %q is not defined in convert_commands", key, name)
		}
		to := cleanExt(command.Ext)
		if to == "" {
			return nil, fmt.Errorf("convert_commands.%s: ext is required", name)
		}
		if len(command.Command) == 0 || command.Command[0] == "" {
			return nil, fmt.Errorf("convert_commands.%s: command is required", name)
		}
		// Extensions such as jpg and jpeg are treated as the same, so they can't have different commands.
		normalized := extractor.NormalizeExtension(from)
		if prev, ok := seen[normalized]; ok {
			if c.ConvertRules[prev] != name {
				return nil, fmt.Errorf("convert_rules.%s: conflicts with %s, which is treated as the same extension", key, prev)
			}
			continue
		}
		seen[normalized] = key
		rules = append(rules, extractor.ConvertRule{
			FromExt:             from,
			ToExt:               to,
			Args:                command.Command,
			PreserveOriginalExt: command.PreserveOriginalExt,
		})
	}
	return rules, nil
}

func cleanExt(s string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "."))
}

// readConfigFile returns the path and the content of the first config file found in ~/.config.
// If no config file exists, it returns an empty path without error.
func readConfigFile() (string, []byte, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, fmt.Errorf("failed to determine home directory: %w", err)
	}
	for _, name := range configFileNames {
		path := filepath.Join(home, ".config", name)
		b, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", nil, fmt.Errorf("failed to read config file %s: %w", path, err)
		}
		return path, b, nil
	}
	return "", nil, nil
}

// loadFileConfig reads and parses the user config file, and resolves its conversion rules.
// If the file does not exist, it returns a zero-value fileConfig without error.
func loadFileConfig() (*fileConfig, []extractor.ConvertRule, error) {
	path, b, err := readConfigFile()
	if err != nil {
		return nil, nil, err
	}

	var cfg fileConfig
	dec := yaml.NewDecoder(bytes.NewReader(b))
	// reject unknown keys so that typos don't silently disable conversions
	dec.KnownFields(true)
	// io.EOF means the file is empty
	if err := dec.Decode(&cfg); err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, fmt.Errorf("failed to parse config file %s: %w", path, err)
	}
	rules, err := cfg.rules()
	if err != nil {
		return nil, nil, fmt.Errorf("invalid config file %s: %w", path, err)
	}
	return &cfg, rules, nil
}

// applyFileConfig loads the user config file and applies its values to
// flags that were not explicitly set on the command line. Command-line
// options always take precedence over the config file.
func applyFileConfig(cmd *cobra.Command) error {
	cfg, rules, err := loadFileConfig()
	if err != nil {
		return err
	}
	convertRules = rules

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
