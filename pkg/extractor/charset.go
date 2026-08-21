package extractor

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/goark/gnkf/enc"
	"github.com/goark/gnkf/guess"
)

// decodeFileName decodes the filename from the ZIP entry to UTF-8.
// If nonUTF8 is false (EFS flag is set), the name is already UTF-8 and returned as-is.
// If encoding is specified, that encoding is used for conversion.
// Otherwise, encoding is auto-detected (unreliable for short strings).
func decodeFileName(name string, nonUTF8 bool, encoding string) (string, error) {
	if len(name) == 0 {
		return "", nil
	}

	// EFS flag indicates the name is already UTF-8; trust it.
	if !nonUTF8 {
		return name, nil
	}

	if encoding != "" {
		return convertEncoding(name, encoding)
	}

	return decodeStringAutoDetect(name)
}

// convertEncoding converts name from the given encoding to UTF-8.
func convertEncoding(name, encoding string) (string, error) {
	buf := &bytes.Buffer{}
	err := enc.Convert("UTF-8", buf, encoding, strings.NewReader(name))
	if err != nil {
		return "", fmt.Errorf("failed to convert encoding %q: %w", encoding, err)
	}
	return buf.String(), nil
}

// decodeStringAutoDetect detects charset code of the string automatically and returns decoded string.
func decodeStringAutoDetect(i string) (string, error) {
	encs, err := guess.Encoding(strings.NewReader(i))
	if err != nil {
		return "", fmt.Errorf("failed to guess encoding: %w", err)
	}
	if len(encs) == 0 {
		return "", fmt.Errorf("no encoding found")
	}
	e := encs[0]
	buf := &bytes.Buffer{}
	err = enc.Convert("UTF-8", buf, e, strings.NewReader(i))
	if err != nil {
		return "", fmt.Errorf("failed to convert encoding: %w", err)
	}
	dec := buf.String()
	if dec == "" {
		return "", fmt.Errorf("decoded string is empty")
	}
	return dec, nil
}
