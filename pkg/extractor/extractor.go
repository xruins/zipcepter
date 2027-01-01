package extractor

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"text/template"

	"golang.org/x/sync/errgroup"

	"go.uber.org/zap"
	"golang.org/x/sync/semaphore"
)

// ZIPExtractor is a struct to extract ZIP file.
type ZIPExtractor struct {
	destination                  string
	commands                     []*Command
	deleteSourceFileWhenSuccess  bool
	behaviourOnConversionFailure BehaviourOnConversionFailure
	behaviourForConflict         BehaviourForConflict
	concurrency                  int64
	encoding                     string
	logger                       *zap.Logger
	sem                          *semaphore.Weighted

	commandsMap      map[string]*Command
	rulesMap         map[string]*Command
	excludeExtension map[string]struct{}
}

// NewZIPExtractor returns an instance of ZIPExtractor.
// extensionWithCommands takes precedence over convertRules.
func NewZIPExtractor(
	destination string,
	concurrency int64,
	deleteSourceFileWhenSuccess bool,
	behaviourOnConversionFailure BehaviourOnConversionFailure,
	behaviourForConflict BehaviourForConflict,
	encoding string,
	logger *zap.Logger,
	extensionWithCommands map[string]string,
	convertRules []ConvertRule,
	excludeExtensions []string) (*ZIPExtractor, error) {
	m, err := toCommandMap(extensionWithCommands)
	if err != nil {
		return nil, fmt.Errorf("malformed extension with commands: %w", err)
	}
	rules, err := toRuleMap(convertRules)
	if err != nil {
		return nil, fmt.Errorf("malformed convert rules: %w", err)
	}

	excludeExtension := make(map[string]struct{}, len(excludeExtensions))
	for _, ext := range excludeExtensions {
		excludeExtension[strings.TrimPrefix(ext, ".")] = struct{}{}
	}

	return &ZIPExtractor{
		destination:                  destination,
		concurrency:                  concurrency,
		deleteSourceFileWhenSuccess:  deleteSourceFileWhenSuccess,
		behaviourOnConversionFailure: behaviourOnConversionFailure,
		behaviourForConflict:         behaviourForConflict,
		encoding:                     encoding,
		logger:                       logger,
		sem:                          semaphore.NewWeighted(concurrency),
		commandsMap:                  m,
		rulesMap:                     rules,
		excludeExtension:             excludeExtension,
	}, nil
}

// isExcludedExtension reports whether extension is configured to be excluded
// via the --exclude-extensions flag.
func (e *ZIPExtractor) isExcludedExtension(extension string) bool {
	_, ok := e.excludeExtension[extension]
	return ok
}

// destinationTemplateArgs is the template cah be applied to `destination` argument.
type destinationTemplateArgs struct {
	ArchiveName string
}

// getCommand receives extension of the file and returns corresponding command.
func (e *ZIPExtractor) getCommand(extension string) *Command {
	if v, ok := e.commandsMap[extension]; ok {
		return v
	}
	return e.rulesMap[NormalizeExtension(extension)]
}

// extractOriginalFile extracts the content of ZIP file as is.
func (e *ZIPExtractor) extractOriginalFile(destPath string, f *zip.File) error {
	exist, err := e.checkFileExistence(destPath)
	if errors.Is(err, syscall.ENOTDIR) {
		e.logger.Warn("skipping file: path component is not a directory", zap.String("file", f.Name))
		return nil
	}
	if err != nil {
		return err
	}
	if exist {
		switch e.behaviourForConflict {
		case BehaviourForConflictAbort:
			return fmt.Errorf("file %s exists already, aborting", destPath)
		case BehaviourForConflictIgnore:
			e.logger.Info("skipping existing file", zap.String("destination", destPath))
			return nil
		case BehaviourForConflictOverWrite:
			// through
		}
	}

	dest, err := os.Create(destPath)
	if err != nil {
		return fmt.Errorf("failed to open destination file: %w", err)
	}
	defer dest.Close()

	output, err := f.Open()
	if err != nil {
		return fmt.Errorf("failed to open extracted file: %w", err)
	}
	defer output.Close()

	_, err = io.Copy(dest, output)
	if err != nil {
		return fmt.Errorf("failed to copy extracted file: %s", err)
	}

	e.logger.Info("successfully extracted original file", zap.String("destination", destPath), zap.String("file", f.Name))
	return nil
}

func (e *ZIPExtractor) checkFileExistence(path string) (bool, error) {
	_, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if errors.Is(err, syscall.ENOTDIR) {
		return false, fmt.Errorf("path component is not a directory (possible race or zip conflict) %s: %w", path, err)
	}
	if err != nil {
		return false, fmt.Errorf("failed to check file existence: %s", err.Error())
	}
	return true, nil
}

// handleConversionFailure applies the configured BehaviourOnConversionFailure policy.
// dest is the open file at convertedPath; origPath is the pre-conversion destination.
// The caller must still close dest via defer — this method closes it early when needed.
func (e *ZIPExtractor) handleConversionFailure(dest *os.File, convertedPath, origPath string, f *zip.File) error {
	switch e.behaviourOnConversionFailure {
	case BehaviourOnConversionFailureDiscard:
		e.logger.Warn("extracted file is discarded", zap.String("file", f.Name))
		return nil
	case BehaviourOnConversionFailureExtractOriginal:
		e.logger.Warn("extraction failed, use original file instead", zap.String("file", f.Name))
		// Close and remove the partial converted file, then write the original.
		dest.Close()
		os.Remove(convertedPath)
		if err := e.extractOriginalFile(origPath, f); err != nil {
			return fmt.Errorf("failed to extract original file: %w", err)
		}
		return nil
	case BehaviourOnConversionFailureAbort:
		e.logger.Fatal("extraction failed, abort", zap.String("file", f.Name))
		return nil // unreachable; Fatal calls os.Exit
	default:
		return fmt.Errorf("unknown behaviour failure: %d", e.behaviourOnConversionFailure)
	}
}

