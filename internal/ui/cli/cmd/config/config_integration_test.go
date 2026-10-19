// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/ipc/mocks"
	"github.com/nicholas-fedor/gofi/internal/session"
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
// data directory while no gofi runs. A change that takes effect only after a restart says so, and
// a reset prints what it changed.
func TestConfigFlow(t *testing.T) {
	t.Parallel()

	data := t.TempDir()

	assert.Contains(t, mustRun(t, data, "list"), "audio.sample_rate          44100              default")

	assert.Equal(t, "audio.sample_rate = 48000 (takes effect after a restart)\n",
		mustRun(t, data, "set", "audio.sample_rate", "48000"))
	assert.Equal(t, "library.paths = /a, /b\n", mustRun(t, data, "set", "library.paths", "/a", "/b"))
	assert.Equal(t, "48000\n", mustRun(t, data, "get", "audio.sample_rate"))
	assert.Contains(t, mustRun(t, data, "list"), "48000")

	assert.Equal(t, "audio.sample_rate = 44100 (takes effect after a restart)\n",
		mustRun(t, data, "reset", "audio.sample_rate"))
	assert.Equal(t, "44100\n", mustRun(t, data, "get", "audio.sample_rate"))
	assert.Equal(t, "/a\n/b\n", mustRun(t, data, "get", "library.paths"))

	assert.Equal(t, "library.paths = (none)\n", mustRun(t, data, "reset"))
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

	assert.Regexp(t, `^imported \d+ settings\naudio\.sample_rate = 96000 \(takes effect after a restart\)\n$`,
		mustRun(t, dst, "import", file))
	assert.Equal(t, "96000\n", mustRun(t, dst, "get", "audio.sample_rate"))
}

// TestConfigErrors covers argument validation, each action failing and a data directory that
// cannot be opened.
func TestConfigErrors(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	// tests lists config invocations that fail, with the sentinel each wraps when there is one
	// and a fragment of the error.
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
			wantText: "config list: open settings",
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

// startInstance plays the running gofi of a data directory: it opens the directory's session,
// which holds the instance lock as the running gofi does, and serves its settings on the
// directory's socket until the test ends.
//
// Parameters:
//   - t: the test.
//   - dataDir: the data directory.
//
// Returns:
//   - *settings.Settings: the instance's settings.
func startInstance(t *testing.T, dataDir string) *settings.Settings {
	t.Helper()

	sess, err := session.Open(t.Context(), dataDir)
	require.NoError(t, err)

	ln, err := ipc.Listen(t.Context(), sess.Dirs.Socket())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	log := zerolog.Nop()
	srv := ipc.NewServer(&ipc.ServerOptions{
		Ctrl: mocks.NewMockController(t), Items: mocks.NewMockResolver(t), Settings: sess.Settings, Keeper: mocks.NewMockKeeper(t),
		Podcasts: nil, Playlists: nil, Favorites: nil, History: nil, Log: &log,
	})

	var wg sync.WaitGroup

	wg.Go(func() { _ = srv.Serve(ctx, ln) })

	t.Cleanup(func() {
		cancel()
		wg.Wait()
		assert.NoError(t, sess.Close())
	})

	return sess.Settings
}

// TestConfigWithInstance covers every config command while gofi runs: each reaches the instance
// over its socket, which holds the lock, so none could have opened the database itself. A change
// is written through the instance's own settings, whose watchers hear of it, a relative path is
// made absolute against the command's working directory, and the output matches the output
// without an instance.
func TestConfigWithInstance(t *testing.T) {
	t.Parallel()

	data := t.TempDir()
	live := startInstance(t, data)
	changes := live.Changes(t.Context())

	cwd, err := os.Getwd()
	require.NoError(t, err)

	assert.Equal(t, "audio.replaygain = track\n", mustRun(t, data, "set", "audio.replaygain", "track"))

	select {
	case <-changes:
	default:
		t.Fatal("the instance's watchers hear of the change")
	}

	mode, err := live.Get(t.Context(), "audio.replaygain")
	require.NoError(t, err)
	assert.Equal(t, "track", mode.Text)
	assert.Equal(t, "track\n", mustRun(t, data, "get", "audio.replaygain"))

	assert.Equal(t, "audio.sample_rate = 48000 (takes effect after a restart)\n",
		mustRun(t, data, "set", "audio.sample_rate", "48000"))
	assert.Equal(t, "library.paths = "+filepath.Join(cwd, "rel")+"\n", mustRun(t, data, "set", "library.paths", "rel"))
	assert.Contains(t, mustRun(t, data, "list"), "audio.replaygain           track")

	file := filepath.Join(t.TempDir(), "settings.toml")
	assert.Empty(t, mustRun(t, data, "export", file))

	exported, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Contains(t, string(exported), "replaygain = 'track'")

	assert.Equal(t, "audio.sample_rate = 44100 (takes effect after a restart)\n",
		mustRun(t, data, "reset", "audio.sample_rate"))
	assert.Regexp(t, `^imported \d+ settings\naudio\.sample_rate = 48000 \(takes effect after a restart\)\n$`,
		mustRun(t, data, "import", file))

	rate, err := live.Int(t.Context(), "audio.sample_rate")
	require.NoError(t, err)
	assert.Equal(t, 48000, rate, "the import went through the instance")

	_, err = run(t, data, "set", "audio.replaygain", "loud")
	require.ErrorIs(t, err, settings.ErrInvalidValue, "a mistake fails as it does without an instance")

	_, err = run(t, data, "get", "no.such.key")
	require.ErrorIs(t, err, settings.ErrUnknownKey)
}
