package commands

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
	if t.file == "" {
		return nil
	}
	return checkOutputFile(t.file, t.force)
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

// checkOutputFile fails, before a credential is minted or rotated, when path could not be written afterwards
func checkOutputFile(path string, force bool) error {
	_, err := os.Lstat(path)
	switch {
	case err == nil && !force:
		return fmt.Errorf("%s exists; pass --force to overwrite it", path)
	case err == nil:
		var info os.FileInfo
		if info, err = os.Stat(path); err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("cannot write %s: it is not a regular file", path)
		}
		if err == nil {
			var f *os.File
			if f, err = os.OpenFile(path, os.O_WRONLY, 0); err == nil {
				err = f.Close()
			}
		}
	case errors.Is(err, os.ErrNotExist):
		// The probe opens path as the write will, since a cleaned directory can exist where a component of path does not.
		var f *os.File
		if f, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600); err == nil {
			_ = f.Close()
			err = os.Remove(path)
		}
	}
	if err != nil {
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	return nil
}

// sameOutputFile reports whether two output paths name one file through different spellings, symlinks or letter case
func sameOutputFile(a, b string) (bool, error) {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA == nil && errB == nil && absA == absB {
		return true, nil
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	if errA == nil && errB == nil {
		return os.SameFile(infoA, infoB), nil
	}
	if !errors.Is(errA, os.ErrNotExist) || !errors.Is(errB, os.ErrNotExist) {
		return false, nil
	}
	// Only the filesystem knows how it resolves both paths, so one is created briefly and looked up under the other.
	f, err := os.OpenFile(a, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return false, nil
	}
	_ = f.Close()
	infoA, errA = os.Stat(a)
	infoB, errB = os.Stat(b)
	if err := os.Remove(a); err != nil {
		return false, fmt.Errorf("cannot write %s: %w", a, err)
	}
	return errA == nil && errB == nil && os.SameFile(infoA, infoB), nil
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

// writeIDFile writes a created object's ID to a new file only the user can read
func writeIDFile(path, id string) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("failed to write the ID to %s: %w", path, err)
	}
	if _, err := f.WriteString(id + "\n"); err != nil {
		_ = f.Close()
		return fmt.Errorf("failed to write the ID to %s: %w", path, err)
	}
	return f.Close()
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
