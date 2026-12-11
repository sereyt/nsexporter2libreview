package cmd

import (
	"context"
	"io"
	"strings"
	"testing"
)

func TestHTTPTimeoutZeroRejectedBeforeRunE(t *testing.T) {
	saved := *settings
	t.Cleanup(func() { *settings = saved })

	cmd := NewRootCmd(context.Background(), nil)
	cmd.SetArgs([]string{"--http-timeout=0s", "config", "print"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected http-timeout validation error")
	}
	if !strings.Contains(err.Error(), "http-timeout must be greater than 0") {
		t.Errorf("unexpected error: %v", err)
	}
}
