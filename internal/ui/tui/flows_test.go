// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// flowRig is a model wired to fake adders, at the full layout's size.
type flowRig struct {
	// model is the model.
	model *Model
	// accts hands the sign-ins to the fake of each server's kind.
	accts *designtest.Accounts
	// adder records the Subsonic servers added.
	adder *designtest.Subsonic
	// setup records the folders kept.
	setup *fakeSetup
	// stations records the stations added.
	stations *designtest.Stations
	// admin answers the Sources view's reads and records its changes.
	admin *designtest.SourceAdmin
	// log holds what the model logged.
	log *strings.Builder
}

// newFlowRig returns a 120x36 model over the local files and a server named Zed, with fake
// adders, whose first run shows when welcome is set.
func newFlowRig(t *testing.T, welcome bool) *flowRig {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	accts := designtest.NewAccounts(t)
	rig := &flowRig{
		model: nil, accts: accts, adder: accts.Subsonic, setup: newFakeSetup(), stations: designtest.NewStations(),
		admin: designtest.NewSourceAdmin(), log: &strings.Builder{},
	}
	srcs := []source.Connection{
		{
			Browser: listingBrowser(source.LocalKey, 0, 0), Searcher: nil, Err: nil, Key: source.LocalKey, Name: localName,
			Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
		},
		{
			Browser: listingBrowser("zed:9", 0, 0), Searcher: nil, Err: nil, Key: "zed:9", Name: "Zed",
			Kind: accounts.KindSubsonic, Status: source.StatusConnected, InSearch: true,
		},
	}

	if welcome {
		srcs = srcs[:1]
	}

	rig.adder.Conn = designtest.ServerConn(accounts.KindSubsonic+":4", "Navidrome", accounts.KindSubsonic)

	rig.model = newModel(t.Context(), mocks.NewMockControls(t), &modelOptions{
		Sources: srcs, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.New(rig.log),
		Admin: rig.admin, SignIn: rig.accts, Setup: rig.setup, Welcome: welcome, Folder: "~/Music",
		Radio: RadioOptions{Stations: rig.stations, Listing: nil, Directory: nil, Picks: nil},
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

// TestFlowDialogKeys covers ctrl+c quitting while a dialog shows, and a dialog not taking keys
// at the mini layout, which does not draw it, then taking them again once the window grows.
func TestFlowDialogKeys(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.model.openAccountAdd(accountdialog.Subsonic())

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
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab})
	rig.send(t, tea.PasteMsg{Content: "nick"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab})
	rig.send(t, tea.PasteMsg{Content: designtest.BoardPassword})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})

	require.Len(t, rig.adder.Forms, 1)
	assert.Equal(t, "x", rig.adder.Forms[0].URL, "the dialog took the key")
}
