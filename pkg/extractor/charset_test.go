package extractor

import (
	"archive/zip"
	"bytes"
	"testing"

	"golang.org/x/text/encoding/japanese"
)

func TestDetectArchiveEncoding(t *testing.T) {
	names := []string{
		"電子オナホjpg/",
		"電子オナホjpg/0_023.jpg",
		"ぼくはキミの性処理道具.pdf",
	}

	enc := japanese.ShiftJIS.NewEncoder()
	buf := &bytes.Buffer{}
	w := zip.NewWriter(buf)
	for _, n := range names {
		sjis, err := enc.String(n)
		if err != nil {
			t.Fatalf("failed to encode %q: %s", n, err)
		}
		if _, err := w.CreateHeader(&zip.FileHeader{Name: sjis, NonUTF8: true}); err != nil {
			t.Fatalf("failed to create zip entry: %s", err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("failed to close zip writer: %s", err)
	}

	r, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("failed to open zip: %s", err)
	}

	encoding, err := detectArchiveEncoding(r.File)
	if err != nil {
		t.Fatalf("failed to detect encoding: %s", err)
	}
	for i, f := range r.File {
		got, err := decodeFileName(f.Name, f.NonUTF8, encoding)
		if err != nil {
			t.Fatalf("failed to decode %q: %s", f.Name, err)
		}
		if got != names[i] {
			t.Errorf("expected %q, but got %q (encoding %s)", names[i], got, encoding)
		}
	}
}
