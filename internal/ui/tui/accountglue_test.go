// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// subsonicWith returns the Add Navidrome / Subsonic dialog its board shows, with the address
// given, through the keys and clicks a user would give it: the server's address and user filled
// in, the twelve characters of the password typed, a test that connected to Navidrome 0.58 with
// 2,104 albums, and the focus on the control given, by the name [accountdialog.Dialog.Control]
// takes.
func subsonicWith(t *testing.T, address, focus string) *accountdialog.Dialog {
	t.Helper()

	d := accountdialog.New(accountdialog.Deps{Accounts: designtest.NewSubsonic(), Run: testRun(t)},
		accountdialog.Subsonic())

	d.Paste(address)
	d.Click(d.Control(signin.FieldUser))
	d.Paste("nick")
	d.Click(d.Control(signin.FieldPassword))
	d.Paste(designtest.BoardPassword)

	test, _ := d.Click(d.Control(accountdialog.TestControl))
	require.NotNil(t, test)

	_, _, ok := d.Land(test())
	require.True(t, ok)

	d.Click(d.Control(focus))

	return d
}

// subsonicBoard returns the Add Navidrome / Subsonic dialog its board shows: the server's
// address and user filled in, the twelve characters of the password typed with the focus on
// it, and a test that connected to Navidrome 0.58 with 2,104 albums.
func subsonicBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	return subsonicWith(t, "https://music.home.lan", signin.FieldPassword)
}

// TestAddSourceFlow covers n on the Sources view opening the add source menu, whose Navidrome /
// Subsonic entry opens the Add Navidrome / Subsonic dialog, which takes the keys the views bind,
// and adding the server through it: the server joins the
// sources between the local files and Zed with the album count its login gave, the dialog
// closes, and the password reaches only the adder.
func TestAddSourceFlow(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.send(t, tabPress(tabSources))
	rig.send(t, keyRune('n'))
	require.True(t, rig.model.view.sources.MenuOpen())

	rig.send(t, keyRune('j'))
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)
	assert.False(t, rig.model.view.sources.MenuOpen(), "the menu closes as the dialog opens")

	rig.send(t, tea.PasteMsg{Content: "https://music.home.lan"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab})

	for _, char := range "q?n" {
		rig.send(t, keyRune(char))
	}

	assert.False(t, rig.model.view.help.Open, "the dialog takes the help key")

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab})
	rig.send(t, tea.PasteMsg{Content: designtest.BoardPassword})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.Nil(t, rig.model.view.dialog, "the add closed the dialog")
	require.Len(t, rig.adder.Forms, 1)
	assert.Equal(t, "q?n", rig.adder.Forms[0].User)
	assert.Equal(t, designtest.BoardPassword, rig.adder.Forms[0].Password.Reveal())

	keys := make([]string, 0, 3)
	for _, src := range rig.model.lineup.all() {
		keys = append(keys, src.Key)
	}

	assert.Equal(t, []string{source.LocalKey, "subsonic:4", "zed:9"}, keys)

	total, ok := rig.model.lineup.total("subsonic:4")
	assert.True(t, ok)
	assert.Equal(t, menuServerCount, total)
	assert.Equal(t, "Navidrome", rig.model.view.lineup[1].name)
	assert.NotContains(t, rig.log.String(), designtest.BoardPassword)
}

// TestAddSourceFlowFails covers an add that fails, which is logged without the password and
// leaves the sources as they were, and a server added after its dialog was canceled, which
// still joins the sources.
func TestAddSourceFlowFails(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.adder.AddErr = fmt.Errorf("log in: %w", subsonic.ErrBadCredentials)

	rig.model.openAccountAdd(accountdialog.Subsonic())

	d, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)

	rig.send(t, tea.PasteMsg{Content: "https://music.home.lan"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab})
	rig.send(t, tea.PasteMsg{Content: "nick"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab})
	rig.send(t, tea.PasteMsg{Content: designtest.BoardPassword})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, form.Status{Text: "Wrong username or password", Tone: form.ToneFailed}, d.Status())
	assert.Len(t, rig.model.lineup.all(), 2)
	assert.Contains(t, rig.log.String(), "could not add the server")
	assert.NotContains(t, rig.log.String(), designtest.BoardPassword)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Nil(t, rig.model.view.dialog)

	rig.send(t, signindialog.ServerAddedMsg{Err: nil, Conn: rig.adder.Conn, Albums: subsonic.TotalUnknown, Gen: 1})
	assert.Len(t, rig.model.lineup.all(), 3)

	_, counted := rig.model.lineup.total("subsonic:4")
	assert.False(t, counted, "a server that counts nothing has no count yet")
}

// TestOpenAddSourceWithoutAdder covers a model without an adder opening no dialog.
func TestOpenAddSourceWithoutAdder(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.model.opts.SignIn = nil

	rig.model.openAccountAdd(accountdialog.Subsonic())
	assert.Nil(t, rig.model.view.dialog)

	rig.model.closeDialog()
	assert.Nil(t, rig.model.view.dialog)
}

// jellyfinBoard returns the Add Jellyfin dialog its Quick Connect board shows: the server's
// address, and the code waiting for approval, with the focus on Use password.
func jellyfinBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	adder := designtest.NewJellyfin(t)
	adder.Hold = true

	d := accountdialog.New(accountdialog.Deps{Parent: t.Context(), Accounts: adder, Run: testRun(t)},
		accountdialog.Jellyfin())
	d.Paste(designtest.BoardJellyfinURL)

	start, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, start)

	_, _, ok := d.Land(start())
	require.True(t, ok)
	require.Contains(t, drawnDialog(t, d), "4 8 2 1 9 3", "the code shows")

	d.Key(keymap.NextFocus, "")

	t.Cleanup(d.Release)

	return d
}

// TestOpenJellyfin covers the Add Jellyfin dialog opening over the model's adder, and a model
// with nothing to add Jellyfin servers with opening nothing.
func TestOpenJellyfin(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)

	rig.model.openAccountAdd(accountdialog.Jellyfin())
	assert.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)

	rig.model.closeDialog()
	rig.model.opts.SignIn = nil

	rig.model.openAccountAdd(accountdialog.Jellyfin())
	assert.Nil(t, rig.model.view.dialog)
}
