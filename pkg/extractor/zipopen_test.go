package extractor

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"testing"

	"go.uber.org/zap"
)

// buildZIP64 returns a ZIP64 archive, forced by having more than 0xffff entries.
func buildZIP64(t *testing.T) ([]byte, int) {
	t.Helper()
	const entries = 0x10000
	buf := new(bytes.Buffer)
	w := zip.NewWriter(buf)
	for i := range entries {
		if _, err := w.CreateHeader(&zip.FileHeader{Name: fmt.Sprintf("%d", i), Method: zip.Store}); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes(), entries
}

func TestNewZIPReaderBrokenDiskCount(t *testing.T) {
	data, entries := buildZIP64(t)
	loc := bytes.LastIndex(data, directory64LocSignature)
	if loc < 0 {
		t.Fatal("zip64 locator not found")
	}
	copy(data[loc+directory64LocDisksOff:], []byte{0, 0, 0, 0})
	r := bytes.NewReader(data)

	if _, err := zip.NewReader(r, int64(len(data))); !errors.Is(err, zip.ErrFormat) {
		t.Fatalf("expected archive/zip to reject the archive, got %v", err)
	}

	zr, err := newZIPReader(r, int64(len(data)), zap.NewNop())
	if err != nil {
		t.Fatalf("newZIPReader failed: %v", err)
	}
	if len(zr.File) != entries {
		t.Errorf("got %d entries, want %d", len(zr.File), entries)
	}
	if !bytes.Equal(data[loc+directory64LocDisksOff:loc+directory64LocLen], []byte{0, 0, 0, 0}) {
		t.Error("underlying data must not be modified")
	}
}

func TestNewZIPReaderInvalid(t *testing.T) {
	data := []byte("not a zip file")
	if _, err := newZIPReader(bytes.NewReader(data), int64(len(data)), zap.NewNop()); !errors.Is(err, zip.ErrFormat) {
		t.Errorf("expected ErrFormat, got %v", err)
	}
}
