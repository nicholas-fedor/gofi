// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/tui/chrome"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/keyring"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	sourcesview "github.com/nicholas-fedor/gofi/internal/tui/panel/sources"
)

// flowRig is a model wired to fake adders, at the full layout's size.
type flowRig struct {
	// model is the model.
	model *Model
	// accts hands the sign-ins to the fake of each server's kind.
	accts *accountstest.Accounts
	// adder records the Subsonic servers added.
	adder *accountstest.Subsonic
	// setup records the folders kept.
	setup *fakeSetup
	// stations records the stations added.
	stations *radio.Stations
	// admin answers the Sources view's reads and records its changes.
	admin *accountstest.SourceAdmin
	// log holds what the model logged.
	log *strings.Builder
}

// newFlowRig returns a 120x36 model over the local files and a server named Zed, with fake
// adders, whose first run shows when welcome is set.
func newFlowRig(t *testing.T, welcome bool) *flowRig {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	accts := accountstest.NewAccounts(t)
	rig := &flowRig{
		model: nil, accts: accts, adder: accts.Subsonic, setup: newFakeSetup(), stations: radio.NewStations(),
		admin: accountstest.NewSourceAdmin(), log: &strings.Builder{},
	}
	srcs := []source.Connection{
		{
			Browser: listingBrowser(source.LocalKey, 0, 0), Searcher: nil, Err: nil, Key: source.LocalKey, Name: localName,
			Kind: source.LocalKey, Status: source.StatusConnected, InSearch: true,
		},
		{
			Browser: listingBrowser("zed:9", 0, 0), Searcher: nil, Err: nil, Key: "zed:9", Name: "Zed",
			Kind: accounts.KindSubsonic, Label: "Subsonic", Status: source.StatusConnected, InSearch: true,
		},
	}

	if welcome {
		srcs = srcs[:1]
	}

	rig.adder.Conn = accountstest.ServerConn(accounts.KindSubsonic+":4", "Navidrome", accounts.KindSubsonic)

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
	openFlow(t, rig.model, panel.AddSourceMsg{Kind: accountdialog.Subsonic().Name})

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

	rig.send(t, signindialog.ServerAddedMsg{Err: context.Canceled, Albums: signindialog.NoCount})
	assert.NotContains(t, rig.log.String(), "could not add the source")

	rig.send(t, signindialog.SourceEditedMsg{Err: errors.New("disk full")})
	assert.Contains(t, rig.log.String(), "could not edit the source")
}

