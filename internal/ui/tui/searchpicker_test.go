// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// TestSearchPicker covers putting the music folders, by local in any case, and a server, by its
// name, in search or leaving them out: each change tells the TUI the source's key, as the
// Sources view's i does, and a name no source has tells it nothing.
func TestSearchPicker(t *testing.T) {
	t.Parallel()

	f := newAdminFixture(t)
	ctx := t.Context()

	var sent []tea.Msg

	picker := searchPicker{accounts: f.admin, db: f.db, send: func(msg tea.Msg) { sent = append(sent, msg) }}

	shown, err := picker.SetInSearch(ctx, "LOCAL", false)
	require.NoError(t, err)
	assert.Equal(t, accounts.LocalName, shown)

	on, err := f.cfg.Bool(ctx, searchLocalKey)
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

	assert.Equal(t, []tea.Msg{
		sourcesview.SearchMsg{Err: nil, Key: sources.LocalKey, On: false},
		sourcesview.SearchMsg{Err: nil, Key: f.navidrome, On: false},
	}, sent)
}
