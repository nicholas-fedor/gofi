// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package debug

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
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

// TestPlayRejects covers the failures that happen before debug play opens the audio device:
//   - no files.
//   - a rate that is not a number.
//   - a data directory that cannot be opened.
func TestPlayRejects(t *testing.T) {
	t.Parallel()

	blocker := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o600))

	// tests lists debug play invocations that fail and a fragment of each error.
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
