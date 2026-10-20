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

	// apply template for command
	tmpl, err := template.New("command").Parse(c.command)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse command template: %w", err)
	}
	buf := new(bytes.Buffer)
	err = tmpl.Execute(buf, args)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to execute command template: %w", err)
	}
	cmd := buf.String()

	// prepare command
	splitCmd := strings.Split(cmd, " ")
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
