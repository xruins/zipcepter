package extractor

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"

	"go.uber.org/zap"
)

const (
	directoryEndLen        = 22
	directory64LocLen      = 20
	maxCommentLen          = 0xffff
	directory64LocDisksOff = 16 // offset of "total number of disks" within the zip64 locator
)

var (
	directoryEndSignature   = []byte("PK\x05\x06")
	directory64LocSignature = []byte("PK\x06\x07")
)

// patchedReaderAt is an io.ReaderAt which overlays patch at offset over the underlying reader.
type patchedReaderAt struct {
	r      io.ReaderAt
	offset int64
	patch  []byte
}

func (p *patchedReaderAt) ReadAt(b []byte, off int64) (int, error) {
	n, err := p.r.ReadAt(b, off)
	start := max(off, p.offset)
	end := min(off+int64(n), p.offset+int64(len(p.patch)))
	if start < end {
		copy(b[start-off:end-off], p.patch[start-p.offset:end-p.offset])
	}
	return n, err
}

// findBrokenDiskCount returns the offset of the "total number of disks" field of the zip64
// end of central directory locator when it is set to 0, which violates the spec (it must be 1)
// but is written by some archivers. It returns -1 if no such field is found.
func findBrokenDiskCount(r io.ReaderAt, size int64) (int64, error) {
	tailLen := min(size, int64(directoryEndLen+maxCommentLen+directory64LocLen))
	tail := make([]byte, tailLen)
	if _, err := r.ReadAt(tail, size-tailLen); err != nil && !errors.Is(err, io.EOF) {
		return -1, err
	}
	eocd := bytes.LastIndex(tail, directoryEndSignature)
	loc := eocd - directory64LocLen
	if eocd < 0 || loc < 0 || !bytes.Equal(tail[loc:loc+4], directory64LocSignature) {
		return -1, nil
	}
	field := tail[loc+directory64LocDisksOff : loc+directory64LocLen]
	if !bytes.Equal(field, []byte{0, 0, 0, 0}) {
		return -1, nil
	}
	return size - tailLen + int64(loc+directory64LocDisksOff), nil
}

// newZIPReader opens the ZIP archive in r. When the archive is rejected because its zip64
// locator declares 0 disks, it retries with the field patched to 1.
func newZIPReader(r io.ReaderAt, size int64, logger *zap.Logger) (*zip.Reader, error) {
	zr, err := zip.NewReader(r, size)
	if !errors.Is(err, zip.ErrFormat) {
		return zr, err
	}
	off, findErr := findBrokenDiskCount(r, size)
	if findErr != nil || off < 0 {
		return nil, err
	}
	logger.Warn("zip64 locator has invalid total number of disks (0), treating it as 1")
	return zip.NewReader(&patchedReaderAt{r: r, offset: off, patch: []byte{1, 0, 0, 0}}, size)
}

// openZIPFile opens the ZIP archive at path. The caller must close the returned file.
func openZIPFile(path string, logger *zap.Logger) (*zip.Reader, *os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	zr, err := newZIPReader(f, info.Size(), logger)
	if err != nil {
		f.Close()
		return nil, nil, err
	}
	return zr, f, nil
}
