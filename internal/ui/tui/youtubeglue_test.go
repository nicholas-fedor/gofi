// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/keyring"
	plexdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	youtubedialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/youtube"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// youtubeRig returns a flow rig whose model adds YouTube sources through a fake adder.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *flowRig: the rig.
//   - *designtest.YouTube[roster.Source]: the adder.
func youtubeRig(t *testing.T) (*flowRig, *designtest.YouTube[source.Connection]) {
	t.Helper()

	rig := newFlowRig(t, false)
	adder := newFakeYouTube(t)
	rig.model.opts.YouTube = adder

	return rig, adder
}

// TestAddYouTubeFlow covers adding YouTube from the Sources view: the add source menu's YouTube
// entry opens the dialog, which checks yt-dlp, Add source adds the source with no account, the
// dialog closes, and the source joins the sources and is tested at once.
func TestAddYouTubeFlow(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	tested := &designtest.TestedServer{Err: nil, Tests: 0}
	adder.Source.Searcher = tested

	rig.send(t, tabPress(tabSources))
	rig.send(t, keyRune('n'))

	for range 4 {
		rig.send(t, keyRune('j'))
	}

	rig.send(t, keyCode(tea.KeyEnter))

	add, ok := rig.model.view.dialog.(*youtubedialog.Dialog[source.Connection])
	require.True(t, ok)
	assert.Contains(t, drawnDialog(t, add), "✓ yt-dlp", "the check landed")

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	rig.send(t, keyCode(tea.KeyEnter))

	assert.Nil(t, rig.model.view.dialog, "the add closed the dialog")

	src, ok := rig.model.lineup.byKey(boardYouTubeKey)
	require.True(t, ok, "the source joined the sources")
	assert.Equal(t, youtube.Name, src.Name)
	assert.Equal(t, source.StatusConnected, src.Status, "the test answered")
	assert.Equal(t, 1, tested.Tests)
	assert.Equal(t, "probe\nanonymous", adder.Called())
}

// TestYouTubeSignInFlow covers Sign in on a YouTube card of a Google account: the sign-in opens
// once the secrets store is open, asks Google for a code with the source's client, and the
// approved sign-in puts the source built anew in the old one's place and tests it.
func TestYouTubeSignInFlow(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	// The source is connected, so no sign-in toast waits out its timer in the drain.
	old := source.Connection{
		Key: boardYouTubeKey, Name: youtube.Name, Kind: accounts.KindYouTube, Status: source.StatusConnected, InSearch: true,
		Searcher: &designtest.TestedServer{Err: nil, Tests: 0},
	}
	rig.model.lineup.add(&old)

	renewed := &designtest.TestedServer{Err: nil, Tests: 0}
	adder.Source = source.Connection{
		Key: boardYouTubeKey, Name: youtube.Name, Kind: accounts.KindYouTube, Status: source.StatusUnchecked,
		InSearch: true, Searcher: renewed,
	}

	_, cmd := rig.model.Update(signin.AgainMsg{Key: boardYouTubeKey})

	again, ok := rig.model.view.dialog.(*youtubedialog.Dialog[source.Connection])
	require.True(t, ok, "Sign in opens the Google sign-in")
	assert.Contains(t, drawnDialog(t, again), "Sign in to YouTube")

	drain(t, rig.model, cmd)

	assert.Nil(t, rig.model.view.dialog, "the sign-in closed the dialog")

	src, ok := rig.model.lineup.byKey(boardYouTubeKey)
	require.True(t, ok)
	assert.Same(t, renewed, src.Searcher, "the source built anew took the old one's place")
	assert.Equal(t, 1, renewed.Tests)
	assert.Equal(t, "again "+boardYouTubeKey+"\nrelink "+boardYouTubeKey, adder.Called())
}

