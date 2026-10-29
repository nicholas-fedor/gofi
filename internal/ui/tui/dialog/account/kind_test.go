// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// TestNamed covers finding a kind's declaration by the name the accounts manager gives it, among
// the kinds Kinds lists, and a kind the account dialog does not declare.
func TestNamed(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		accounts.KindSubsonic, accounts.KindJellyfin, accounts.KindPlex, accounts.KindSoundCloud,
	} {
		kind, ok := Named(name)
		assert.True(t, ok, name)
		assert.Equal(t, name, kind.Name)
	}

	assert.Len(t, Kinds(), 4)

	_, ok := Named(accounts.KindYouTube)
	assert.False(t, ok, "YouTube has a dialog of its own")
}

// TestEditsCredentials covers which kinds' edits reach the secrets store: a server's, whose
// edit signs in again, and Plex's, whose rename offers Link again, but not SoundCloud's, which
// renames alone.
func TestEditsCredentials(t *testing.T) {
	t.Parallel()

	for _, kind := range Kinds() {
		assert.Equal(t, kind.Name != accounts.KindSoundCloud, kind.EditsCredentials(), kind.Name)
	}
}
