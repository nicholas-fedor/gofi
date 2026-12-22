// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package fields

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// subsonic returns the fields of Navidrome / Subsonic, the address, user, password, and API key,
// with the address and user filled in from the boards' server.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - Set: the fields.
//   - kind.Kind: the kind they belong to.
func subsonic(t *testing.T) (Set, kind.Kind) {
	t.Helper()

	k, named := kind.Named(accounts.KindSubsonic)
	require.True(t, named)
	set := New(k.Fields())
	set.Fill(&ask.Source{Key: "subsonic:1", Name: "Navidrome", URL: "https://music.home.lan", User: "nick"})

	return set, k
}

// TestNew covers the fields as a dialog opens. They are empty, with a secret masked unless it shows
// as it is typed. A field the kind has not has no input.
func TestNew(t *testing.T) {
	t.Parallel()

	soundCloud, named := kind.Named(accounts.KindSoundCloud)
	require.True(t, named)
	set := New(soundCloud.Fields())
	assert.True(t, set.Input(signin.FieldClientID).Empty())
	assert.False(t, designtest.Masks(t, set.Input(signin.FieldClientID)), "the client ID shows as it is typed")
	assert.True(t, designtest.Masks(t, set.Input(signin.FieldClientSecret)))
	assert.Nil(t, set.Input(signin.FieldURL))
}

// TestNewValues covers fields that open with what they declare, which a secret never does.
func TestNewValues(t *testing.T) {
	t.Parallel()

	set := New([]kind.Field{
		{Name: "genre", Label: "Genre", What: "", Secret: false, Visible: false, Address: false, Value: "Jazz"},
		{Name: "token", Label: "Token", What: "", Secret: true, Visible: true, Address: false, Value: "kept"},
	})

	assert.Equal(t, "Jazz", set.Input("genre").Text())
	assert.True(t, set.Input("token").Empty(), "a secret opens empty")
}

// TestFill covers a source's address and user going into their fields, and the secrets left empty.
func TestFill(t *testing.T) {
	t.Parallel()

	set, _ := subsonic(t)
	assert.Equal(t, "https://music.home.lan", set.Input(signin.FieldURL).Text())
	assert.Equal(t, "nick", set.Input(signin.FieldUser).Text())
	assert.True(t, set.Input(signin.FieldPassword).Empty())
}

// TestFilled covers what the fields shown give a sign-in. That is the text and the secrets apart,
// or the first empty field the dialog needs.
//
// An empty field it does not need gives an empty value.
func TestFilled(t *testing.T) {
	t.Parallel()

	set, k := subsonic(t)
	shown := k.Methods[0].Fields

	in, missing := set.Filled(shown, func(*kind.Field) bool { return true })
	assert.Nil(t, in)
	assert.Equal(t, "password", missing)

	in, missing = set.Filled(shown, func(field *kind.Field) bool { return !field.Secret })
	require.NotNil(t, in)
	assert.Empty(t, missing)
	assert.Equal(t, map[string]string{signin.FieldURL: "https://music.home.lan", signin.FieldUser: "nick"}, in.Text)
	assert.True(t, in.Secrets[signin.FieldPassword].Empty())

	set.Input(signin.FieldPassword).Insert("secret")
	assert.True(t, set.SecretGiven(shown))

	in, _ = set.Filled(shown, func(*kind.Field) bool { return true })
	require.NotNil(t, in)
	assert.Equal(t, "secret", in.Secrets[signin.FieldPassword].Reveal())
}

// TestGiven covers what a method that waits on a code gives, which is its fields as text, or the
// first one left empty.
func TestGiven(t *testing.T) {
	t.Parallel()

	k, named := kind.Named(accounts.KindJellyfin)
	require.True(t, named)
	set := New(k.Fields())

	in, missing := set.Given(k.Methods[0].Fields)
	assert.Nil(t, in)
	assert.Equal(t, "server URL", missing)

	set.Input(signin.FieldURL).Insert("https://jellyfin.home.lan")

	in, missing = set.Given(k.Methods[0].Fields)
	require.NotNil(t, in)
	assert.Empty(t, missing)
	assert.Equal(t, map[string]string{signin.FieldURL: "https://jellyfin.home.lan"}, in.Text)
	assert.Nil(t, in.Secrets)
}

// TestWipe covers wiping the secrets. A call takes every one, and a switch to another method wipes
// those the method leaves out. The plain fields stay.
func TestWipe(t *testing.T) {
	t.Parallel()

	set, k := subsonic(t)
	set.Input(signin.FieldPassword).Insert("secret")
	set.Input(signin.FieldAPIKey).Insert("key")

	set.WipeHidden(k.Methods[1].Fields)
	assert.True(t, set.Input(signin.FieldPassword).Empty(), "the API key method shows no password")
	assert.Equal(t, "key", set.Input(signin.FieldAPIKey).Text())
	assert.False(t, set.SecretGiven(k.Methods[0].Fields))

	set.Wipe()
	assert.True(t, set.Input(signin.FieldAPIKey).Empty())
	assert.Equal(t, "nick", set.Input(signin.FieldUser).Text())
}
