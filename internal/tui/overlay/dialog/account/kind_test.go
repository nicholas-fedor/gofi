// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestNamed covers finding a kind's declaration by the name the accounts manager gives it, among
// the kinds Kinds lists, and a kind the account dialog does not declare. Kinds lists them in the
// add source menu's order. Declared names them as the menu does: the label each kind declares, or
// the dialog's own copy, such as Navidrome / Subsonic.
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
	for _, kind := range Declared(accountstest.NewAccounts(t)) {
		labels = append(labels, kind.Label)
	}

	assert.Equal(t, []string{"Jellyfin", "Navidrome / Subsonic", "Plex", "SoundCloud", "YouTube"}, labels,
		"the add source menu's names, in its board's order")

	own := make([]string, 0, len(Kinds()))
	for _, kind := range Declared(nil) {
		own = append(own, kind.Label)
	}

	assert.Equal(t, []string{"", "Navidrome / Subsonic", "", "", ""}, own,
		"only the dialog's own copy names a kind no accounts declare")

	_, ok := Named("radio")
	assert.False(t, ok, "a kind with no account dialog")
}

// TestOpensStore covers which kinds' add and edit open the secrets store first, as each kind
// declares it once the dialog takes its declaration. A server's do, since its edit signs in again.
// Plex's do, since its rename offers Link again. SoundCloud's edit does not, since it renames
// alone. YouTube's add and edit do not, since they reach the store only for a Google sign-in.
func TestOpensStore(t *testing.T) {
	t.Parallel()

	deps := Deps{Accounts: accountstest.NewAccounts(t)}

	for _, kind := range Kinds() {
		youTube := kind.Name == accounts.KindYouTube
		declared := withDeclaration(deps.Accounts, kind)

		assert.Equal(t, !youTube, declared.Decl.AddOpensStore(), kind.Name)
		assert.Equal(t, kind.Name != accounts.KindSoundCloud && !youTube, declared.Decl.EditOpensStore(), kind.Name)
	}
}

// TestDeclare covers a kind taking what it declares of itself: the page each code shows alone on,
// the redirect address its header names, and its rules. A kind no accounts declare keeps its own.
func TestDeclare(t *testing.T) {
	t.Parallel()

	deps := Deps{Accounts: accountstest.NewAccounts(t)}

	plex := withDeclaration(deps.Accounts, Plex())
	assert.Equal(t, "https://plex.tv/link", plex.Methods[0].Code.Link)
	assert.True(t, plex.Decl.Renames)
	assert.Empty(t, Plex().Methods[0].Code.Link, "the static table stays as it is")

	soundCloud := withDeclaration(deps.Accounts, SoundCloud())
	assert.Equal(t, "http://127.0.0.1:8765/callback", soundCloud.Header.Value)

	jellyfin := withDeclaration(deps.Accounts, Jellyfin())
	assert.True(t, jellyfin.Decl.UserSignsIn)
	assert.Empty(t, jellyfin.Methods[0].Code.Link, "Quick Connect's code shows under its field")

	none := Deps{Accounts: nil}
	assert.Equal(t, Plex(), withDeclaration(none.Accounts, Plex()))
}
