package client

import (
	"bytes"
	"io"
)

// bytesReader adapts an in-memory document to the reader the file helpers take.
func bytesReader(data []byte) io.Reader { return bytes.NewReader(data) }
