// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Sandbox is an isolated home for gofi.
//
// HOME, every XDG directory, and the gofi data directory are temporary. The address of the session
// bus is a socket path in the sandbox that nothing listens on. Of the caller's environment, gofi
// gets only PATH, so it cannot open the real keyring, audio server, or settings.
type Sandbox struct {
	// Binary is the gofi binary.
	Binary string
	// Root is the parent of every other directory and is removed by [Sandbox.Close].
	Root string
	// Home is the directory gofi sees as HOME.
	Home string
	// Data is the gofi data directory, with the database and the secrets file.
	Data string
	// State is XDG_STATE_HOME, under which gofi writes its log.
	State string
	// Music is an empty folder for fixture libraries, which is also XDG_MUSIC_DIR.
	Music string
	// passphrases are the ones given for the secrets file, which none of the sandbox's files may hold.
	passphrases map[string]struct{}
	// env is the environment of every gofi process.
	env []string
}

// Sandbox files.
const (
	// logTail is how much of the gofi log a failure report shows.
	logTail = 4 << 10
	// dirMode is the mode of the sandbox directories.
	dirMode = 0o700
	// fileMode is the mode of fixture files.
	fileMode = 0o600
)

// NewSandbox creates the directories of a sandbox under a new temporary root. Its path is short, so
// the IPC socket path stays within the Unix socket limit.
//
// Parameters:
//   - binary: the gofi binary.
//   - extra: environment variables, such as GOFI_LOG_LEVEL=info, that override the defaults.
//
// Returns:
//   - *Sandbox: the sandbox. The caller closes it.
//   - error: the directory failure.
func NewSandbox(binary string, extra []string) (*Sandbox, error) {
	root, err := os.MkdirTemp("", "gofi-e2e-")
	if err != nil {
		return nil, fmt.Errorf("create sandbox: %w", err)
	}

	dir := func(name string) string { return filepath.Join(root, name) }
	sb := &Sandbox{
		Binary:      binary,
		Root:        root,
		Home:        dir("home"),
		Data:        dir("data"),
		State:       dir("state"),
		Music:       dir("music"),
		passphrases: map[string]struct{}{},
		env:         nil,
	}

	vars := map[string]string{
		"HOME":            sb.Home,
		"XDG_CONFIG_HOME": dir("config"),
		"XDG_DATA_HOME":   dir("share"),
		"XDG_CACHE_HOME":  dir("cache"),
		"XDG_STATE_HOME":  sb.State,
		"XDG_RUNTIME_DIR": dir("run"),
		"XDG_CONFIG_DIRS": dir("etc"),
		"XDG_DATA_DIRS":   dir("usr"),
		"XDG_MUSIC_DIR":   sb.Music,
	}

	// The keyring library finds the desktop's session bus by the user's ID when no address is set,
	// whatever XDG_RUNTIME_DIR says. The address of a bus that is not there prevents that.
	sb.env = []string{
		"PATH=" + os.Getenv("PATH"), "TERM=xterm-256color", "COLORTERM=truecolor",
		"LANG=C.UTF-8", "GOFI_DATA_DIR=" + sb.Data, "GOFI_LOG_LEVEL=debug",
		"DBUS_SESSION_BUS_ADDRESS=unix:path=" + filepath.Join(dir("run"), "bus"),
	}

	for _, name := range slices.Sorted(maps.Keys(vars)) {
		err = os.MkdirAll(vars[name], dirMode)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("create sandbox: %w", err), sb.remove())
		}

		sb.env = append(sb.env, name+"="+vars[name])
	}

	// The caller's variables come last, where they override the defaults.
	sb.env = append(sb.env, extra...)

	return sb, nil
}

// TempSandbox creates a sandbox that closes when the test ends. The test fails if a credential leaked
// into the sandbox.
//
// The sandbox closes after the cleanups the test adds later, such as the one that stops gofi.
//
// Parameters:
//   - tb: the test.
//   - binary: the gofi binary.
//   - extra: environment variables, each as NAME=value, that override the defaults.
//
// Returns:
//   - *Sandbox: the sandbox.
func TempSandbox(tb testing.TB, binary string, extra ...string) *Sandbox {
	tb.Helper()

	sb, err := NewSandbox(binary, extra)
	if err != nil {
		tb.Fatal(err)
	}

	tb.Cleanup(func() {
		err := sb.Close()
		if err != nil {
			tb.Errorf("close the sandbox: %v", err)
		}
	})

	return sb
}

// Close looks for leaked credentials as [Sandbox.CheckLeaks] does. It then removes the sandbox,
// whatever it found. Every gofi in the sandbox must have exited.
//
// Returns:
//   - error: the leaks, or the failure to look for them or to remove the sandbox.
func (sb *Sandbox) Close() error {
	return errors.Join(sb.CheckLeaks(), sb.remove())
}

// Env returns the environment of every gofi process in the sandbox.
//
// Returns:
//   - []string: a copy of the environment, as KEY=value entries.
func (sb *Sandbox) Env() []string {
	return append([]string(nil), sb.env...)
}

// InitSecrets creates the encrypted secrets file with gofi auth init when the sandbox has none.
// The file is locked with passphrase, and gofi keeps credentials in it. [Sandbox.CheckLeaks] then
// looks for the passphrase too.
//
// Parameters:
//   - ctx: bounds the command.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func (sb *Sandbox) InitSecrets(ctx context.Context, passphrase string) error {
	sb.passphrases[passphrase] = struct{}{}

	_, err := os.Stat(filepath.Join(sb.Data, "secrets.age"))
	if !errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	_, err = sb.Run(ctx, passphrase+"\n"+passphrase+"\n", "auth", "init", "--backend", "file")

	return err
}

// Log returns the gofi log written so far.
//
// Returns:
//   - string: the log, or "" when gofi has not written one.
func (sb *Sandbox) Log() string {
	data, err := os.ReadFile(filepath.Join(sb.State, binaryName, "gofi.log"))
	if err != nil {
		return ""
	}

	return string(data)
}

// LogReport returns the end of the gofi log for a failure report.
//
// Returns:
//   - string: the log tail after a heading, or "" when there is no log.
func (sb *Sandbox) LogReport() string {
	log := sb.Log()
	if log == "" {
		return ""
	}

	return "\ngofi log:\n" + log[max(len(log)-logTail, 0):]
}

// Run runs a gofi command line, such as local scan, in the sandbox without a terminal. It answers
// the command's questions from stdin, one line each.
//
// Parameters:
//   - ctx: bounds the command.
//   - stdin: the answers, or "".
//   - args: the arguments after gofi.
//
// Returns:
//   - string: the combined output.
//   - error: the failure, with the output.
func (sb *Sandbox) Run(ctx context.Context, stdin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, sb.Binary, args...) //nolint:gosec // The binary under test.

	cmd.Dir = sb.Home
	cmd.Env = sb.Env()
	cmd.Stdin = strings.NewReader(stdin)

	var out bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &out

	err := cmd.Run()
	if err != nil {
		return out.String(), fmt.Errorf("gofi %s: %w\n%s", strings.Join(args, " "), err, out.String())
	}

	return out.String(), nil
}

// remove deletes the sandbox and everything in it.
//
// Returns:
//   - error: the removal failure.
func (sb *Sandbox) remove() error {
	err := os.RemoveAll(sb.Root)
	if err != nil {
		return fmt.Errorf("remove sandbox: %w", err)
	}

	return nil
}
