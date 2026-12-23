//go:build !windows

package commands

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// F5: a malformed config from a named pipe is reported once its one writer closes; the file is never opened twice.
func TestSecurityConfigFromAPipeIsReadOnce(t *testing.T) {
	pipe := filepath.Join(t.TempDir(), "config.yaml")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Skipf("no named pipes here: %v", err)
	}
	go func() {
		f, err := os.OpenFile(pipe, os.O_WRONLY, 0)
		if err != nil {
			return
		}
		_, _ = f.WriteString("profiles:\n  default:\n    password: !!int " + yamlCanary + "\n")
		_ = f.Close()
	}()
	saved := cfgFile
	t.Cleanup(func() { cfgFile = saved; configErr = nil })
	cfgFile = pipe
	done := make(chan struct{})
	go func() {
		initConfig()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("initConfig still blocked after the pipe's only writer closed")
	}
	if configErr == nil || !strings.Contains(configErr.Error(), "line 3") || strings.Contains(configErr.Error(), yamlCanary) {
		t.Fatalf("the config error must name its line and no value: %v", configErr)
	}
}
