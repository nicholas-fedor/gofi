// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	subsonickind "github.com/nicholas-fedor/gofi/internal/source/kinds/subsonic"
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/plex"
	"github.com/nicholas-fedor/gofi/internal/source/plex/plextest"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/keyring"
	signindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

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

	d := accountdialog.New(accountdialog.Deps{Accounts: designtest.NewAccounts(t), Run: testRun(t)},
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

	d := accountdialog.New(accountdialog.Deps{Accounts: designtest.NewAccounts(t), Run: testRun(t)},
		accountdialog.Subsonic())

	d.Paste("https://music.home.lan")
	d.Click(d.Control(accountdialog.SwitchControl))
	d.Paste(strings.Repeat("k", boardKeyLength))

	test, _ := d.Click(d.Control(accountdialog.TestControl))
	require.NotNil(t, test)

	_, _, ok := d.Land(test())
	require.True(t, ok)

	d.Click(d.Control(subsonickind.FieldAPIKey))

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
	for _, src := range rig.model.lineup.All() {
		keys = append(keys, src.Key)
	}

	assert.Equal(t, []string{source.LocalKey, "subsonic:4", "zed:9"}, keys)

	total, ok := rig.model.lineup.Total("subsonic:4")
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
	assert.Len(t, rig.model.lineup.All(), 2)
	assert.Contains(t, rig.log.String(), "could not add the source")
	assert.NotContains(t, rig.log.String(), designtest.BoardPassword)

	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Nil(t, rig.model.view.dialog)

	rig.send(t, signindialog.ServerAddedMsg{Err: nil, Conn: rig.adder.Conn, Albums: subsonic.TotalUnknown, Gen: 1})
	assert.Len(t, rig.model.lineup.All(), 3)

	_, counted := rig.model.lineup.Total("subsonic:4")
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

// jellyfinBoard returns the Add Jellyfin dialog its Quick Connect board shows. It holds the
// server's address and the code waiting for approval, with the focus on Use password.
func jellyfinBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	accts := designtest.NewAccounts(t)
	accts.Jellyfin.Hold = true

	d := accountdialog.New(accountdialog.Deps{Parent: t.Context(), Accounts: accts, Run: testRun(t)},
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

// plexBoard returns the Link Plex dialog its board shows: the code waiting for approval with
// 14:32 left by designtest.BoardNow, and the focus on Copy link.
func plexBoard(t *testing.T) *accountdialog.Dialog {
	t.Helper()

	accts := designtest.NewAccounts(t)
	accts.Plex.Hold = true

	at := designtest.BoardNow()
	d := accountdialog.New(accountdialog.Deps{
		Parent: t.Context(), Accounts: accts, Run: testRun(t), Now: func() time.Time { return at },
	}, accountdialog.Plex())

	_, _, ok := d.Land(d.Open()())
	require.True(t, ok)

	at = at.Add(plextest.LinkExpiresIn*time.Second - designtest.BoardPlexLeft)
	require.Contains(t, drawnDialog(t, d), "expires in 14:32")

	t.Cleanup(d.Release)

	return d
}

// plexChoices returns the Link Plex dialog once the user approved its code for an account with
// the servers named, listed to choose from.
func plexChoices(t *testing.T, names ...string) *accountdialog.Dialog {
	t.Helper()

	accts := designtest.NewAccounts(t)
	accts.Plex.Choices = make([]plex.Resource, 0, len(names))

	for _, name := range names {
		accts.Plex.Choices = append(accts.Plex.Choices, plex.Resource{Name: name})
	}

	d := accountdialog.New(accountdialog.Deps{
		Parent: t.Context(), Accounts: accts, Run: testRun(t), Now: designtest.BoardNow,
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

	assert.NotNil(t, rig.model.openAccountAdd(accountdialog.Plex()), "Link Plex asks for a code as it opens")
	assert.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)

	rig.model.closeDialog()
	rig.model.opts.SignIn = nil

	assert.Nil(t, rig.model.openAccountAdd(accountdialog.Plex()))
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

	drain(t, rig.model, rig.model.openAccountAdd(accountdialog.YouTube()))

	_, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)

	// Both rows checked, then the client typed into the Google account's fields.
	rig.send(t, keyCode(tea.KeySpace))
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, keyCode(tea.KeySpace))
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, tea.PasteMsg{Content: designtest.BoardClientID})
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, tea.PasteMsg{Content: designtest.BoardClientSecret})
	rig.send(t, keyCode(tea.KeyEnter))

	keyring, ok := rig.model.view.dialog.(*keyringdialog.Dialog[tea.Msg])
	require.True(t, ok, "the keyring dialog takes the dialog's place")
	assert.Equal(t, keyringdialog.FileControl, keyring.Choice(), "the secrets file is chosen")

	rig.send(t, keyring.Flow())

	again, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)
	assert.Equal(t, youtubekind.ModeBoth, youTubeMode(t, again))

	shown := drawnDialog(t, again)
	assert.Contains(t, shown, designtest.BoardClientID[:20], "the client ID it had")
	assert.Contains(t, shown, status.MissingCopy+signindialog.ClientSecretWhat)
}

