// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package doctor

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestReadSettings covers the doctor reading the settings of a data directory that gofi does not
// run on and that has no database yet. Those settings are the defaults.
func TestReadSettings(t *testing.T) {
	t.Parallel()

	var rate, backend string

	err := readSettings(t.TempDir())(t.Context(), func(ctx context.Context, cfg settings.Reader) error {
		value, err := cfg.Get(ctx, "audio.sample_rate")
		require.NoError(t, err)

		rate = value.Text

		value, err = cfg.Get(ctx, "secrets.backend")
		require.NoError(t, err)

		backend = value.Text

		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, "auto", rate)
	assert.Equal(t, "keyring", backend)
}
