package ssemetrics

import (
	"bufio"
	"io"
	"strings"
)

// Forward copies an SSE stream from src to dst and invokes onToken once when the first
// non-empty model token appears in a data line.
func Forward(dst io.Writer, src io.Reader, onToken func()) error {
	scanner := bufio.NewScanner(src)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		if _, err := dst.Write(append([]byte(line), '\n')); err != nil {
			return err
		}

		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if onToken != nil && DataHasModelToken(data) {
			onToken()
			onToken = nil
		}
	}
	return scanner.Err()
}