// ensureDir creates dirPath as a directory. If a regular file occupies that
// path (e.g. left by a previous failed extraction), it is removed first.
func ensureDir(dirPath string) error {
	if info, err := os.Lstat(dirPath); err == nil && !info.IsDir() {
		if err := os.Remove(dirPath); err != nil {
			return fmt.Errorf("failed to remove file conflicting with directory %s: %w", dirPath, err)
		}
	}
	if err := os.MkdirAll(dirPath, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}
	return nil
}

func (e *ZIPExtractor) Extract(ctx context.Context, path string) error {
	r, zf, err := openZIPFile(path, e.logger)
	if err != nil {
		return fmt.Errorf("failed to open zip file: %w", err)
	}
	defer zf.Close()

	// Decode all filenames upfront so both phases see consistent names.
	encoding := e.encoding
	if encoding == "" {
		encoding, err = detectArchiveEncoding(r.File)
		if err != nil {
			return fmt.Errorf("failed to detect charset code of file names: %w", err)
		}
	}
	for _, f := range r.File {
		f.Name, err = decodeFileName(f.Name, f.NonUTF8, encoding)
		if err != nil {
			return fmt.Errorf("failed to convert charset code of file name: %w", err)
		}
		if f.Name == "" {
			return fmt.Errorf("file name is empty")
		}
	}

	// Evaluate the destination template once.
	destTmpl, err := template.New("destination").Parse(e.destination)
	if err != nil {
		return fmt.Errorf("failed to parse destination template: %w", err)
	}
	destBuf := new(bytes.Buffer)
	err = destTmpl.Execute(destBuf, &destinationTemplateArgs{
		ArchiveName: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
	})
	if err != nil {
		return fmt.Errorf("failed to execute destination template: %w", err)
	}
	destBase := destBuf.String()

	// Phase 1: create all directories sequentially in zip order.
	// Zip files conventionally list parent directories before their contents,
	// so this guarantees every parent exists before we descend into it.
	// Sequential execution eliminates races between concurrent goroutines.
	for _, f := range r.File {
		destPath := filepath.Join(destBase, f.Name)
		var dirPath string
		if f.FileInfo().IsDir() {
			dirPath = destPath
		} else {
			dirPath, _ = filepath.Split(destPath)
		}
		if dirPath == "" {
			continue
		}
		if err := ensureDir(dirPath); err != nil {
			return err
		}
	}

	// Phase 2: extract file entries concurrently (all directories already exist).
	var eg *errgroup.Group
	eg, ctx = errgroup.WithContext(ctx)
	eg.SetLimit(int(e.concurrency))
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		eg.Go(func() error {
			origDestPath := filepath.Join(destBase, f.Name)
			destPath := origDestPath

			extension := strings.TrimPrefix(filepath.Ext(f.Name), ".")
			if e.isExcludedExtension(extension) {
				e.logger.Info("skipping file: excluded by --exclude-extensions",
					zap.String("file", f.Name), zap.String("extension", extension))
				return nil
			}

			command := e.getCommand(extension)
			if command != nil {
				destPath = command.convertedPath(destPath)

				exist, err := e.checkFileExistence(destPath)
				if errors.Is(err, syscall.ENOTDIR) {
					e.logger.Warn("skipping file: path component is not a directory", zap.String("file", f.Name))
					return nil
				}
				if err != nil {
					return err
				}
				if exist {
					switch e.behaviourForConflict {
					case BehaviourForConflictAbort:
						return fmt.Errorf("file %s exists already, aborting", destPath)
					case BehaviourForConflictIgnore:
						e.logger.Info("skipping existing file", zap.String("destination", destPath))
						return nil
					case BehaviourForConflictOverWrite:
						// through
					}
				}

				e.logger.Info("creating file", zap.String("dest", destPath))
				dest, err := os.Create(destPath)
				if err != nil {
					return fmt.Errorf("failed to open destination file: %w", err)
				}
				defer dest.Close()

				output, waitFunc, err := command.execute(ctx, destBase, f)
				if err != nil {
					e.logger.Warn("failed to start conversion command", zap.Error(err), zap.String("file", f.Name))
					return e.handleConversionFailure(dest, destPath, origDestPath, f)
				}
				_, err = io.Copy(dest, output)
				if err != nil {
					return fmt.Errorf("failed to copy extracted file: %s", err)
				}

				if waitErr := waitFunc(); waitErr != nil {
					e.logger.Warn("conversion command exited with error", zap.Error(waitErr))
					return e.handleConversionFailure(dest, destPath, origDestPath, f)
				}
				return nil
			}

			// no conversion
			e.logger.Info("creating file", zap.String("dest", destPath))

			err = e.extractOriginalFile(destPath, f)
			if err != nil {
				return fmt.Errorf("failed to extract original file: %w", err)
			}
			e.logger.Info("successfully converted file", zap.String("archive", path), zap.String("destination", f.Name))
			return nil
		})
	}
	err = eg.Wait()
	if err != nil {
		return err
	}
	e.logger.Info("successfully extracted file", zap.String("file", path))
	if e.deleteSourceFileWhenSuccess {
		zf.Close()
		err := os.Remove(path)
		if err != nil {
			e.logger.Error("failed to remove source file", zap.String("file", path))
			return fmt.Errorf("failed to remove source file: %w", err)
		}
		e.logger.Info(fmt.Sprintf("removed source file %s", path))
	}
	return nil
}
