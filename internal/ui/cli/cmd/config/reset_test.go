// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestReset covers these resets:
//   - a reset printing each setting it changed back to its default, with a note on the ones that
//     take effect after a restart.
//   - a reset of a setting already at its default, which prints nothing.
//   - a reset of every setting.
//   - a reset of an unknown key.
func TestReset(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newSettings(t)

	var out bytes.Buffer
	require.NoError(t, setSetting(ctx, &out, s, "audio.sample_rate", []string{"48000"}))
	require.NoError(t, setSetting(ctx, &out, s, "ui.theme", []string{"nord"}))
	require.NoError(t, setSetting(ctx, &out, s, "local.paths", []string{"/a"}))

	out.Reset()
	require.NoError(t, resetSettings(ctx, &out, s, "audio.sample_rate"))
	assert.Equal(t, "audio.sample_rate = auto (takes effect after a restart)\n", out.String())

	out.Reset()
	require.NoError(t, resetSettings(ctx, &out, s, "audio.sample_rate"))
	assert.Empty(t, out.String(), "a setting at its default does not change")

	out.Reset()
	require.NoError(t, resetSettings(ctx, &out, s, ""))
	assert.Equal(t, "local.paths = (none)\nui.theme = gofi\n", out.String())

	require.ErrorIs(t, resetSettings(ctx, &out, s, "nope"), settings.ErrUnknownKey)
}
