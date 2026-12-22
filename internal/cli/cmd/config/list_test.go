// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package config

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestListGetSet covers these steps:
//   - listing the defaults.
//   - setting scalar and list values, with a note on the ones that take effect after a restart.
//   - getting a list back and clearing it.
//   - rejecting unknown keys.
func TestListGetSet(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newSettings(t)

	var out bytes.Buffer
	require.NoError(t, listSettings(ctx, &out, s))
	assert.Equal(t, "audio.sample_rate          auto                                default\n"+
		"audio.replaygain           off                                 default\n"+
		"audio.replaygain_preamp    0                                   default\n"+
		"audio.replaygain_clip      true                                default\n"+
		"audio.replaygain_fallback  0                                   default\n"+
		"audio.equalizer            false                               default\n"+
		"audio.equalizer_preamp     0                                   default\n"+
		"audio.equalizer_31         0                                   default\n"+
		"audio.equalizer_63         0                                   default\n"+
		"audio.equalizer_125        0                                   default\n"+
		"audio.equalizer_250        0                                   default\n"+
		"audio.equalizer_500        0                                   default\n"+
		"audio.equalizer_1k         0                                   default\n"+
		"audio.equalizer_2k         0                                   default\n"+
		"audio.equalizer_4k         0                                   default\n"+
		"audio.equalizer_8k         0                                   default\n"+
		"audio.equalizer_16k        0                                   default\n"+
		"local.paths                (none)                              default\n"+
		"local.watch                true                                default\n"+
		"local.poll_minutes         15                                  default\n"+
		"search.local               true                                default\n"+
		"library.articles           The El La Los Las Le Les Os As O A  default\n"+
		"ui.theme                   gofi                                default\n"+
		"ui.appearance              auto                                default\n"+
		"ui.mouse                   true                                default\n"+
		"ui.cover_art               auto                                default\n"+
		"ui.motion                  true                                default\n"+
		"ui.first_run               true                                default\n"+
		"notifications.enabled      true                                default\n"+
		"desktop.tray               true                                default\n"+
		"desktop.autostart          false                               default\n"+
		"ui.q                       close                               default\n"+
		"ui.resume                  true                                default\n"+
		"desktop.terminal           (none)                              default\n"+
		"secrets.backend            keyring                             default\n"+
		"scrobble.listenbrainz      true                                default\n"+
		"scrobble.lastfm            true                                default\n"+
		"scrobble.servers           true                                default\n"+
		"radio.report_clicks        true                                default\n"+
		"podcasts.refresh_hours     6                                   default\n", out.String())

	out.Reset()
	require.NoError(t, setSetting(ctx, &out, s, "audio.sample_rate", []string{"48000"}))
	assert.Equal(t, "audio.sample_rate = 48000 (takes effect after a restart)\n", out.String())

	out.Reset()
	require.NoError(t, setSetting(ctx, &out, s, "audio.replaygain_preamp", []string{"+3.50"}))
	assert.Equal(t, "audio.replaygain_preamp = 3.5\n", out.String(), "a ReplayGain setting applies at once")

	out.Reset()
	first, second := filepath.Join(t.TempDir(), "a"), filepath.Join(t.TempDir(), "b")
	require.NoError(t, setSetting(ctx, &out, s, "local.paths", []string{first, second}))
	assert.Equal(t, "local.paths = "+first+", "+second+"\n", out.String())

	out.Reset()
	require.NoError(t, getSetting(ctx, &out, s, "local.paths"))
	assert.Equal(t, first+"\n"+second+"\n", out.String())

	out.Reset()
	require.NoError(t, setSetting(ctx, &out, s, "local.paths", nil))
	assert.Equal(t, "local.paths = (none)\n", out.String())

	out.Reset()
	require.NoError(t, getSetting(ctx, &out, s, "local.paths"))
	assert.Empty(t, out.String(), "an empty list prints nothing")

	require.ErrorIs(t, getSetting(ctx, &out, s, "nope"), settings.ErrUnknownKey)
	require.ErrorIs(t, setSetting(ctx, &out, s, "nope", []string{"1"}), settings.ErrUnknownKey)
}
