package main

import (
	"os"
	"testing"

	"github.com/alecthomas/kong"
)

func TestMaxBodyBytesConfiguration(t *testing.T) {
	tests := []struct {
		name string
		env  string
		args []string
		want int64
	}{
		{name: "default", want: 10 * 1024 * 1024},
		{name: "environment", env: "12345", want: 12345},
		{name: "CLI overrides environment", env: "12345", args: []string{"--max-body-bytes=67890"}, want: 67890},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.env == "" {
				unsetEnvForTest(t, "LMUX_MAX_BODY_BYTES")
			} else {
				t.Setenv("LMUX_MAX_BODY_BYTES", tt.env)
			}

			var options struct {
				Serve ServeCmd `cmd:"" help:"Run the server"`
			}
			parser, err := kong.New(&options)
			if err != nil {
				t.Fatal(err)
			}
			args := append([]string{"serve"}, tt.args...)
			if _, err := parser.Parse(args); err != nil {
				t.Fatal(err)
			}
			if got := options.Serve.MaxBodyBytes; got != tt.want {
				t.Fatalf("max body bytes = %d, want %d", got, tt.want)
			}
		})
	}
}

func unsetEnvForTest(t *testing.T, key string) {
	t.Helper()
	old, present := os.LookupEnv(key)
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if present {
			_ = os.Setenv(key, old)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}
