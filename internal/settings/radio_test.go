// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBuiltinRadio covers the radio settings:
//   - playing a station from radio-browser.info reports the start by default.
//   - the setting turns off without a restart.
//   - it sits between the scrobbling and the podcast settings in the list.
func TestBuiltinRadio(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newBuiltinSettings(t)

	def, err := Builtin().Lookup("radio.report_clicks")
	require.NoError(t, err)
	assert.False(t, def.Restart)
	assert.Equal(t, KindBool, def.Kind)

	on, err := Get(ctx, s, Key[bool]{name: "radio.report_clicks"})
	require.NoError(t, err)
	assert.True(t, on)

	_, err = s.Set(ctx, "radio.report_clicks", []string{"false"})
	require.NoError(t, err)

	on, err = Get(ctx, s, Key[bool]{name: "radio.report_clicks"})
	require.NoError(t, err)
	assert.False(t, on)

	keys := make([]string, 0, len(Builtin().Defs()))
	for _, d := range Builtin().Defs() {
		keys = append(keys, d.Key)
	}

	assert.Subset(t, keys, []string{"scrobble.servers", "radio.report_clicks", "podcasts.refresh_hours"})
	assert.Less(t, indexOf(keys, "scrobble.servers"), indexOf(keys, "radio.report_clicks"))
	assert.Less(t, indexOf(keys, "radio.report_clicks"), indexOf(keys, "podcasts.refresh_hours"))
}

// indexOf returns where key is in keys, or -1.
func indexOf(keys []string, key string) int {
	for i, k := range keys {
		if k == key {
			return i
		}
	}

	return -1
}
