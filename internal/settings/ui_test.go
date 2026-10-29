// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInterface covers the TUI settings at their defaults and once changed.
func TestInterface(t *testing.T) {
	t.Parallel()

	_, st := newSettings(t)
	s := New(st, Builtin())
	ctx := t.Context()

	ui, err := s.Interface(ctx)
	require.NoError(t, err)
	assert.Equal(t, Interface{Theme: "gofi", Appearance: "auto", CoverArt: "auto", Mouse: true}, ui)

	for key, value := range map[string]string{
		ThemeKey: "nord", AppearanceKey: "light", CoverArtKey: "sixel", MouseKey: "false",
	} {
		_, err = s.Set(ctx, key, []string{value})
		require.NoError(t, err)
	}

	ui, err = s.Interface(ctx)
	require.NoError(t, err)
	assert.Equal(t, Interface{Theme: "nord", Appearance: "light", CoverArt: "sixel", Mouse: false}, ui)
}

// TestFirstRunDue covers the settings asking for the first run with ui.first_run on and no music
// folders. They do not ask once a folder or the dismissal is there, nor when the settings cannot be
// read.
func TestFirstRunDue(t *testing.T) {
	t.Parallel()

	_, st := newSettings(t)
	s := New(st, Builtin())
	ctx := t.Context()

	due, err := s.FirstRunDue(ctx)
	require.NoError(t, err)
	assert.True(t, due)

	_, err = s.Set(ctx, LocalPathsKey, []string{t.TempDir()})
	require.NoError(t, err)

	due, err = s.FirstRunDue(ctx)
	require.NoError(t, err)
	assert.False(t, due, "a music folder is there")

	require.NoError(t, s.Reset(ctx, LocalPathsKey))
	_, err = s.Set(ctx, FirstRunKey, []string{"false"})
	require.NoError(t, err)

	due, err = s.FirstRunDue(ctx)
	require.NoError(t, err)
	assert.False(t, due, "the first run was dismissed")

	require.NoError(t, st.Close())

	_, err = s.FirstRunDue(ctx)
	require.Error(t, err)
}
