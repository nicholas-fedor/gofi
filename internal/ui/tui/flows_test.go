// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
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
		Listed: srcs, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.New(rig.log),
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

// TestFlowDialogKeys covers ctrl+c quitting while a dialog shows. It also covers a dialog not
// taking keys at the mini layout, which does not draw it, then taking them again once the window
// grows.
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

// TestWarnFailed covers the log of a failed add, sign-in or edit: a call its dialog stopped as
// it closed is not logged, and any other failure is.
func TestWarnFailed(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)

	assert.Nil(t, rig.model.landServer(&signin.ServerAddedMsg{Err: context.Canceled, Albums: signin.NoCount}))
	assert.NotContains(t, rig.log.String(), "could not add the source")

	assert.Nil(t, rig.model.landEdit(&signin.SourceEditedMsg{Err: errors.New("disk full")}))
	assert.Contains(t, rig.log.String(), "could not edit the source")
}

// TestYouTubeFitsCompact covers the dialog in the compact layout at 80x24, whose 15 rows are
// shorter than it. The dialog leaves out its blank rows first, as in a short area of the full
// layout. So the status line, every way, the fields and the buttons still show inside its borders,
// on the form and on the code step.
func TestYouTubeFitsCompact(t *testing.T) {
	t.Parallel()

	require.Equal(t, 22, dialogArea(120, 28).Height)
	require.Equal(t, 15, dialogArea(80, 24).Height)

	rig, _ := youtubeRig(t)
	drain(t, rig.model, rig.model.resize(80, 24))
	drain(t, rig.model, rig.model.openAccountAdd(accountdialog.YouTube()))

	plain := rig.model.frame().Plain()
	for _, text := range []string{
		"╭─ Add YouTube", "✓ yt-dlp", "Browser cookies", "Plays and lists Watch later and History.",
		"Google account", "Lists your playlists through the API.", signin.ClientIDCopy,
		"Cancel    Add source",
		"╰──────────────────────────────────────────────────────────────╯",
	} {
		assert.Contains(t, plain, text)
	}

	pal := designtest.Palette(t)
	code := canvas.New(signin.CodeWidth, 10, pal.Base)
	dialog.DrawFitted(code, &layout.Rect{Col: 0, Row: 0, Width: signin.CodeWidth, Height: 10}, youtubeCodeBoard(t), pal)

	for _, text := range []string{"Go to", "GQVQ-JKEC", "Waiting for approval", signin.CopyLinkCopy, "╰──"} {
		assert.Contains(t, code.Plain(), text)
	}
}

// TestYouTubeMenuOverShortArea covers the menu of a dialog fitted to a short area. It hangs from
// the picker as the fitted box shows it and keeps to the area. The menu of a dialog whose picker
// row the area leaves out does not show.
func TestYouTubeMenuOverShortArea(t *testing.T) {
	t.Parallel()

	pal := designtest.Palette(t)
	d := browserMenuBoard(t)
	area := dialogArea(120, 26)

	cv := canvas.New(120, 26, pal.Base)
	dialog.DrawFitted(cv, &area, d, pal)

	lines := strings.Split(cv.Plain(), "\n")
	box, ok := dialog.Box(cv)
	require.True(t, ok)

	entry := -1

	for row, line := range lines {
		if strings.Contains(line, "│ Whale     │") {
			entry = row
		}
	}

	require.GreaterOrEqual(t, entry, 0, "the menu shows")
	assert.Less(t, entry, area.Row+area.Height)
	assert.GreaterOrEqual(t, box.Height, 0)

	gone := canvas.New(120, 36, pal.Base)
	tall := dialogArea(120, 36)
	d.DrawOver(gone, &tall, &layout.Rect{Col: 28, Row: 0, Width: dialog.FormWidth, Height: 3}, pal)
	assert.NotContains(t, gone.Plain(), "Whale")
}
