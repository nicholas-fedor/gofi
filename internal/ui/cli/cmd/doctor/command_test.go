// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/doctor"
	"github.com/nicholas-fedor/gofi/internal/ui/cli/flags/root"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestNewCommand covers the command wiring. Running the command opens the audio device, so the
// test only checks the definition and the argument validation that runs before it.
func TestNewCommand(t *testing.T) {
	t.Parallel()

	cmd := NewCommand(&root.Flags{})

	assert.Equal(t, "doctor", cmd.Name())
	assert.NotEmpty(t, cmd.Short)
	assert.Contains(t, cmd.Long, "keyring")
	require.NotNil(t, cmd.RunE)

	cmd.SetArgs([]string{"extra"})
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)

	err := cmd.ExecuteContext(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown command")
}

// TestReadSettings covers the doctor reading the settings of a data directory that no gofi owns
// and that has no database yet, which hold the defaults.
func TestReadSettings(t *testing.T) {
	t.Parallel()

	var rate, backend string

	err := readSettings(t.TempDir())(t.Context(), func(ctx context.Context, cfg doctor.SettingReader) error {
		value, err := cfg.Get(ctx, "audio.sample_rate")
		require.NoError(t, err)

		rate = value.Text

		value, err = cfg.Get(ctx, "secrets.backend")
		require.NoError(t, err)

		backend = value.Text

		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, "44100", rate)
	assert.Equal(t, "keyring", backend)
}
