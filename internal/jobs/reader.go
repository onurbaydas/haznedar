package jobs

import "bytes"

func bytesReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }
