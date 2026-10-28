// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// boardServerName is what the Sources board calls its Navidrome server.
const boardServerName = "Navidrome"

// The places of Subsonic's fields among the dialog's inputs, in every mode.
const (
	// urlField is the Server URL.
	urlField = iota
	// userField is the Username.
	userField
	// passwordField is the Password.
	passwordField
)

// deps returns the dialogs' dependencies over accts, with their calls run at once.
func deps(t *testing.T, accts Accounts) Deps {
	t.Helper()

	return Deps{Parent: t.Context(), Accounts: accts, Run: designtest.Run(t), Now: designtest.BoardNow}
}

// subsonicOver returns a manager whose Subsonic calls reach fake, and whose other kinds' calls
// reach a new fake of theirs.
func subsonicOver(t *testing.T, fake *designtest.Subsonic) *designtest.Accounts {
	t.Helper()

	accts := designtest.NewAccounts(t)
	accts.Subsonic = fake

	return accts
}

// jellyfinOver returns a manager whose Jellyfin calls reach fake, and whose other kinds' calls
// reach a new fake of theirs.
func jellyfinOver(t *testing.T, fake *designtest.Jellyfin) *designtest.Accounts {
	t.Helper()

	accts := designtest.NewAccounts(t)
	accts.Jellyfin = fake

	return accts
}

// plexOver returns a manager whose Plex calls reach fake, and whose other kinds' calls reach a
// new fake of theirs.
func plexOver(t *testing.T, fake *designtest.Plex) *designtest.Accounts {
	t.Helper()

	accts := designtest.NewAccounts(t)
	accts.Plex = fake

	return accts
}

// boardServer returns the Navidrome server the Sources board lists, with its address and user.
func boardServer() *signindialog.Source {
	return &signindialog.Source{Key: designtest.ServerKey, Name: boardServerName, URL: "https://music.home.lan", User: "nick"}
}

// typeInto types text into the dialog one key press at a time.
func typeInto(d *Dialog, text string) {
	for _, char := range text {
		d.Key(string(char), string(char))
	}
}

// filledDialog returns the dialog with the board's address, user and password typed in, over
// adder, with the focus on the password.
func filledDialog(t *testing.T, adder Accounts) *Dialog {
	t.Helper()

	d := New(deps(t, adder), Subsonic())

	typeInto(d, "https://music.home.lan")
	d.Key(keymap.Enter, "")
	typeInto(d, "nick")
	d.Key(keymap.NextFocus, "")
	d.Paste(designtest.BoardPassword)

	require.Equal(t, d.Control(signin.FieldPassword), d.focus.At)

	return d
}

// editDialog returns the Edit dialog of the board's Navidrome server with editor, its address
// and user filled in.
func editDialog(t *testing.T, editor Accounts) *Dialog {
	t.Helper()

	return NewEdit(deps(t, editor), Subsonic(), boardServer())
}