// TestYouTubeFitsCompact covers the dialog in the compact layout at 80x24, whose 15 rows are
// shorter than it. The dialog leaves out its blank rows first, as in a short area of the full
// layout. So the status line, every way, the fields and the buttons still show inside its borders,
// on the form and on the code step.
func TestYouTubeFitsCompact(t *testing.T) {
	t.Parallel()

	require.Equal(t, 22, chrome.DialogArea(120, 28).Height)
	require.Equal(t, 15, chrome.DialogArea(80, 24).Height)

	rig, _ := youtubeRig(t)
	drain(t, rig.model, rig.model.resize(80, 24))
	drain(t, rig.model, openFlow(t, rig.model, panel.AddSourceMsg{Kind: accountdialog.YouTube().Name}))

	plain := rig.model.frame().Plain()
	for _, text := range []string{
		"╭─ Add YouTube", "✓ yt-dlp", "Browser cookies", "Plays and lists Watch later and History.",
		"Google account", "Lists your playlists through the API.", signindialog.ClientIDCopy,
		"Cancel    Add source",
		"╰──────────────────────────────────────────────────────────────╯",
	} {
		assert.Contains(t, plain, text)
	}

	pal := designtest.Palette(t)
	code := canvas.New(signindialog.CodeWidth, 10, pal.Base)
	box.DrawFitted(code, &layout.Rect{Col: 0, Row: 0, Width: signindialog.CodeWidth, Height: 10}, youtubeCodeBoard(t), pal)

	for _, text := range []string{"Go to", "GQVQ-JKEC", "Waiting for approval", signindialog.CopyLinkCopy, "╰──"} {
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
	area := chrome.DialogArea(120, 26)

	cv := canvas.New(120, 26, pal.Base)
	box.DrawFitted(cv, &area, d, pal)

	lines := strings.Split(cv.Plain(), "\n")
	rect, ok := box.Box(cv)
	require.True(t, ok)

	entry := -1

	for row, line := range lines {
		if strings.Contains(line, "│ Whale     │") {
			entry = row
		}
	}

	require.GreaterOrEqual(t, entry, 0, "the menu shows")
	assert.Less(t, entry, area.Row+area.Height)
	assert.GreaterOrEqual(t, rect.Height, 0)

	gone := canvas.New(120, 36, pal.Base)
	tall := chrome.DialogArea(120, 36)
	d.DrawOver(gone, &tall, &layout.Rect{Col: 28, Row: 0, Width: box.FormWidth, Height: 3}, pal)
	assert.NotContains(t, gone.Plain(), "Whale")
}

// boardKeyLength is how many characters the API key on the Add Navidrome / Subsonic API key board
// has.
const boardKeyLength = 20

// subsonicWith returns the Add Navidrome / Subsonic dialog its board shows, with the address given.
// It gets there through the keys and clicks a user would give it:
//   - the server's address and user filled in.
//   - the twelve characters of the password typed.
//   - a test that connected to Navidrome 0.58 with 2,104 albums.
//   - the focus on the control given, by the name [accountdialog.Dialog.Control] takes.
func subsonicWith(t *testing.T, address, focus string) *accountdialog.Dialog {
	t.Helper()

	d := accountdialog.New(accountdialog.Deps{Accounts: accountstest.NewAccounts(t), Run: testRun(t)},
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

// subsonicBoard returns the Add Navidrome / Subsonic dialog its board shows:
//   - the server's address and user filled in.
//   - the twelve characters of the password typed, with the focus on it.
//   - a test that connected to Navidrome 0.58 with 2,104 albums.
func subsonicBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	return subsonicWith(t, "https://music.home.lan", signin.FieldPassword)
}

// subsonicKeyBoard returns the Add Navidrome / Subsonic dialog its API key board shows:
//   - the server's address filled in, and the switch pressed to the API key method.
//   - a 20-character key typed, with the focus on it.
//   - a test that connected to Navidrome 0.58 with 2,104 albums.
func subsonicKeyBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	d := accountdialog.New(accountdialog.Deps{Accounts: accountstest.NewAccounts(t), Run: testRun(t)},
		accountdialog.Subsonic())

	d.Paste("https://music.home.lan")
	d.Click(d.Control(accountdialog.SwitchControl))
	d.Paste(strings.Repeat("k", boardKeyLength))

	test, _ := d.Click(d.Control(accountdialog.TestControl))
	require.NotNil(t, test)

	_, _, ok := d.Land(test())
	require.True(t, ok)

	d.Click(d.Control(signin.FieldAPIKey))

	return d
}

// TestAddSourceFlow covers adding a server through the add source flow. On the Sources view, n
// opens the add source menu. Its Navidrome / Subsonic entry opens the Add Navidrome / Subsonic
// dialog, which takes the keys the views bind. The added server joins the sources between the local
// files and Zed, with the album count its login gave. The dialog closes, and the password reaches
// only the adder.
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
	for _, src := range rig.model.follower.All() {
		keys = append(keys, src.Key)
	}

	assert.Equal(t, []string{source.LocalKey, "subsonic:4", "zed:9"}, keys)

	total, ok := rig.model.follower.Total("subsonic:4")
	assert.True(t, ok)
	assert.Equal(t, menuServerCount, total)
	assert.Equal(t, "Navidrome", rig.model.view.lineup[1].Name)
	assert.NotContains(t, rig.log.String(), designtest.BoardPassword)
}

// TestAddSourceFlowFails covers an add that fails. The failure is logged without the password and
// leaves the sources as they were. It also covers a server added after its dialog was canceled,
// which still joins the sources.
func TestAddSourceFlowFails(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.adder.AddErr = fmt.Errorf("log in: %w", subsonic.ErrBadCredentials)

	openFlow(t, rig.model, panel.AddSourceMsg{Kind: accountdialog.Subsonic().Name})

	d, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)

	rig.send(t, tea.PasteMsg{Content: "https://music.home.lan"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab})
	rig.send(t, tea.PasteMsg{Content: "nick"})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyTab})
	rig.send(t, tea.PasteMsg{Content: designtest.BoardPassword})
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEnter})
	assert.Equal(t, form.Status{Text: "Wrong username or password", Tone: form.ToneFailed}, d.Status())
	assert.Len(t, rig.model.follower.All(), 2)
	assert.Contains(t, rig.log.String(), "could not add the source")
	assert.NotContains(t, rig.log.String(), designtest.BoardPassword)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Nil(t, rig.model.view.dialog)

	rig.send(t, signindialog.ServerAddedMsg{Err: nil, Conn: rig.adder.Conn, Albums: subsonic.TotalUnknown, Gen: 1})
	assert.Len(t, rig.model.follower.All(), 3)

	_, counted := rig.model.follower.Total("subsonic:4")
	assert.False(t, counted, "a server that counts nothing has no count yet")
}

