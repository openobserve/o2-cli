package commands

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/openobserve/o2-cli/v2/internal/output"
	"github.com/spf13/cobra"
)

// maxSecretInput bounds a secret read from a file or stdin
const maxSecretInput = 64 << 10

// tokenOutput is where a credential the server returns goes: nowhere by default, stdout with --show-token, or a file
type tokenOutput struct {
	show  bool
	file  string
	force bool
}

// addTokenOutputFlags adds --show-token, --token-file and --force to a command that receives a credential
func addTokenOutputFlags(cmd *cobra.Command) *tokenOutput {
	out := &tokenOutput{}
	cmd.Flags().BoolVar(&out.show, "show-token", false, "print the token on stdout; it is a credential, keep it out of logs")
	cmd.Flags().StringVar(&out.file, "token-file", "", "write the token to this file with mode 0600")
	cmd.Flags().BoolVar(&out.force, "force", false, "with --token-file: overwrite an existing file")
	return out
}

// requested reports whether the token goes anywhere
func (t *tokenOutput) requested() bool {
	return t.show || t.file != ""
}

// check fails before any request when --token-file names a file that exists and --force is not given
func (t *tokenOutput) check() error {
	if t.show && t.file != "" {
		return errors.New("pass --show-token or --token-file, not both")
	}
	if t.file == "" || t.force {
		return nil
	}
	if _, err := os.Lstat(t.file); err == nil {
		return fmt.Errorf("%s exists; pass --force to overwrite it", t.file)
	}
	return nil
}

// emitToken prints the token with --show-token, writes it with --token-file, and otherwise says it was withheld
func emitToken(t *tokenOutput, token string) error {
	switch {
	case t.show:
		_, err := fmt.Fprintln(output.Stdout, token)
		return err
	case t.file != "":
		return writeTokenFile(t.file, token, t.force)
	}
	output.PrintInfo("token withheld; pass --show-token or --token-file")
	return nil
}

// writeTokenFile writes token with mode 0600, refusing to replace a file unless force is set
func writeTokenFile(path, token string, force bool) error {
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if force {
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o600)
	if err != nil {
		return fmt.Errorf("failed to write the token to %s: %w", path, err)
	}
	// An existing file keeps its mode on O_TRUNC, so the mode is set explicitly.
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return fmt.Errorf("failed to restrict %s: %w", path, err)
	}
	if _, err := f.WriteString(token + "\n"); err != nil {
		_ = f.Close()
		return fmt.Errorf("failed to write the token to %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	output.PrintInfo("token written to " + path)
	return nil
}

// readSecretInput reads a secret from the file fileFlag names or from stdin, never from a flag value; one final newline is dropped
func readSecretInput(fileFlag string, stdinFlag bool) (string, error) {
	var r io.Reader
	switch {
	case fileFlag != "" && stdinFlag:
		return "", errors.New("read the secret from a file or from stdin, not both")
	case fileFlag != "":
		f, err := os.Open(fileFlag)
		if err != nil {
			return "", fmt.Errorf("failed to read the secret: %w", err)
		}
		defer f.Close()
		r = f
	case stdinFlag:
		r = os.Stdin
	default:
		return "", errors.New("give the secret in a file or on stdin")
	}
	data, err := io.ReadAll(io.LimitReader(r, maxSecretInput+1))
	if err != nil {
		return "", fmt.Errorf("failed to read the secret: %w", err)
	}
	if len(data) > maxSecretInput {
		return "", fmt.Errorf("the secret is longer than %d bytes", maxSecretInput)
	}
	s := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if s == "" {
		return "", errors.New("the secret is empty")
	}
	return s, nil
}
