// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package kind

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
)

// TestNamed covers finding a kind's declaration by the name the accounts manager gives it, among
// the kinds the account dialog serves, and a kind the account dialog does not declare. Declared
// lists the kinds in the order of the menu that adds a source, each under the name the menu shows.
// That name is the label the kind declares, or the dialog's own copy, such as Navidrome / Subsonic.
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

	labels := make([]string, 0, len(served()))
	for _, kind := range Declared(accountstest.NewAccounts(t)) {
		labels = append(labels, kind.Label)
	}

	assert.Equal(t, []string{"Jellyfin", "Navidrome / Subsonic", "Plex", "SoundCloud", "YouTube"}, labels,
		"the add source menu's names, in its board's order")

	own := make([]string, 0, len(served()))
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

	accts := accountstest.NewAccounts(t)

	for _, kind := range served() {
		youTube := kind.Name == accounts.KindYouTube
		declared := Declare(accts, kind)

		assert.Equal(t, !youTube, declared.Decl.AddOpensStore(), kind.Name)
		assert.Equal(t, kind.Name != accounts.KindSoundCloud && !youTube, declared.Decl.EditOpensStore(), kind.Name)
	}
}

// TestDeclare covers a kind taking what it declares of itself: the page each code shows alone on,
// the redirect address its header names, and its rules. A kind declared with no accounts is left
// as it is.
func TestDeclare(t *testing.T) {
	t.Parallel()

	accts := accountstest.NewAccounts(t)

	declaredPlex := Declare(accts, plex())
	assert.Equal(t, "https://plex.tv/link", declaredPlex.Methods[0].Code.Link)
	assert.True(t, declaredPlex.Decl.Renames)
	assert.Empty(t, plex().Methods[0].Code.Link, "the static table stays as it is")

	declaredSoundCloud := Declare(accts, soundCloud())
	assert.Equal(t, "http://127.0.0.1:8765/callback", declaredSoundCloud.Header.Value)

	declaredJellyfin := Declare(accts, jellyfin())
	assert.True(t, declaredJellyfin.Decl.UserSignsIn)
	assert.Empty(t, declaredJellyfin.Methods[0].Code.Link, "Quick Connect's code shows under its field")

	assert.Equal(t, plex(), Declare(nil, plex()))
}

// TestRule covers a kind taking which fields are secret from the rules of its methods. A field the
// rules name takes their word, one they leave out stays as declared, and the kind it came from is
// left as it was.
func TestRule(t *testing.T) {
	t.Parallel()

	declared := soundCloud()
	ruled := Rule(declared, []signin.Method{{
		Name: signin.MethodApp, Label: "", Page: "", Redirect: "",
		Fields: []signin.Field{{
			Name: signin.FieldClientSecret, Label: "", Secret: false, Optional: false, EditRequired: false, Kept: false,
		}},
	}})

	assert.True(t, ruled.Methods[0].Fields[0].Secret, "the client ID the rules leave out stays secret")
	assert.False(t, ruled.Methods[0].Fields[1].Secret, "the client secret takes the rules' word")
	assert.True(t, declared.Methods[0].Fields[1].Secret, "the declaration stays as it was")
	assert.Equal(t, declared, Rule(declared, nil), "no rules leave the kind as it is")
}