// TestReopenAccount covers the dialogs that open again once the secrets store opens:
//   - an edit of a YouTube source that was signing in to Google, with the source's own rows and the
//     Google account row checked.
//   - nothing for a source the sources do not list.
func TestReopenAccount(t *testing.T) {
	t.Parallel()

	rig, adder := youtubeRig(t)
	rig.model.lineup.Add(&source.Connection{Key: boardYouTubeKey, Name: youtubekind.Name, Kind: accounts.KindYouTube})
	landCookiesLogin(t, rig)

	adder.StartErr = fmt.Errorf("open secrets: %w", secrets.ErrLocked)

	drain(t, rig.model, rig.model.openEdit(boardYouTubeKey))

	edit, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)

	// From the Name field to the Google account row, which space checks, then its fields.
	for range 4 {
		rig.send(t, keyCode(tea.KeyTab))
	}

	rig.send(t, keyCode(tea.KeySpace))
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, tea.PasteMsg{Content: designtest.BoardClientID})
	rig.send(t, keyCode(tea.KeyTab))
	rig.send(t, tea.PasteMsg{Content: designtest.BoardClientSecret})

	_, start := rig.model.Update(keyCode(tea.KeyEnter))
	require.NotNil(t, start)

	_, handover := rig.model.Update(start())
	require.NotNil(t, handover)

	msg, ok := handover().(accountdialog.SecretsMsg)
	require.True(t, ok, "the save hands over to the secrets store")
	assert.Equal(t, boardYouTubeKey, msg.Key)
	assert.Same(t, edit, rig.model.view.dialog, "the dialog stays until the flow opens it again")

	adder.StartErr = nil

	assert.NotNil(t, rig.model.reopenAccount(&msg))

	again, ok := rig.model.view.dialog.(*accountdialog.Dialog)
	require.True(t, ok)
	assert.NotSame(t, edit, again)
	assert.Contains(t, drawnDialog(t, again), "Edit YouTube")
	assert.Equal(t, youtubekind.ModeBoth, youTubeMode(t, again))

	gone := msg
	gone.Key = "youtube:99"

	assert.Nil(t, rig.model.reopenAccount(&gone))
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
// gate's, until a dialog shows. The dialog's own calls are left unrun.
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

	_, cmd := m.Update(msg)
	pending := []tea.Cmd{cmd}

	for len(pending) > 0 && m.view.dialog == nil {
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
//   - tuiview.SecretsMsg: the gate's ask.
func gated(then tea.Msg) tuiview.SecretsMsg {
	return tuiview.SecretsMsg{Then: then, Err: nil}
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
		{name: "navidrome", then: accountAddMsg{kind: accountdialog.Subsonic()}},
		{name: "jellyfin", then: accountAddMsg{kind: accountdialog.Jellyfin()}},
		{name: "plex", then: accountAddMsg{kind: accountdialog.Plex()}},
		{name: "sign in", then: accountSignInMsg{key: "zed:9"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rig := gateRig(t, nil)
			openFlow(t, rig.model, gated(tt.then))
			assert.IsType(t, &accountdialog.Dialog{}, rig.model.view.dialog)

			direct := newFlowRig(t, false)
			direct.model.opts.Secrets = nil
			openFlow(t, direct.model, gated(tt.then))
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

	jellyfin := accountAddMsg{kind: accountdialog.Jellyfin()}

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
	return keyringdialog.New[tea.Msg](accountAddMsg{kind: accountdialog.Jellyfin()}, keyringdialog.FileControl,
		keyringdialog.WordsFor("linux"))
}

// keyringOnContinue returns the board's dialog with the focus on Continue and the encrypted file
// still chosen, as shift+tab leaves it.
func keyringOnContinue() *keyringdialog.Dialog[tea.Msg] {
	d := keyringBoard()
	d.Key(keymap.PrevFocus, "")

	return d
}
