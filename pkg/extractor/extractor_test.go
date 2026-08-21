package extractor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.uber.org/zap"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
)

func TestCheckFileExistence(t *testing.T) {
	patterns := []struct {
		description string
		path        string
		want        bool
		wantErr     bool
	}{
		{description: "should return true for existing file", path: "./extractor.go", want: true, wantErr: false},
		{description: "should return false for missing file", path: "./notexist", want: false, wantErr: false},
		{description: "should return error for malformed file", path: "./extractor.go/malformed_path", want: false, wantErr: true},
	}

	e := &ZIPExtractor{}

	for _, pattern := range patterns {
		t.Run(pattern.description, func(t *testing.T) {
			got, err := e.checkFileExistence(pattern.path)
			if got != pattern.want {
				t.Errorf("expected %v, but got %v", pattern.want, got)
			}
			if (err != nil) != pattern.wantErr {
				t.Errorf("expected %v, but got %v", pattern.wantErr, err)
			}
		})
	}
}

func TestExtract(t *testing.T) {
	sourceZip, err := os.ReadFile("./test.zip")
	if err != nil {
		t.Fatalf("failed to read test ZIP file: %s", err)
	}

	patterns := []struct {
		description                  string
		destination                  string
		deleteSourceFileWhenSuccess  bool
		behaviourOnConversionFailure BehaviourOnConversionFailure
		behaviourForConflict         BehaviourForConflict
		extensionWithCommands        map[string]string
		excludeExtensions            []string

		sourceFile   []byte
		wantFiles    map[string][]byte
		notWantFiles []string
		wantErr      bool
	}{
		{
			description: "extract",
			destination: "test",
			sourceFile:  sourceZip,
			wantErr:     false,
			wantFiles: map[string][]byte{
				"./test/file1":     {},
				"./test/file2.txt": []byte("original"),
			},
		},
		{
			description: "extract with destination template",
			destination: "{{.ArchiveName}}",
			sourceFile:  sourceZip,
			wantErr:     false,
			wantFiles: map[string][]byte{
				"./test/file1":     {},
				"./test/file2.txt": []byte("original"),
			},
		},
		{
			description:       "extract with exclude-extensions",
			destination:       "test",
			sourceFile:        sourceZip,
			excludeExtensions: []string{"txt"},
			wantErr:           false,
			wantFiles: map[string][]byte{
				"./test/file1": {},
			},
			notWantFiles: []string{"./test/file2.txt"},
		},
		{
			description: "extract with conversion",
			destination: "test",
			sourceFile:  sourceZip,
			extensionWithCommands: map[string]string{
				"txt:txtc": `echo converted`,
			},
			wantErr: false,
			wantFiles: map[string][]byte{
				"./test/file1":      {},
				"./test/file2.txtc": []byte("converted\n"),
			},
		},
		{
			description:                  "extract with conversion but keep original file due to conversion failure",
			destination:                  "test",
			sourceFile:                   sourceZip,
			behaviourOnConversionFailure: BehaviourOnConversionFailureExtractOriginal,
			extensionWithCommands: map[string]string{
				"txt:txtc": `false`,
			},
			wantErr: false,
			wantFiles: map[string][]byte{
				"./test/file1":     {},
				"./test/file2.txt": []byte("original"),
			},
		},
	}

	for _, p := range patterns {
		t.Run(p.description, func(t *testing.T) {
			tempDir := filepath.Join(os.TempDir(), uuid.NewString())
			err := os.MkdirAll(tempDir, os.ModePerm)
			if err != nil {
				t.Fatalf("failed to create tempdir: %s", err)
			}
			defer os.RemoveAll(tempDir)
			testZIPPath := filepath.Join(tempDir, "test.zip")
			err = os.WriteFile(testZIPPath, sourceZip, 0644)
			if err != nil {
				t.Fatalf("failed to write test ZIP file: %s", err)
			}

			l, _ := zap.NewDevelopment()
			e, err := NewZIPExtractor(
				filepath.Join(tempDir, p.destination),
				1,
				p.deleteSourceFileWhenSuccess,
				p.behaviourOnConversionFailure,
				p.behaviourForConflict,
				"",
				l,
				p.extensionWithCommands,
				p.excludeExtensions,
			)

			gotErr := e.Extract(context.Background(), testZIPPath)
			if (gotErr != nil) != p.wantErr {
				t.Errorf("expected %v, but got %v", p.wantErr, gotErr)
			}
			for path, wantFile := range p.wantFiles {
				absPath := filepath.Join(tempDir, filepath.FromSlash(strings.TrimPrefix(path, "./")))
				gotFile, err := os.ReadFile(absPath)
				if err != nil {
					t.Fatalf("failed to open the file to compare: %s", err)
				}
				if diff := cmp.Diff(gotFile, wantFile); diff != "" {
					t.Errorf("file mismatch. got: %s, want: %s", string(gotFile), string(wantFile))
				}
			}
			for _, path := range p.notWantFiles {
				absPath := filepath.Join(tempDir, filepath.FromSlash(strings.TrimPrefix(path, "./")))
				if _, err := os.Stat(absPath); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("expected %s not to exist, but it does (err: %v)", absPath, err)
				}
			}
		})
	}
}
