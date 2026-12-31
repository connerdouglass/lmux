package ssemetrics

import (
	"bytes"
	"strings"
	"testing"
)

func TestDataHasModelToken(t *testing.T) {
	if DataHasModelToken(`{"choices":[{"delta":{"role":"assistant"}}]}`) {
		t.Fatal("role-only delta should not count")
	}
	if !DataHasModelToken(`{"choices":[{"delta":{"content":"hi"}}]}`) {
		t.Fatal("content should count")
	}
}

func TestForwardDetectsTokenAfterRoleChunk(t *testing.T) {
	src := strings.NewReader(
		"data: {\"choices\":[{\"delta\":{\"role\":\"assistant\"}}]}\n\n" +
			"data: {\"choices\":[{\"delta\":{\"content\":\"x\"}}]}\n\n",
	)
	var dst bytes.Buffer
	called := 0
	if err := Forward(&dst, src, func() { called++ }); err != nil {
		t.Fatal(err)
	}
	if called != 1 {
		t.Fatalf("onToken calls = %d, want 1", called)
	}
}

func TestForwardPreservesLongDataLine(t *testing.T) {
	longContent := strings.Repeat("x", 2*1024*1024)
	payload := `{"choices":[{"delta":{"content":"` + longContent + `"}}]}`
	src := strings.NewReader("data: " + payload + "\n\n")
	var dst bytes.Buffer
	if err := Forward(&dst, src, func() {}); err != nil {
		t.Fatalf("forward long line: %v", err)
	}
	want := []byte("data: " + payload + "\n\n")
	if !bytes.Equal(dst.Bytes(), want) {
		t.Fatalf("forwarded %d bytes, want %d", dst.Len(), len(want))
	}
}
