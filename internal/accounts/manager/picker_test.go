// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// TestSearchPicker covers putting the music folders and a server in search or leaving them out.
//
// The music folders are named local in any case, and the server by its name, and each change is
// told with the source's key. A name that belongs to no source changes and tells nothing.
func TestSearchPicker(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()

	var told []string

	picker := NewSearchPicker(f.manager, func(key string, on bool) {
		state := "out"
		if on {
			state = "in"
		}

		told = append(told, key+" "+state)
	})

	shown, err := picker.SetInSearch(ctx, "LOCAL", false)
	require.NoError(t, err)
	assert.Equal(t, accounts.LocalName, shown)

	on, err := settings.LocalSearch(ctx, f.cfg)
	require.NoError(t, err)
	assert.False(t, on)

	shown, err = picker.SetInSearch(ctx, "Navidrome", false)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome", shown)

	acct, err := accounts.Find(ctx, f.db, "Navidrome")
	require.NoError(t, err)
	assert.False(t, acct.InSearch)

	_, err = picker.SetInSearch(ctx, "plex", true)
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	assert.Equal(t, []string{source.LocalKey + " out", f.navidrome + " out"}, told)
}

// TestStorePicker covers putting the music folders and a server in search or leaving them out in a
// database. The music folders are named local in any case, and the server by its name. A name that
// belongs to no source changes nothing.
func TestStorePicker(t *testing.T) {
	t.Parallel()

	f := newManagerFixture(t)
	ctx := t.Context()
	picker := NewStorePicker(f.db, f.cfg)

	shown, err := picker.SetInSearch(ctx, "Local", false)
	require.NoError(t, err)
	assert.Equal(t, accounts.LocalName, shown)

	on, err := settings.LocalSearch(ctx, f.cfg)
	require.NoError(t, err)
	assert.False(t, on)

	shown, err = picker.SetInSearch(ctx, "navidrome", false)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome", shown)

	acct, err := accounts.Find(ctx, f.db, "Navidrome")
	require.NoError(t, err)
	assert.False(t, acct.InSearch)

	_, err = picker.SetInSearch(ctx, "plex", true)
	require.ErrorIs(t, err, accounts.ErrNoAccount)
}
