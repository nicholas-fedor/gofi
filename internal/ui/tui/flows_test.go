// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// flowRig is a model wired to fake adders, at the full layout's size.
type flowRig struct {
	// model is the model.
	model *Model
	// adder records the servers added.
	adder *fakeAdder
	// setup records the folders and stations kept.
	setup *fakeSetup
	// log holds what the model logged.
	log *strings.Builder
}

// newFlowRig returns a 120x36 model over the local files and a server named Zed, with fake
// adders, whose first run shows when welcome is set.
func newFlowRig(t *testing.T, welcome bool) *flowRig {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	rig := &flowRig{model: nil, adder: newFakeAdder(), setup: newFakeSetup(), log: &strings.Builder{}}
	srcs := []Source{
		{
			Browser: listingBrowser(local.Name, 0, 0), Searcher: nil, Err: nil, Key: local.Name, Name: localName,
			Kind: local.Name, Status: StatusConnected, InSearch: true,
		},
		{
			Browser: listingBrowser("zed:9", 0, 0), Searcher: nil, Err: nil, Key: "zed:9", Name: "Zed",
			Kind: remote.KindSubsonic, Status: StatusConnected, InSearch: true,
		},
	}

	if welcome {
		srcs = srcs[:1]
	}

	rig.adder.conn = remote.Connection{
		Server: nil, Err: nil,
		Acct: accounts.Account{ID: 4, Kind: remote.KindSubsonic, Name: "Navidrome", Server: "navidrome", InSearch: true},
	}

	_, admin, _ := loggedSources(t, nil)
	rig.model = NewModel(t.Context(), mocks.NewMockControls(t), &Options{
		Sources: srcs, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.New(rig.log),
		Admin: admin, Adder: rig.adder, Setup: rig.setup, Welcome: welcome, Folder: "~/Music",
	})

	_, cmd := rig.model.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	drain(t, rig.model, cmd)

	return rig
}

// send hands msg to the model and runs every command it starts.
func (r *flowRig) send(t *testing.T, msg tea.Msg) {
	t.Helper()

	_, cmd := r.model.Update(msg)
	drain(t, r.model, cmd)
}

// TestAddSourceFlow covers n on the Sources view opening the add source menu, whose Navidrome /
// Subsonic entry opens the Add Navidrome / Subsonic dialog, which takes the keys the views bind,
// and adding the server through it: the server joins the
// sources between the local files and Zed with the album count its login gave, the dialog
// closes, and the password reaches only the adder.
func TestAddSourceFlow(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.send(t, keyRune('6'))
	rig.send(t, keyRune('n'))
	require.True(t, rig.model.view.adding.open)

	rig.send(t, keyRune('j'))
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	require.IsType(t, &subsonicDialog{}, rig.model.view.dialog)
	assert.False(t, rig.model.view.adding.open, "the menu closes as the dialog opens")

	rig.send(t, tea.PasteMsg{Content: "https://music.home.lan"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab})

	for _, char := range "q?n" {
		rig.send(t, keyRune(char))
	}

	assert.False(t, rig.model.view.help.open, "the dialog takes the help key")

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab})
	rig.send(t, tea.PasteMsg{Content: boardPassword})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})

	assert.Nil(t, rig.model.view.dialog, "the add closed the dialog")
	require.Len(t, rig.adder.forms, 1)
	assert.Equal(t, "q?n", rig.adder.forms[0].user)
	assert.Equal(t, boardPassword, rig.adder.forms[0].password.Reveal())

	keys := make([]string, 0, 3)
	for _, src := range rig.model.lineup.all() {
		keys = append(keys, src.Key)
	}

	assert.Equal(t, []string{local.Name, "navidrome:4", "zed:9"}, keys)

	total, ok := rig.model.lineup.total("navidrome:4")
	assert.True(t, ok)
	assert.Equal(t, menuServerCount, total)
	assert.Equal(t, "Navidrome", rig.model.view.lineup[1].name)
	assert.NotContains(t, rig.log.String(), boardPassword)
}