// TestOpenAddSourceWithoutAdder covers a model without an adder opening no dialog.
func TestOpenAddSourceWithoutAdder(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.model.opts.SignIn = nil

	openFlow(t, rig.model, panel.AddSourceMsg{Kind: accountdialog.Subsonic().Name})
	assert.Nil(t, rig.model.view.dialog)

	rig.model.closeDialog()
	assert.Nil(t, rig.model.view.dialog)
}

// jellyfinBoard returns the Add Jellyfin dialog its Quick Connect board shows. It holds the
// server's address and the code waiting for approval, with the focus on Use password.
func jellyfinBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	accts := accountstest.NewAccounts(t)
	accts.Jellyfin.Hold = true

	d := accountdialog.New(accountdialog.Deps{Parent: t.Context(), Accounts: accts, Run: testRun(t)},
		accountdialog.Jellyfin())
	d.Paste(accountstest.BoardJellyfinURL)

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

	openFlow(t, rig.model, panel.AddSourceMsg{Kind: accountdialog.Jellyfin().Name})
	assert.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)

	rig.model.closeDialog()
	rig.model.opts.SignIn = nil

	openFlow(t, rig.model, panel.AddSourceMsg{Kind: accountdialog.Jellyfin().Name})
	assert.Nil(t, rig.model.view.dialog)
}

// plexBoard returns the Link Plex dialog its board shows: the code waiting for approval with
// 14:32 left by library.BoardNow, and the focus on Copy link.
func plexBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	accts := accountstest.NewAccounts(t)
	accts.Plex.Hold = true

	at := library.BoardNow()
	d := accountdialog.New(accountdialog.Deps{
		Parent: t.Context(), Accounts: accts, Run: testRun(t), Now: func() time.Time { return at },
	}, accountdialog.Plex())

	_, _, ok := d.Land(d.Open()())
	require.True(t, ok)

	at = at.Add(plextest.LinkExpiresIn*time.Second - accountstest.BoardPlexLeft)
	require.Contains(t, drawnDialog(t, d), "expires in 14:32")

	t.Cleanup(d.Release)

	return d
}

// plexChoices returns the Link Plex dialog once the user approved its code for an account with
// the servers named, listed to choose from.
func plexChoices(t *testing.T, names ...string) *accountdialog.Dialog {
	t.Helper()

	accts := accountstest.NewAccounts(t)
	accts.Plex.Choices = make([]plex.Resource, 0, len(names))

	for _, name := range names {
		accts.Plex.Choices = append(accts.Plex.Choices, plex.Resource{Name: name})
	}

	d := accountdialog.New(accountdialog.Deps{
		Parent: t.Context(), Accounts: accts, Run: testRun(t), Now: library.BoardNow,
	}, accountdialog.Plex())

	wait, _, ok := d.Land(d.Open()())
	require.True(t, ok)

	calls, batched := wait().(tea.BatchMsg)
	require.True(t, batched)

	_, _, ok = d.Land(calls[0]())
	require.True(t, ok)
	require.Contains(t, drawnDialog(t, d), "Choose a server:")

	t.Cleanup(d.Release)

	return d
}

// TestOpenPlex covers the Link Plex dialog opening over the model's linker and asking plex.tv
// for a code as it opens, and a model with nothing to link Plex servers with opening nothing.
func TestOpenPlex(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)

	assert.NotNil(t, openFlow(t, rig.model, panel.AddSourceMsg{Kind: accountdialog.Plex().Name}), "Link Plex asks for a code as it opens")
	assert.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)

	rig.model.closeDialog()
	rig.model.opts.SignIn = nil

	assert.Nil(t, openFlow(t, rig.model, panel.AddSourceMsg{Kind: accountdialog.Plex().Name}))
	assert.Nil(t, rig.model.view.dialog)
}

