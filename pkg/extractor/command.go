package extractor

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"text/template"
)

type Command struct {
	targetExtension, command, replacementExtension string
	// args holds the command and its arguments already split.
	// It takes precedence over command when it's not empty.
	args []string
	// preserveOriginalExtension appends replacementExtension instead of replacing
	// the original extension (a.jpg -> a.jpg.jxl).
	preserveOriginalExtension bool
}

// ConvertRule defines how to convert files which have a specific extension.
type ConvertRule struct {
	// FromExt is the extension of files to convert.
	// It's case-insensitive, and jpg and jpeg are treated as the same.
	FromExt string
	// ToExt is the extension of converted files.
	ToExt string
	// Args is the command and its arguments. Templates are applied to each element.
	Args []string
	// PreserveOriginalExt keeps the original extension (a.jpg -> a.jpg.jxl).
	PreserveOriginalExt bool
}

const (
	extensionSeparator = ":"
)

type commandMapTemplateArgs struct {
	FilePath            string
	BasePath            string
	ParentDirectoryPath string
	FileName            string
	BaseName            string
}

func toCommandMap(s map[string]string) (map[string]*Command, error) {
	ret := make(map[string]*Command, len(s))
	for ext, command := range s {
		split := strings.Split(ext, extensionSeparator)
		if len(split) != 2 {
			return nil, fmt.Errorf("extension must be form `before:after`. got: %s", ext)
		}
		afterExt := split[1]

		for _, beforeExt := range strings.Split(split[0], ",") {
			ret[beforeExt] = &Command{
				targetExtension:      beforeExt,
				command:              command,
				replacementExtension: afterExt,
			}
		}
	}
	return ret, nil
}

// NormalizeExtension lowercases the extension and unifies aliases such as jpg and jpeg.
func NormalizeExtension(ext string) string {
	ext = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	if ext == "jpg" {
		return "jpeg"
	}
	return ext
}

// toRuleMap converts rules into commands keyed by the normalized extension.
func toRuleMap(rules []ConvertRule) (map[string]*Command, error) {
	ret := make(map[string]*Command, len(rules))
	for _, r := range rules {
		if r.FromExt == "" || r.ToExt == "" || len(r.Args) == 0 {
			return nil, fmt.Errorf("convert rule requires extensions and a command. got: %+v", r)
		}
		c := &Command{
			targetExtension:           r.FromExt,
			replacementExtension:      r.ToExt,
			args:                      r.Args,
			preserveOriginalExtension: r.PreserveOriginalExt,
		}
		// detect malformed templates before extraction
		if _, err := c.buildArgs(&commandMapTemplateArgs{}); err != nil {
			return nil, fmt.Errorf("malformed command for %s: %w", r.FromExt, err)
		}
		ret[NormalizeExtension(r.FromExt)] = c
	}
	return ret, nil
}

// convertedPath returns the destination path of the converted file.
func (c *Command) convertedPath(path string) string {
	if !c.preserveOriginalExtension {
		path = strings.TrimSuffix(path, filepath.Ext(path))
	}
	return path + "." + c.replacementExtension
}

// buildArgs applies templates and returns the command and its arguments.
func (c *Command) buildArgs(args *commandMapTemplateArgs) ([]string, error) {
	if len(c.args) == 0 {
		cmd, err := applyCommandTemplate(c.command, args)
		if err != nil {
			return nil, err
		}
		return strings.Split(cmd, " "), nil
	}
	ret := make([]string, len(c.args))
	for i, a := range c.args {
		var err error
		if ret[i], err = applyCommandTemplate(a, args); err != nil {
			return nil, err
		}
	}
	return ret, nil
}

func applyCommandTemplate(s string, args *commandMapTemplateArgs) (string, error) {
	tmpl, err := template.New("command").Parse(s)
	if err != nil {
		return "", fmt.Errorf("failed to parse command template: %w", err)
	}
	buf := new(bytes.Buffer)
	if err := tmpl.Execute(buf, args); err != nil {
		return "", fmt.Errorf("failed to execute command template: %w", err)
	}
	return buf.String(), nil
}

func (c *Command) execute(_ context.Context, dest string, f *zip.File) (io.ReadCloser, func() error, error) {
	origReadCloser, err := f.Open()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open extracted file: %w", err)
	}

	joinedPath := filepath.Clean(filepath.Join(dest, f.Name))
	dirPath, fileName := filepath.Split(joinedPath)
	args := &commandMapTemplateArgs{
		FilePath:            joinedPath,
		ParentDirectoryPath: dirPath,
		FileName:            fileName,
		BaseName:            strings.TrimSuffix(fileName, filepath.Ext(fileName)),
	}

	// prepare command
	splitCmd, err := c.buildArgs(args)
	if err != nil {
		return nil, nil, err
	}
	command := exec.Command(splitCmd[0], splitCmd[1:]...)
	command.Stdin = origReadCloser
	rc, err := command.StdoutPipe()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create stdout pipe: %w", err)
	}

	err = command.Start()
	if err != nil {
		return nil, nil, fmt.Errorf("failed to start command: %s", err)
	}
	return rc, func() error {
		defer origReadCloser.Close()
		return command.Wait()
	}, nil
}