// TestAddSourceFlowFails covers an add that fails, which is logged without the password and
// leaves the sources as they were, and a server added after its dialog was canceled, which
// still joins the sources.
func TestAddSourceFlowFails(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.adder.addErr = fmt.Errorf("log in: %w", subsonic.ErrBadCredentials)

	rig.model.openAddSource()

	d, ok := rig.model.view.dialog.(*subsonicDialog)
	require.True(t, ok)

	d.url, d.user = newTextField("https://music.home.lan"), newTextField("nick")
	d.password.insert(boardPassword)
	d.focus.at = subsonicAddControl

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, flowStatus{text: wrongLoginCopy, tone: toneFailed}, d.status)
	assert.Len(t, rig.model.lineup.all(), 2)
	assert.Contains(t, rig.log.String(), "could not add the server")
	assert.NotContains(t, rig.log.String(), boardPassword)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Nil(t, rig.model.view.dialog)

	rig.send(t, serverAddedMsg{err: nil, conn: rig.adder.conn, albums: subsonic.TotalUnknown, gen: 1})
	assert.Len(t, rig.model.lineup.all(), 3)

	_, counted := rig.model.lineup.total("navidrome:4")
	assert.False(t, counted, "a server that counts nothing has no count yet")
}

// TestFlowDialogKeys covers ctrl+c quitting while a dialog shows, and a dialog not taking keys
// at the mini layout, which does not draw it, then taking them again once the window grows.
func TestFlowDialogKeys(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.model.openAddSource()

	_, cmd := rig.model.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	require.NotNil(t, cmd)
	assert.Equal(t, tea.QuitMsg{}, cmd())

	rig.send(t, tea.WindowSizeMsg{Width: 37, Height: 12})

	cmd, ok := rig.model.flowMsg(keyRune('x'))
	assert.False(t, ok)
	assert.Nil(t, cmd)

	_, ok = rig.model.flowMsg(tea.PasteMsg{Content: "x"})
	assert.False(t, ok)

	rig.send(t, tea.WindowSizeMsg{Width: 120, Height: 36})
	rig.send(t, keyRune('x'))

	d, _ := rig.model.view.dialog.(*subsonicDialog)
	assert.Equal(t, "x", d.url.text())
}

// TestOpenAddSourceWithoutAdder covers a model without an adder opening no dialog.
func TestOpenAddSourceWithoutAdder(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.model.opts.Adder = nil

	rig.model.openAddSource()
	assert.Nil(t, rig.model.view.dialog)

	rig.model.closeDialog()
	assert.Nil(t, rig.model.view.dialog)
}

// TestFailedStatus covers the failures the flows name in their own words, and the others
// shown as their error says with its first letter in capitals.
func TestFailedStatus(t *testing.T) {
	t.Parallel()

	// tests lists each failure with its status line.
	tests := []struct {
		err  error
		want string
	}{
		{err: fmt.Errorf("log in: %w", subsonic.ErrBadCredentials), want: wrongLoginCopy},
		{err: subsonic.ErrBadURL, want: badURLCopy},
		{err: fmt.Errorf("remove x: %w", errNoSecrets), want: noSecretsCopy},
		{err: secrets.ErrUnavailable, want: noSecretsCopy},
		{err: fmt.Errorf("open secrets: %w", errSecretsLocked), want: "The secrets file is locked"},
		{err: fmt.Errorf("use secrets file: %w", session.ErrPassphraseMismatch), want: "The passphrases do not match"},
		{err: fmt.Errorf("use secrets file: %w", secrets.ErrWrongPassphrase), want: "Wrong passphrase"},
		{err: errors.New("élan vital"), want: "Élan vital"},
	}

	for _, tt := range tests {
		assert.Equal(t, flowStatus{text: tt.want, tone: toneFailed}, failedStatus(tt.err), "%v", tt.err)
	}

	assert.Empty(t, capitalized(""))
}
