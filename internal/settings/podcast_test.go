// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBuiltinPodcasts covers the podcast settings:
//   - the feeds refresh every 6 hours by default.
//   - a change applies without a restart.
//   - the hours are held to 1 to 168.
func TestBuiltinPodcasts(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s := newBuiltinSettings(t)

	def, err := Builtin().Lookup("podcasts.refresh_hours")
	require.NoError(t, err)
	assert.False(t, def.Restart)

	hours, err := Get(ctx, s, Key[int]{name: "podcasts.refresh_hours"})
	require.NoError(t, err)
	assert.Equal(t, 6, hours)

	for _, bad := range []string{"0", "169", "soon"} {
		_, err = s.Set(ctx, "podcasts.refresh_hours", []string{bad})
		require.ErrorIs(t, err, ErrInvalidValue, bad)
	}

	_, err = s.Set(ctx, "podcasts.refresh_hours", []string{"24"})
	require.NoError(t, err)

	hours, err = Get(ctx, s, Key[int]{name: "podcasts.refresh_hours"})
	require.NoError(t, err)
	assert.Equal(t, 24, hours)
}
