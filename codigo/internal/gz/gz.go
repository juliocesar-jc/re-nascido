// Package gz opens the files the program carries compressed, to be a smaller download.
package gz

import (
	"bytes"
	"compress/gzip"
	"io"
)

// Open returns what is inside a gzip file.
func Open(b []byte) ([]byte, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(z) // the checksum is compared at the end
}