// TestYouTubeKeyringFlow covers a Google account's add while no keyring answers. The No keyring
// available dialog opens in the dialog's place and keeps the form but the client secret. Once a
// keyring answers, its retry opens the dialog again on both rows. The dialog has the client ID it
// had, and the client secret is left to type again.
func TestYouTubeKeyringFlow(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	adder.StartErr = fmt.Errorf("open secrets: %w", secrets.ErrUnavailable)

	drain(t, rig.model, openFlow(t, rig.model, panel.AddSourceMsg{Kind: accountdialog.YouTube().Name}))

	_, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)

	// Both rows checked, then the client typed into the Google account's fields.
	rig.send(t, keyCode(tea.KeySpace))
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, keyCode(tea.KeySpace))
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, tea.PasteMsg{Content: accountstest.BoardClientID})
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, tea.PasteMsg{Content: accountstest.BoardClientSecret})
	rig.send(t, keyCode(tea.KeyEnter))

	keyring, ok := rig.model.view.dialog.(*keyringdialog.Dialog[tea.Msg])
	require.True(t, ok, "the keyring dialog takes the dialog's place")
	assert.Equal(t, keyringdialog.FileControl, keyring.Choice(), "the secrets file is chosen")

	rig.send(t, keyring.Flow())

	again, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, youtubelogin.ModeBoth, youTubeMode(t, again))

	shown := drawnDialog(t, again)
	assert.Contains(t, shown, accountstest.BoardClientID[:20], "the client ID it had")
	assert.Contains(t, shown, status.MissingCopy+signindialog.ClientSecretWhat)
}

// TestReopenAccount covers the dialogs that open again once the secrets store opens:
//   - an edit of a YouTube source that was signing in to Google, with the source's own rows and the
//     Google account row checked.
//   - nothing for a source the sources do not list.
func TestReopenAccount(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	rig.model.lineup.Add(&source.Connection{Key: boardYouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube"})
	landCookiesLogin(t, rig)

	adder.StartErr = fmt.Errorf("open secrets: %w", secrets.ErrLocked)

	drain(t, rig.model, openFlow(t, rig.model, editAsk(t, rig.model, boardYouTubeKey)))

	edit, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)

	// From the Name field to the Google account row, which space checks, then its fields.
	for range 4 {
		rig.send(t, keyCode(tea.KeyTab))
	}

	rig.send(t, keyCode(tea.KeySpace))
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, tea.PasteMsg{Content: accountstest.BoardClientID})
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, tea.PasteMsg{Content: accountstest.BoardClientSecret})

	_, start := rig.model.Update(keyCode(tea.KeyEnter))
	require.NotNil(t, start)

	_, handover := rig.model.Update(start())
	require.NotNil(t, handover)

	msg, ok := handover().(accountdialog.SecretsMsg)
	require.True(t, ok, "the save hands over to the secrets store")
	assert.Equal(t, boardYouTubeKey, msg.Key)
	assert.Same(t, edit, rig.model.view.dialog, "the dialog stays until the flow opens it again")

	adder.StartErr = nil

	openFlow(t, rig.model, msg)

	again, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)
	assert.NotSame(t, edit, again)
	assert.Contains(t, drawnDialog(t, again), "Edit YouTube")
	assert.Equal(t, youtubelogin.ModeBoth, youTubeMode(t, again))

	gone := msg
	gone.Key = "youtube:99"

	openFlow(t, rig.model, gone)
	assert.Same(t, again, rig.model.view.dialog, "a source the sources do not list opens nothing")

	rig.model.closeDialog()
}

// fakeKeeper is a secrets store that answers checks with err.
type fakeKeeper struct {
	// err is what every check returns.
	err error
}

// CheckSecrets returns the fake's error.
func (f *fakeKeeper) CheckSecrets(context.Context) error {
	return f.err
}

// KeepSecretsFile keeps nothing, since the tests never hand the terminal over.
func (f *fakeKeeper) KeepSecretsFile(context.Context, secrets.Asker) error {
	return nil
}

// gateRig returns a flow rig whose model checks the secrets store with a fake that answers with
// err, and fake sign-ins for Jellyfin and Plex.
func gateRig(t *testing.T, err error) *flowRig {
	t.Helper()

	rig := newFlowRig(t, false)
	rig.model.opts.Secrets = &fakeKeeper{err: err}

	return rig
}

// opened returns the account dialog an ask opens, as it draws, on a model with nothing to check
// the secrets store with. A test tells the dialog by its title.
//
// Parameters:
//   - t: the test.
//   - ask: the ask a flow delivers once the store is open.
//
// Returns:
//   - string: the dialog's text, or "" when the ask opens no account dialog.
func opened(t *testing.T, ask tea.Msg) string {
	t.Helper()

	rig := newFlowRig(t, false)
	rig.send(t, ask)

	dlg, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	if !ok {
		return ""
	}

	return drawnDialog(t, dlg)
}

