// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrg/xdg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// TestMain points HOME and the XDG base directories at a temporary directory, so resolving
// gofi's directories never reaches the real home directory.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "gofi-debug-")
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

// TestNewCommand covers the hidden debug command and its play subcommand.
func TestNewCommand(t *testing.T) {
	t.Parallel()

	cmd := NewCommand(&root.Flags{})

	assert.True(t, cmd.Hidden)

	play, _, err := cmd.Find([]string{"play"})
	require.NoError(t, err)
	assert.Equal(t, "play", play.Name())
	assert.NotNil(t, play.Flags().Lookup("rate"))
}

// TestPlayRejects covers the failures that happen before debug play opens the audio device: no
// files, a rate that is not a number and a data directory that cannot be opened.
func TestPlayRejects(t *testing.T) {
	t.Parallel()

	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	tests := []struct {
		name    string
		dataDir string
		want    string
		args    []string
	}{
		{name: "no files", args: []string{"play"}, want: "requires at least 1 arg"},
		{
			name: "bad rate",
			args: []string{"play", "--rate", "fast", "a.flac"},
			want: "invalid argument",
		},
		{
			name:    "unopenable data directory",
			dataDir: filepath.Join(blocker, "data"),
			args:    []string{"play", "a.flac"},
			want:    "debug play: ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cmd := NewCommand(&root.Flags{DataDir: tt.dataDir, LogLevel: "info"})
			cmd.SetArgs(tt.args)
			cmd.SetOut(io.Discard)
			cmd.SetErr(io.Discard)

			err := cmd.ExecuteContext(t.Context())
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.want)
		})
	}
}
