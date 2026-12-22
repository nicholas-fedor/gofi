// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	gofiaccounts "github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/call"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// boardServerName is what the Sources board calls its Navidrome server.
const boardServerName = "Navidrome"

// The sign-in names of Subsonic's fields, by which the dialog's inputs hold them in every mode.
const (
	// urlField is the Server URL.
	urlField = signin.FieldURL
	// userField is the Username.
	userField = signin.FieldUser
	// passwordField holds the user's password.
	passwordField = signin.FieldPassword
)

// declaring is the accounts a dialog test gives, which declare each kind as its driver does. Every
// other call goes to the test's accounts, which a test that calls none may leave nil.
type declaring struct {
	call.Accounts
}

// Declaration returns what the driver of kind declares of it.
//
// Parameters:
//   - kind: the kind.
//
// Returns:
//   - gofiaccounts.Declaration: the declaration.
//   - error: the failure for a kind without a driver.
func (declaring) Declaration(kind string) (gofiaccounts.Declaration, error) {
	return (&accounts.Accounts{}).Declaration(kind)
}

// deps returns the dialogs' dependencies over the accounts passed in, with their calls run at once.
// The kinds the dialogs open on are declared as their drivers declare them, even when the test
// gives no accounts.
//
// Parameters:
//   - t: the test.
//   - accts: the accounts the dialogs call.
//
// Returns:
//   - Deps: the dependencies.
func deps(t *testing.T, accts call.Accounts) Deps {
	t.Helper()

	return Deps{
		Parent: t.Context(), Accounts: declaring{Accounts: accts}, Logins: nil, Tools: nil,
		Run: designtest.Run(t), Now: library.BoardNow,
	}
}

// named returns the declaration of a kind by the name the accounts manager gives it.
//
// Parameters:
//   - t: the test.
//   - name: the kind's name.
//
// Returns:
//   - kind.Kind: the declaration.
func named(t *testing.T, name string) kind.Kind {
	t.Helper()

	declared, ok := kind.Named(name)
	require.True(t, ok, name)

	return declared
}

// subsonicOver returns a manager that sends its Subsonic calls to the fake passed in, and each
// other kind's calls to a new fake of that kind.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//
// Returns:
//   - *accounts.Accounts: the manager.
func subsonicOver(t *testing.T, fake *accounts.Subsonic) *accounts.Accounts {
	t.Helper()

	accts := accounts.NewAccounts(t)
	accts.Subsonic = fake

	return accts
}

// jellyfinOver returns a manager that sends its Jellyfin calls to the fake passed in, and each
// other kind's calls to a new fake of that kind.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//
// Returns:
//   - *accounts.Accounts: the manager.
func jellyfinOver(t *testing.T, fake *accounts.Jellyfin) *accounts.Accounts {
	t.Helper()

	accts := accounts.NewAccounts(t)
	accts.Jellyfin = fake

	return accts
}

// plexOver returns a manager that sends its Plex calls to the fake passed in, and each other kind's
// calls to a new fake of that kind.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//
// Returns:
//   - *accounts.Accounts: the manager.
func plexOver(t *testing.T, fake *accounts.Plex) *accounts.Accounts {
	t.Helper()

	accts := accounts.NewAccounts(t)
	accts.Plex = fake

	return accts
}

// soundcloudOver returns a manager that sends its SoundCloud calls to the fake passed in, and each
// other kind's calls to a new fake of that kind.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//
// Returns:
//   - *accounts.Accounts: the manager.
func soundcloudOver(t *testing.T, fake *accounts.SoundCloud) *accounts.Accounts {
	t.Helper()

	accts := accounts.NewAccounts(t)
	accts.SoundCloud = fake

	return accts
}

// newSoundCloud returns a fake SoundCloud that adds the boards' source.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *accounts.SoundCloud: the fake.
func newSoundCloud(t *testing.T) *accounts.SoundCloud {
	t.Helper()

	return accounts.NewSoundCloud(t, &source.Connection{Key: accounts.SoundCloudKey})
}

// boardSoundCloud returns the boards' SoundCloud source, by key and name.
//
// Returns:
//   - *ask.Source: the source.
func boardSoundCloud() *ask.Source {
	return &ask.Source{Key: accounts.SoundCloudKey, Name: "SoundCloud", URL: "", User: "", Method: ""}
}

// soundcloudForm returns Add SoundCloud over fake with the fake's app typed in and the focus on
// the client secret.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//
// Returns:
//   - *Dialog: the dialog.
func soundcloudForm(t *testing.T, fake *accounts.SoundCloud) *Dialog {
	t.Helper()

	d := New(deps(t, soundcloudOver(t, fake)), named(t, gofiaccounts.KindSoundCloud))
	t.Cleanup(d.Release)

	d.Paste(soundcloudtest.ClientID)
	d.Key(keymap.NextFocus, "")
	d.Paste(soundcloudtest.ClientSecret)

	return d
}

// soundcloudStarted returns Add SoundCloud over fake with its sign-in started and waiting for the
// browser, and the wait's command, which the test runs when it chooses.
//
// Parameters:
//   - t: the test.
//   - fake: the fake.
//
// Returns:
//   - *Dialog: the dialog.
//   - tea.Cmd: the wait's command.
func soundcloudStarted(t *testing.T, fake *accounts.SoundCloud) (*Dialog, tea.Cmd) {
	t.Helper()

	d := soundcloudForm(t, fake)

	start, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, start)

	wait, closed, ok := d.Land(start())
	require.True(t, ok)
	require.False(t, closed)
	require.NotNil(t, wait)
	require.True(t, d.paste.Shown())

	return d, wait
}

// boardServer returns the Navidrome server the Sources board lists, with its address and user,
// which signs in with a password.
//
// Returns:
//   - *ask.Source: the server.
func boardServer() *ask.Source {
	return &ask.Source{
		Key: designtest.ServerKey, Name: boardServerName, URL: "https://music.home.lan", User: "nick",
		Method: signin.MethodPassword,
	}
}

// typeInto types text into the dialog one key press at a time.
//
// Parameters:
//   - d: the dialog.
//   - text: the text.
func typeInto(d *Dialog, text string) {
	for _, char := range text {
		d.Key(string(char), string(char))
	}
}

// filledDialog returns the dialog with the board's address, user, and password typed in, over
// adder, with the focus on the password.
//
// Parameters:
//   - t: the test.
//   - adder: the accounts the dialog calls.
//
// Returns:
//   - *Dialog: the dialog.
func filledDialog(t *testing.T, adder call.Accounts) *Dialog {
	t.Helper()

	d := New(deps(t, adder), named(t, gofiaccounts.KindSubsonic))

	typeInto(d, "https://music.home.lan")
	d.Key(keymap.Enter, "")
	typeInto(d, "nick")
	d.Key(keymap.NextFocus, "")
	d.Paste(designtest.BoardPassword)

	require.Equal(t, d.control(signin.FieldPassword), d.focus.At)

	return d
}

// editDialog returns the Edit dialog of the board's Navidrome server with editor, its address and
// user filled in.
//
// Parameters:
//   - t: the test.
//   - editor: the accounts the dialog calls.
//
// Returns:
//   - *Dialog: the dialog.
func editDialog(t *testing.T, editor call.Accounts) *Dialog {
	t.Helper()

	return newEdit(deps(t, editor), named(t, gofiaccounts.KindSubsonic), boardServer())
}