// openFlow hands the model msg, then delivers the asks its commands make, such as the secrets
// gate's, until a dialog shows in place of the one before. The dialog's own calls are left unrun.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - msg: the message that starts the flow, such as a key press.
//
// Returns:
//   - tea.Cmd: the commands left once the dialog shows, such as the dialog's first call.
func openFlow(t *testing.T, m *Model, msg tea.Msg) tea.Cmd {
	t.Helper()

	before := m.view.dialog

	_, cmd := m.Update(msg)
	pending := []tea.Cmd{cmd}

	for len(pending) > 0 && m.view.dialog == before {
		next := pending[0]
		pending = pending[1:]

		if next == nil {
			continue
		}

		switch delivered := next().(type) {
		case tea.BatchMsg:
			pending = append(pending, delivered...)
		default:
			_, follow := m.Update(delivered)
			pending = append(pending, follow)
		}
	}

	return tea.Batch(pending...)
}

// sourceAccount returns a listed source's kind and account as its card shows them, as the Sources
// view asks with them.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - key: the source's key.
//
// Returns:
//   - string: the source's kind.
//   - signindialog.Source: its account.
func sourceAccount(t *testing.T, m *Model, key string) (string, signindialog.Source) {
	t.Helper()

	src, ok := m.follower.ByKey(key)
	require.True(t, ok, "the lineup lists %s", key)

	details := m.view.sources.Server(key)

	return src.Kind, signindialog.Source{Key: key, Name: src.Name, URL: details.URL, User: details.User, Method: details.Method}
}

// editAsk returns the ask of a source's Edit button: the Library section for the local files, and
// the Edit dialog for any other source.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - key: the source's key.
//
// Returns:
//   - tea.Msg: the ask.
func editAsk(t *testing.T, m *Model, key string) tea.Msg {
	t.Helper()

	if key == source.LocalKey {
		return panel.LibrarySettingsMsg{}
	}

	kind, account := sourceAccount(t, m, key)

	return panel.EditSourceMsg{Kind: kind, Source: account}
}

// signInAsk returns the ask of a source's Sign in button.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - key: the source's key.
//
// Returns:
//   - tea.Msg: the ask.
func signInAsk(t *testing.T, m *Model, key string) tea.Msg {
	t.Helper()

	kind, account := sourceAccount(t, m, key)

	return panel.SignInSourceMsg{Kind: kind, Source: account}
}

// gated returns the ask that delivers then once the secrets store is open.
//
// Parameters:
//   - then: the ask.
//
// Returns:
//   - panel.SecretsMsg: the gate's ask.
func gated(then tea.Msg) panel.SecretsMsg {
	return panel.SecretsMsg{Then: then, Err: nil}
}

// TestWithSecretsOpensFlows covers each flow that keeps credentials opening once the secrets
// store opened, and at once for a model with nothing to check the store with.
func TestWithSecretsOpensFlows(t *testing.T) {
	t.Parallel()

	// tests lists each flow's ask.
	tests := []struct {
		// then is the ask the gate delivers.
		then tea.Msg
		// name names the case.
		name string
	}{
		{name: "navidrome", then: panel.AddSourceMsg{Kind: accountdialog.Subsonic().Name}},
		{name: "jellyfin", then: panel.AddSourceMsg{Kind: accountdialog.Jellyfin().Name}},
		{name: "plex", then: panel.AddSourceMsg{Kind: accountdialog.Plex().Name}},
		{name: "sign in", then: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rig := gateRig(t, nil)

			then := tt.then
			if then == nil {
				then = signInAsk(t, rig.model, "zed:9")
			}

			openFlow(t, rig.model, gated(then))
			assert.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)

			direct := newFlowRig(t, false)
			direct.model.opts.Secrets = nil
			openFlow(t, direct.model, gated(then))
			assert.IsType(t, &accountdialog.Dialog{}, direct.model.view.dialog, "a model without a keeper opens it at once")
		})
	}
}

