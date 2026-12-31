package ssemetrics

import (
	"bufio"
	"bytes"
	"io"
	"strings"
)

// Forward copies an SSE stream from src to dst and invokes onToken once when the first
// non-empty model token appears in a data line. Bytes are forwarded verbatim (including
// very long data lines).
func Forward(dst io.Writer, src io.Reader, onToken func()) error {
	reader := bufio.NewReader(src)

	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			if _, writeErr := dst.Write(line); writeErr != nil {
				return writeErr
			}
			inspectSSELine(line, &onToken)
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func inspectSSELine(line []byte, onToken *func()) {
	if onToken == nil || *onToken == nil {
		return
	}
	trimmed := bytes.TrimSpace(line)
	if !bytes.HasPrefix(trimmed, []byte("data:")) {
		return
	}
	data := strings.TrimSpace(string(bytes.TrimPrefix(trimmed, []byte("data:"))))
	if DataHasModelToken(data) {
		(*onToken)()
		*onToken = nil
	}
}