// TestYouTubeKeyringFlow covers a Google account's add while no keyring answers: the No keyring
// available dialog opens in the dialog's place with the form, but the client secret, and its
// retry, once a keyring answers, opens the dialog again on both rows with the client ID it had,
// and the client secret to type again.
func TestYouTubeKeyringFlow(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	adder.StartErr = fmt.Errorf("open secrets: %w", secrets.ErrUnavailable)

	drain(t, rig.model, rig.model.openYouTube(youtube.ModeBoth))

	_, ok := rig.model.view.dialog.(*youtubedialog.Dialog[source.Connection])
	require.True(t, ok)

	rig.send(t, tea.PasteMsg{Content: designtest.BoardClientID})
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, tea.PasteMsg{Content: designtest.BoardClientSecret})
	rig.send(t, keyCode(tea.KeyEnter))

	keyring, ok := rig.model.view.dialog.(*keyringdialog.Dialog[serverFlow])
	require.True(t, ok, "the keyring dialog takes the dialog's place")
	assert.Equal(t, flowYouTubeGoogle, keyring.Flow().kind)
	assert.Equal(t, keyringdialog.FileControl, keyring.Choice(), "the secrets file is chosen")
	require.NotNil(t, keyring.Flow().form)
	assert.NotContains(t, fmt.Sprintf("%v %+v %#v", keyring.Flow().form, *keyring.Flow().form, keyring.Flow().form),
		designtest.BoardClientSecret, "the flow keeps no client secret")

	drain(t, rig.model, rig.model.openServerFlow(keyring.Flow()))

	again, ok := rig.model.view.dialog.(*youtubedialog.Dialog[source.Connection])
	require.True(t, ok)
	assert.Equal(t, youtube.ModeBoth, again.Mode())

	shown := drawnDialog(t, again)
	assert.Contains(t, shown, designtest.BoardClientID[:20], "the client ID it had")
	assert.Contains(t, shown, status.MissingCopy+signin.ClientSecretWhat)
}

// TestLandYouTube covers the outcomes the model takes in whatever dialog shows: a failed add is
// logged, and a wait the dialog stopped is not.
func TestLandYouTube(t *testing.T) {
	t.Parallel()

	rig, _ := youtubeRig(t)

	assert.Nil(t, rig.model.landYouTube(&youtubedialog.AddedMsg[source.Connection]{Err: context.Canceled}))
	assert.NotContains(t, rig.log.String(), "could not save the YouTube source")

	assert.Nil(t, rig.model.landYouTube(&youtubedialog.AddedMsg[source.Connection]{Err: errors.New("disk full")}))
	assert.Contains(t, rig.log.String(), "could not save the YouTube source")

	none := &Model{opts: modelOptions{YouTube: nil}}
	assert.Nil(t, none.openYouTube(youtube.ModeNone), "a model with nothing to add YouTube with opens nothing")
	assert.Nil(t, none.openYouTubeSignIn(&source.Connection{}))
}

// landCookiesLogin has the Sources view of a rig read the details of the YouTube source of the
// Edit YouTube board, which reads Brave's cookies and keeps no Google account.
func landCookiesLogin(t *testing.T, rig *flowRig) {
	t.Helper()

	rig.admin.Listed = []accounts.Account{designtest.YouTubeCookiesAccount()}
	rig.send(t, rig.model.view.sources.Open()())
}

// TestOpenYouTubeEditGoogle covers the Edit dialog that opens again once the secrets store a new
// Google account goes to is open: the source's own rows checked, the Google account row checked
// beside them with the focus in the Client ID field, and nothing for a source the sources do not list.
func TestOpenYouTubeEditGoogle(t *testing.T) {
	t.Parallel()

	rig, _ := youtubeRig(t)
	rig.model.lineup.add(&source.Connection{Key: boardYouTubeKey, Name: youtube.Name, Kind: accounts.KindYouTube})
	landCookiesLogin(t, rig)

	assert.Nil(t, rig.model.openServerFlow(serverFlow{key: "youtube:99", kind: flowEditYouTubeGoogle}))
	assert.Nil(t, rig.model.view.dialog)

	assert.NotNil(t, rig.model.openServerFlow(serverFlow{key: boardYouTubeKey, kind: flowEditYouTubeGoogle}))

	d, ok := rig.model.view.dialog.(*youtubedialog.Dialog[source.Connection])
	require.True(t, ok)
	assert.Contains(t, drawnDialog(t, d), "Edit YouTube")
	assert.Equal(t, youtube.ModeBoth, d.Mode())

	rig.model.closeDialog()
}