// TestWithSecretsFails covers a keyring that cannot be reached opening the No keyring available
// dialog in the flow's place, for the flow that waits, and any other failure, which is logged and
// opens the flow to say why. A retry checks the keyring again, and while it stays out of reach the
// dialog opens again with the retry picked. A skip opens nothing.
func TestWithSecretsFails(t *testing.T) {
	t.Parallel()

	jellyfin := panel.AddSourceMsg{Kind: accountdialog.Jellyfin().Name}

	rig := gateRig(t, fmt.Errorf("open secrets: %w", secrets.ErrUnavailable))
	rig.send(t, gated(jellyfin))

	dialog, ok := rig.model.view.dialog.(*keyringdialog.Dialog[tea.Msg])
	require.True(t, ok)
	assert.Equal(t, tea.Msg(jellyfin), dialog.Flow())
	assert.Equal(t, form.Status{Text: keyringdialog.WordsFor(runtime.GOOS).Status, Tone: form.ToneFailed}, dialog.Status())

	rig.send(t, keyringdialog.PickedMsg[tea.Msg]{Flow: jellyfin, Choice: keyringdialog.RetryControl})

	dialog, ok = rig.model.view.dialog.(*keyringdialog.Dialog[tea.Msg])
	require.True(t, ok)
	assert.Equal(t, keyringdialog.RetryControl, dialog.Choice())

	rig.model.closeDialog()
	rig.send(t, keyringdialog.PickedMsg[tea.Msg]{Flow: jellyfin, Choice: keyringdialog.SkipControl})
	assert.Nil(t, rig.model.view.dialog)

	rig = gateRig(t, errFake)
	rig.send(t, gated(jellyfin))
	assert.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)
	assert.Contains(t, rig.log.String(), "the secrets store did not open")
}

// keyringBoard returns the No keyring available dialog as its board shows it: for adding a
// Jellyfin server, with the encrypted file chosen.
func keyringBoard() *keyringdialog.Dialog[tea.Msg] {
	return keyringdialog.New[tea.Msg](panel.AddSourceMsg{Kind: accountdialog.Jellyfin().Name}, keyringdialog.FileControl,
		keyringdialog.WordsFor("linux"))
}

// keyringOnContinue returns the board's dialog with the focus on Continue and the encrypted file
// still chosen, as shift+tab leaves it.
func keyringOnContinue() *keyringdialog.Dialog[tea.Msg] {
	d := keyringBoard()
	d.Key(keymap.PrevFocus, "")

	return d
}

// signInRig returns a flow rig whose model lists a Plex, a Jellyfin and a Subsonic server, with
// the Subsonic server's address and user on its card, and fake sign-ins for each kind.
func signInRig(t *testing.T) (*flowRig, *accountstest.Jellyfin, *accountstest.Plex) {
	t.Helper()

	rig := newFlowRig(t, false)
	jellyfinAdder, plexLinker := rig.accts.Jellyfin, rig.accts.Plex

	for _, src := range []source.Connection{
		{Key: accountstest.PlexKey, Name: "Plex", Kind: accounts.KindPlex, Label: "Plex", Status: source.StatusSignIn},
		{Key: accountstest.JellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin, Label: "Jellyfin", Status: source.StatusSignIn},
		{Key: designtest.ServerKey, Name: boardServerName, Kind: accounts.KindSubsonic, Label: "Subsonic", Status: source.StatusSignIn},
	} {
		rig.model.lineup.Add(&src)
	}

	rig.admin.Listed = []accounts.Account{accountstest.SourcesAccounts()[1]}
	rig.send(t, rig.model.view.sources.Open()())

	return rig, jellyfinAdder, plexLinker
}

// TestOpenSignIn covers signing in to a server again by its kind. Link Plex opens for Plex and asks
// plex.tv for a code as it opens. Quick Connect opens for Jellyfin. The password opens for
// Subsonic, with the address and user filled in. The local files and a key no source has open
// nothing.
func TestOpenSignIn(t *testing.T) {
	t.Parallel()

	rig, _, plexLinker := signInRig(t)

	start := openFlow(t, rig.model, signInAsk(t, rig.model, accountstest.PlexKey))
	require.NotNil(t, start, "Link Plex asks for a code as it opens")

	plexDlg, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)

	rig.model.Update(start())
	assert.Contains(t, drawnDialog(t, plexDlg), "Waiting for approval")
	assert.Equal(t, []string{"start"}, plexLinker.Calls)

	rig.send(t, signindialog.AgainMsg{Key: accountstest.JellyfinKey})
	jellyfinDlg, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)
	assert.Contains(t, drawnDialog(t, jellyfinDlg), "Sign in to Jellyfin")

	rig.send(t, signindialog.AgainMsg{Key: designtest.ServerKey})
	subsonicDlg, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)
	shown := drawnDialog(t, subsonicDlg)
	assert.Contains(t, shown, "Sign in to "+boardServerName)
	assert.Contains(t, shown, "nick", "the user is filled in")
	assert.Equal(t, subsonicDlg.Control(signin.FieldPassword), subsonicDlg.Focus())

	rig.model.closeDialog()
	rig.send(t, signindialog.AgainMsg{Key: source.LocalKey})
	assert.Nil(t, rig.model.view.dialog)

	rig.send(t, signindialog.AgainMsg{Key: "nowhere:1"})
	assert.Nil(t, rig.model.view.dialog)
}

