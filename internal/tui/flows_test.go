// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/mocks"
	accountdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/keyring"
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

// TestCloseDialogWithoutDialog covers closing the dialog of a model that shows none, which leaves
// it showing none.
func TestCloseDialogWithoutDialog(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")

	m.closeDialog()
	assert.Nil(t, m.view.dialog)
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
	accts.Plex.Choices = make([]tv.Resource, 0, len(names))

	for _, name := range names {
		accts.Plex.Choices = append(accts.Plex.Choices, tv.Resource{Name: name})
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

// gated returns the ask that delivers then once the secrets store is open.
//
// Parameters:
//   - then: the ask.
//
// Returns:
//   - ask.SecretsMsg: the gate's ask.
func gated(then tea.Msg) ask.SecretsMsg {
	return ask.SecretsMsg{Then: then, Err: nil}
}

// keyringBoard returns the No keyring available dialog as its board shows it: for adding a
// Jellyfin server, with the encrypted file chosen.
func keyringBoard() *keyringdialog.Dialog[tea.Msg] {
	return keyringdialog.New[tea.Msg](ask.AddSourceMsg{Kind: accountdialog.Jellyfin().Name}, keyringdialog.FileControl,
		keyringdialog.WordsFor("linux"))
}

// keyringOnContinue returns the board's dialog with the focus on Continue and the encrypted file
// still chosen, as shift+tab leaves it.
func keyringOnContinue() *keyringdialog.Dialog[tea.Msg] {
	d := keyringBoard()
	d.Key(keymap.PrevFocus, "")

	return d
}
