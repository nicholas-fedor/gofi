// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/cmd/config"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// errWrite is returned by failWriter.
var errWrite = errors.New("write refused")

// failWriter is an io.Writer that always fails.
type failWriter struct{}

// Write fails with errWrite.
func (failWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

// TestMain points HOME and the XDG base directories at a temporary directory, so opening a
// session never creates directories inside the real home directory.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "gofi-config-")
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	for key, dir := range map[string]string{
		"HOME":            home,
		"XDG_DATA_HOME":   filepath.Join(home, "data"),
		"XDG_CONFIG_HOME": filepath.Join(home, "config"),
		"XDG_CACHE_HOME":  filepath.Join(home, "cache"),
		"XDG_STATE_HOME":  filepath.Join(home, "state"),
	} {
		_ = os.Setenv(key, dir)
	}

	xdg.Reload()

	code := m.Run()

	_ = os.RemoveAll(home)

	os.Exit(code)
}

// runTo runs the config command with args against dataDir, writing its output to out.
func runTo(t *testing.T, dataDir string, out io.Writer, args ...string) error {
	t.Helper()

	cmd := config.NewCommand(&root.Flags{DataDir: dataDir, LogLevel: "info"})
	cmd.SetArgs(args)
	cmd.SetOut(out)
	cmd.SetErr(io.Discard)

	return cmd.ExecuteContext(t.Context())
}

// run runs the config command with args against dataDir and returns its output.
func run(t *testing.T, dataDir string, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer
	err := runTo(t, dataDir, &out, args...)

	return out.String(), err
}

// mustRun runs the config command and fails the test when it fails.
func mustRun(t *testing.T, dataDir string, args ...string) string {
	t.Helper()

	out, err := run(t, dataDir, args...)
	require.NoError(t, err, "config %v", args)

	return out
}

// TestConfigFlow covers set, get, list, reset of one key and reset of every key against one
// data directory.
func TestConfigFlow(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	assert.Contains(t, mustRun(t, data, "list"), "audio.sample_rate  44100   default")

	assert.Equal(t, "audio.sample_rate = 48000 (applies after restart)\n",
		mustRun(t, data, "set", "audio.sample_rate", "48000"))
	assert.Equal(t, "library.paths = /a, /b\n", mustRun(t, data, "set", "library.paths", "/a", "/b"))
	assert.Equal(t, "48000\n", mustRun(t, data, "get", "audio.sample_rate"))
	assert.Contains(t, mustRun(t, data, "list"), "48000")

	assert.Empty(t, mustRun(t, data, "reset", "audio.sample_rate"))
	assert.Equal(t, "44100\n", mustRun(t, data, "get", "audio.sample_rate"))
	assert.Equal(t, "/a\n/b\n", mustRun(t, data, "get", "library.paths"))

	assert.Empty(t, mustRun(t, data, "reset"))
	assert.Empty(t, mustRun(t, data, "get", "library.paths"), "reset restores every key")
}

// TestConfigExportImport covers exporting to standard output and to a file, then importing the
// file into another data directory.
func TestConfigExportImport(t *testing.T) {
	t.Parallel()

	src, dst := t.TempDir(), t.TempDir()
	file := filepath.Join(t.TempDir(), "settings.toml")

	mustRun(t, src, "set", "audio.sample_rate", "96000")

	stdout := mustRun(t, src, "export")
	assert.Contains(t, stdout, "96000")

	assert.Empty(t, mustRun(t, src, "export", file))

	written, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, stdout, string(written))

	assert.Regexp(t, `^imported \d+ settings\n$`, mustRun(t, dst, "import", file))
	assert.Equal(t, "96000\n", mustRun(t, dst, "get", "audio.sample_rate"))
}

// TestConfigErrors covers argument validation, each action failing and a data directory that
// cannot be opened.
func TestConfigErrors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	tests := []struct {
		wantIs   error
		name     string
		dataDir  string
		wantText string
		args     []string
	}{
		{name: "get needs a key", args: []string{"get"}},
		{name: "import needs a file", args: []string{"import"}},
		{
			name:     "unopenable data directory",
			args:     []string{"list"},
			dataDir:  filepath.Join(blocker, "data"),
			wantText: "config: ",
		},
		{
			name:     "get unknown key",
			args:     []string{"get", "no.such.key"},
			wantIs:   settings.ErrUnknownKey,
			wantText: "config get",
		},
		{
			name:     "set unknown key",
			args:     []string{"set", "no.such.key", "1"},
			wantIs:   settings.ErrUnknownKey,
			wantText: "config set",
		},
		{
			name:     "reset unknown key",
			args:     []string{"reset", "no.such.key"},
			wantIs:   settings.ErrUnknownKey,
			wantText: "config reset",
		},
		{
			name:     "export to a missing folder",
			args:     []string{"export", filepath.Join(blocker, "out.toml")},
			wantText: "config export",
		},
		{
			name:     "import a missing file",
			args:     []string{"import", filepath.Join(dir, "in.toml")},
			wantIs:   os.ErrNotExist,
			wantText: "config import",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dataDir := tt.dataDir
			if dataDir == "" {
				dataDir = t.TempDir()
			}

			_, err := run(t, dataDir, tt.args...)
			require.Error(t, err)

			if tt.wantIs != nil {
				require.ErrorIs(t, err, tt.wantIs)
			}

			assert.Contains(t, err.Error(), tt.wantText)
		})
	}
}

// TestConfigListWriteError covers list failing when its output cannot be written.
func TestConfigListWriteError(t *testing.T) {
	t.Parallel()

	err := runTo(t, t.TempDir(), failWriter{}, "list")
	require.ErrorIs(t, err, errWrite)
	assert.Contains(t, err.Error(), "config list")
}