// TestOpenFlowsWithout covers a model with nothing to sign in with opening no sign-in dialog.
func TestOpenFlowsWithout(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)
	rig.model.opts.SignIn = nil

	for _, key := range []string{accountstest.PlexKey, accountstest.JellyfinKey, designtest.ServerKey} {
		assert.Nil(t, openFlow(t, rig.model, signInAsk(t, rig.model, key)))
	}

	assert.Nil(t, rig.model.view.dialog)
}

// TestRelinkedServer covers a server signed in to again taking its old connection's place in the
// sources. It is tested at once and listed again while it is active. A failed sign-in is logged.
// The new connection carries an error, so its listing fails without a server. The commands are not
// run, since the toasts of the servers that need signing in wait on timers.
func TestRelinkedServer(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)
	require.True(t, rig.model.lineup.Activate(accountstest.PlexKey))

	conn := accountstest.Served(t, &accounts.Account{ID: 4, Name: "Plex", Kind: accounts.KindPlex}, nil, errFake)

	_, cmd := rig.model.Update(signindialog.ServerAddedMsg{Err: nil, Conn: conn, Owner: nil, Albums: signindialog.NoCount, Gen: 0, Relinked: true})
	assert.NotNil(t, cmd, "the active source is listed again")

	src, ok := rig.model.follower.ByKey(accountstest.PlexKey)
	require.True(t, ok)
	assert.Equal(t, source.StatusOffline, src.Status, "the new connection replaces the old one")

	active, _ := rig.model.lineup.Active()
	assert.Equal(t, accountstest.PlexKey, active.Key)
	assert.Equal(t, style.GlyphLoading, cardBadge(t, rig.model.view.sources, accountstest.PlexKey).Mark,
		"the card tests the server at once")

	rig.model.Update(signindialog.ServerAddedMsg{Err: errFake, Conn: conn, Owner: nil, Albums: signindialog.NoCount, Gen: 0, Relinked: true})
	assert.Contains(t, rig.log.String(), "could not sign in to the server")
}

// TestAddedServerTested covers a server added through a flow being tested at once, so its card
// shows whether it works rather than that it was not checked.
func TestAddedServerTested(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)
	conn := accountstest.Served(t, &accounts.Account{ID: 8, Name: "Jellyfin", Kind: accounts.KindJellyfin}, nil, errFake)

	_, cmd := rig.model.Update(signindialog.ServerAddedMsg{Err: nil, Conn: conn, Owner: nil, Albums: signindialog.NoCount, Gen: 0, Relinked: false})
	assert.NotNil(t, cmd)
	assert.Equal(t, style.GlyphLoading, cardBadge(t, rig.model.view.sources, conn.Key).Mark)
}

// TestYouTubeSignInFlow covers Sign in on a YouTube card of a Google account. The sign-in opens
// once the secrets store is open and asks Google for a code with the source's client. The approved
// sign-in puts the source built anew in the old one's place and tests it.
func TestYouTubeSignInFlow(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	// The source is connected, so no sign-in toast waits out its timer in the drain.
	first := &accountstest.TestedServer{Err: nil, Tests: 0}
	old := source.Connection{
		Key: boardYouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube", Status: source.StatusConnected, InSearch: true,
		Searcher: first, Test: first.Test,
	}
	rig.model.lineup.Add(&old)

	renewed := &accountstest.TestedServer{Err: nil, Tests: 0}
	adder.Source = source.Connection{
		Key: boardYouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube", Status: source.StatusUnchecked,
		InSearch: true, Searcher: renewed, Test: renewed.Test,
	}

	cmd := openFlow(t, rig.model, signindialog.AgainMsg{Key: boardYouTubeKey})

	again, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok, "Sign in opens the Google sign-in in the account dialog")
	assert.Contains(t, drawnDialog(t, again), "Sign in to YouTube")

	drain(t, rig.model, cmd)

	assert.Nil(t, rig.model.view.dialog, "the sign-in closed the dialog")

	src, ok := rig.model.follower.ByKey(boardYouTubeKey)
	require.True(t, ok)
	assert.Same(t, renewed, src.Searcher, "the source built anew took the old one's place")
	assert.Equal(t, 1, renewed.Tests)
	assert.Equal(t, "again "+boardYouTubeKey+"\nrelink "+boardYouTubeKey, adder.Called())
}