// TestOpenYouTubeEdit covers the model opening the Edit YouTube dialog of a source with how its
// card says it signs in, and opening nothing without a YouTube adder.
func TestOpenYouTubeEdit(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	src := source.Connection{Key: boardYouTubeKey, Name: youtube.Name}

	assert.Nil(t, rig.model.openYouTubeEdit(&src))
	assert.Nil(t, rig.model.view.dialog)

	rig.model.opts.YouTube = newFakeYouTube(t)
	landCookiesLogin(t, rig)

	assert.NotNil(t, rig.model.openYouTubeEdit(&src))

	d, ok := rig.model.view.dialog.(*youtubedialog.Dialog[source.Connection])
	require.True(t, ok)
	assert.Contains(t, drawnDialog(t, d), "Edit YouTube")
	assert.Equal(t, youtube.ModeCookies, d.Mode())

	rig.model.closeDialog()
}

// TestYouTubeKeyringFlowWithoutForm covers a flow that carries no form, which opens the dialog
// empty on the Google account.
func TestYouTubeKeyringFlowWithoutForm(t *testing.T) {
	t.Parallel()

	rig, _ := youtubeRig(t)

	drain(t, rig.model, rig.model.openServerFlow(serverFlow{form: nil, key: "", kind: flowYouTubeGoogle}))

	empty, ok := rig.model.view.dialog.(*youtubedialog.Dialog[source.Connection])
	require.True(t, ok)
	assert.Equal(t, youtube.ModeGoogle, empty.Mode())
	assert.NotContains(t, drawnDialog(t, empty), status.MissingCopy, "nothing is asked for again")
}

// TestYouTubeFitsCompact covers the dialog in the compact layout at 80x24, whose 15 rows are
// shorter than it: it leaves out its blank rows first, so the status line, every way, the fields
// and the buttons still show inside its borders, on the form and on the code step, as in a
// short area of the full layout.
func TestYouTubeFitsCompact(t *testing.T) {
	t.Parallel()

	require.Equal(t, 22, dialogArea(120, 28).Height)
	require.Equal(t, 15, dialogArea(80, 24).Height)

	rig, _ := youtubeRig(t)
	drain(t, rig.model, rig.model.resize(80, 24))
	drain(t, rig.model, rig.model.openYouTube(youtube.ModeGoogle))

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

// TestYouTubeCodeWithoutLink covers the code step without a code, while Google is asked for one:
// the line names Google's own device page, no code box shows, and the status line says why.
func TestYouTubeCodeWithoutLink(t *testing.T) {
	t.Parallel()

	d := youtubedialog.NewSignIn(testYouTubeDeps(t, newFakeYouTube(t), designtest.BoardNow),
		&signin.Source{Key: boardYouTubeKey, Name: youtube.Name, URL: "", User: ""})

	pal := designtest.Palette(t)
	cv := canvas.New(signin.CodeWidth, signin.CodeHeight, pal.Base)
	d.Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: signin.CodeWidth, Height: signin.CodeHeight}, pal)

	plain := cv.Plain()
	assert.Contains(t, plain, "╭─ Sign in to YouTube")
	assert.Contains(t, plain, "Go to www.google.com/device and enter:")
	assert.Contains(t, plain, "◐ "+status.ConnectingCopy)
	assert.NotContains(t, plain, "╭───────────────────╮")

	link := plexdialog.New(plexdialog.Deps{
		Parent: t.Context(), Linker: designtest.NewPlex(t), Editor: nil, Run: testRun(t), Now: designtest.BoardNow,
	})
	require.Equal(t, link.Gaps(), d.Gaps(), "the code step leaves out the Link Plex dialog's rows")
}

// TestYouTubeMenuOverShortArea covers the menu of a dialog fitted to a short area: it hangs from
// the picker as the fitted box shows it and keeps to the area, and the menu of a dialog whose
// picker row the area leaves out does not show.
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
