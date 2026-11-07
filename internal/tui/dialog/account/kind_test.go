// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// TestNamed covers finding a kind's declaration by the name the accounts manager gives it, among
// the kinds Kinds lists, and a kind the account dialog does not declare. Kinds lists them in the
// add source menu's order, with its names.
func TestNamed(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		accounts.KindSubsonic, accounts.KindJellyfin, accounts.KindPlex, accounts.KindSoundCloud,
		accounts.KindYouTube,
	} {
		kind, ok := Named(name)
		assert.True(t, ok, name)
		assert.Equal(t, name, kind.Name)
	}

	labels := make([]string, 0, len(Kinds()))
	for _, kind := range Kinds() {
		labels = append(labels, kind.Label)
	}

	assert.Equal(t, []string{"Jellyfin", "Navidrome / Subsonic", "Plex", "SoundCloud", "YouTube"}, labels,
		"the add source menu's names, in its board's order")

	_, ok := Named("radio")
	assert.False(t, ok, "a kind with no account dialog")
}

// TestOpensStore covers which kinds' add and edit open the secrets store first. A server's do,
// since its edit signs in again. Plex's do, since its rename offers Link again. SoundCloud's edit
// does not, since it renames alone. YouTube's add and edit do not, since they reach the store only
// for a Google sign-in.
func TestOpensStore(t *testing.T) {
	t.Parallel()

	for _, kind := range Kinds() {
		youTube := kind.Name == accounts.KindYouTube

		assert.Equal(t, !youTube, kind.AddOpensStore(), kind.Name)
		assert.Equal(t, kind.Name != accounts.KindSoundCloud && !youTube, kind.EditOpensStore(), kind.Name)
	}
}