// editRig returns the flow rig with the Jellyfin and Plex servers and YouTube, and their sources
// after Zed.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *flowRig: the rig.
func editRig(t *testing.T) *flowRig {
	t.Helper()

	rig := newFlowRig(t, false)
	useYouTube(&rig.model.opts, rig.accts, newFakeYouTube(t))

	for _, src := range []source.Connection{
		{Key: accountstest.JellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin, Label: "Jellyfin", Status: source.StatusConnected},
		{Key: accountstest.PlexKey, Name: "Plex", Kind: accounts.KindPlex, Label: "Plex", Status: source.StatusConnected},
		{Key: boardYouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube", Status: source.StatusConnected},
	} {
		rig.model.lineup.Add(&src)
	}

	return rig
}

// TestOpenEdit covers what Edit opens for each source: the Settings view's Library section for
// the local files, and the Edit dialog of each kind, through the message the cards send. A server
// without an editor opens nothing.
func TestOpenEdit(t *testing.T) {
	t.Parallel()

	rig := editRig(t)

	rig.send(t, editAsk(t, rig.model, source.LocalKey))
	require.NotNil(t, rig.model.view.settings)
	assert.Equal(t, "Library", rig.model.view.settings.Crumb())

	_, used := rig.model.view.settings.Key(keymap.Esc, "")
	assert.True(t, used, "the section's controls have focus, so esc goes back to the section list")

	rig.model.closeSettings()

	tests := []struct {
		want any
		key  string
	}{
		{key: "zed:9", want: &accountdialog.Dialog{}},
		{key: accountstest.JellyfinKey, want: &accountdialog.Dialog{}},
		{key: accountstest.PlexKey, want: &accountdialog.Dialog{}},
		{key: boardYouTubeKey, want: &accountdialog.Dialog{}},
	}

	for _, tt := range tests {
		rig.send(t, editAsk(t, rig.model, tt.key))
		assert.IsType(t, tt.want, rig.model.view.dialog, tt.key)
		rig.model.closeDialog()
	}

	rig.model.opts.SignIn = nil
	rig.send(t, editAsk(t, rig.model, "zed:9"))
	assert.Nil(t, rig.model.view.dialog, "no editor, no edit")
	assert.Nil(t, openFlow(t, rig.model, editAsk(t, rig.model, boardYouTubeKey)), "YouTube edits through the same accounts")
}

// TestLandEdit covers a saved edit taking the old source's place among the sources by its new name.
// The sidebar then names it, and the Sources view's cursor stays on its card. A failed edit is
// logged and changes nothing.
func TestLandEdit(t *testing.T) {
	t.Parallel()

	rig := editRig(t)
	rig.send(t, tabPress(tabSources))
	rig.model.view.sources.Click(sourcesview.CardZone{Index: 1})

	rig.send(t, signindialog.SourceEditedMsg{Err: errors.New("refused"), Owner: nil, Conn: source.Connection{}, Gen: 0})
	assert.Contains(t, rig.log.String(), "could not edit the source")

	conn := accountstest.ServerConn(accounts.KindYouTube+":5", "Aardvark", accounts.KindYouTube)

	rig.model.view.sources.Click(sourcesview.CardZone{Index: 3})
	rig.send(t, signindialog.SourceEditedMsg{Err: nil, Owner: nil, Conn: conn, Gen: 0})

	src, ok := rig.model.follower.ByKey(boardYouTubeKey)
	require.True(t, ok)
	assert.Equal(t, "Aardvark", src.Name)
	assert.Equal(t, 1, rig.model.view.sources.Cursor(), "the cursor follows the renamed card")
	assert.Contains(t, rig.model.View().Content, "Aardvark")
}

// TestOpenYouTubeEdit covers the model opening the Edit YouTube dialog of a source with how its
// card says it signs in, and opening nothing without a YouTube adder.
func TestOpenYouTubeEdit(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	src := source.Connection{Key: boardYouTubeKey, Name: "YouTube", Kind: accounts.KindYouTube, Label: "YouTube"}

	rig.model.lineup.Add(&src)

	assert.Nil(t, openFlow(t, rig.model, editAsk(t, rig.model, src.Key)))
	assert.Nil(t, rig.model.view.dialog)

	useYouTube(&rig.model.opts, rig.accts, newFakeYouTube(t))
	landCookiesLogin(t, rig)

	assert.NotNil(t, openFlow(t, rig.model, editAsk(t, rig.model, src.Key)), "the edit opens at once, without the secrets store")

	d, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)
	assert.Contains(t, drawnDialog(t, d), "Edit YouTube")
	assert.Equal(t, youtubelogin.ModeCookies, youTubeMode(t, d))

	rig.model.closeDialog()
}
