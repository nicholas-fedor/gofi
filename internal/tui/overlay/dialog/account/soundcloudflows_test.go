// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account_test

import (
	"errors"
	"fmt"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// soundcloudRig returns the flow rig over the fake accounts, on the Sources view.
//
// Parameters:
//   - t: the test.
//   - accts: the fake accounts, from soundcloudAccounts.
//
// Returns:
//   - *flowRig: the rig.
//   - *accountstest.SoundCloud: the fake accounts' SoundCloud adder.
func soundcloudRig(t *testing.T, accts *accountstest.Accounts) (*flowRig, *accountstest.SoundCloud) {
	t.Helper()

	flow := newFlowRig(t, accts, nil)
	flow.Press(panelview.TabSources.Key())

	return flow, accts.SoundCloud
}

// only returns the message of a command that delivers one.
//
// It fails the test for a batch of several.
//
// Parameters:
//   - t: the test.
//   - cmd: the command.
//
// Returns:
//   - tea.Msg: the message.
func only(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()

	require.NotNil(t, cmd)

	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		var kept []tea.Cmd

		for _, each := range batch {
			if each != nil {
				kept = append(kept, each)
			}
		}

		require.Len(t, kept, 1)

		return only(t, kept[0])
	}

	return msg
}

// TestAddSoundCloudFlow covers adding SoundCloud from the Sources view.
//
// The add source menu's SoundCloud entry opens the Add SoundCloud dialog. Add source starts the
// sign-in. The user pastes in the address the browser ended on while the wait runs. That address
// approves the sign-in. The wait then adds the source once, and the dialog closes. The source joins
// the sources and is tested at once.
func TestAddSoundCloudFlow(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		flow, adder := soundcloudRig(t, soundcloudAccounts(t))
		tested := &accountstest.TestedServer{Err: nil, Tests: 0}
		adder.Source.Searcher, adder.Source.Test = tested, tested.Test

		require.NotContains(t, flow.Frame(), soundcloudName, "no source is named SoundCloud yet")

		flow.Press("n", "j", "j", "j", "enter")
		require.Contains(t, flow.Frame(), "Add SoundCloud")

		flow.Send(tea.PasteMsg{Content: soundcloudtest.ClientID})
		flow.Press("tab")
		flow.Send(tea.PasteMsg{Content: soundcloudtest.ClientSecret})

		wait := flow.Update(only(t, flow.Update(flow.Key("enter"))))
		require.NotNil(t, wait)
		require.Contains(t, flow.Frame(), "and allow gofi.", "the dialog waits for the user to allow gofi")
		require.Len(t, adder.Prompts(), 1)

		flow.Send(tea.PasteMsg{Content: adder.Fake.Approve(t, adder.Prompts()[0].URL)})
		assert.Nil(t, flow.Update(only(t, flow.Update(flow.Key("enter")))))

		flow.Send(only(t, wait))

		shown := flow.Frame()
		assert.NotContains(t, shown, "Add SoundCloud", "the add closed the dialog")
		assert.NotContains(t, shown, "and allow gofi.", "the add closed the dialog")
		assert.Contains(t, shown, "● SoundCloud", "the sidebar lists the new source")
		assert.Contains(t, shown, "─ SoundCloud ─ SoundCloud ─", "the Sources view shows the new source's card")
		assert.Equal(t, 1, tested.Tests, "the new source is tested at once")
		assert.Equal(t, []string{"start " + soundcloudtest.ClientID, "add nick"}, adder.Called())
	})
}

// TestAddSoundCloudGate covers the add of SoundCloud going through the secrets gate.
//
// SoundCloud's entry asks the secrets store first. The Add SoundCloud dialog opens once the store
// opens. While no keyring answers, the No keyring available dialog opens in its place. Retrying the
// keyring once it answers opens the Add SoundCloud dialog. A TUI with nothing to add SoundCloud
// with opens nothing.
func TestAddSoundCloudGate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		flow := ask.AddSourceMsg{Kind: accounts.KindSoundCloud}
		title := "Add SoundCloud"

		open := gateRig(t, soundcloudAccounts(t), nil)

		before := open.Frame()
		check := open.Update(ask.SecretsMsg{Then: flow, Err: nil})
		assert.Equal(t, before, open.Frame(), "nothing opens before the store answers")

		open.Run(check)
		assert.Contains(t, open.Frame(), title)

		locked := gateRig(t, soundcloudAccounts(t), fmt.Errorf("open secrets: %w", secrets.ErrUnavailable), nil)
		locked.Send(ask.SecretsMsg{Then: flow, Err: nil})

		shown := locked.Frame()
		require.Contains(t, shown, keyringTitle, "the keyring dialog opens in the dialog's place")
		assert.NotContains(t, shown, title)

		locked.Press("down", "enter")
		assert.Contains(t, locked.Frame(), title, "the keyring dialog holds the add of SoundCloud")

		none := newFlowRig(t, soundcloudAccounts(t), func(opts *assembly.Options) { opts.SignIn = nil })
		before = none.Frame()
		none.Send(ask.SecretsMsg{Then: flow, Err: nil})
		assert.Equal(t, before, none.Frame(), "a model with nothing to add SoundCloud with opens nothing")
	})
}

// TestSoundCloudSignInFromCard covers Sign in on a SoundCloud card.
//
// The dialog is titled Sign in to and the source's name. It opens on the wait. It starts the
// sign-in with the app the source keeps. Enter on the card requests the same sign-in.
func TestSoundCloudSignInFromCard(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		flow, adder := soundcloudRig(t, soundcloudAccounts(t))
		flow.Put(new(soundcloudSource()))

		start := openFlow(t, flow.Rig, ask.AgainMsg{Key: soundcloudKey}, "Sign in to SoundCloud")

		assert.Contains(t, flow.Frame(), "and allow gofi.", "the dialog opens on the wait")

		wait := flow.Update(only(t, start))
		assert.NotNil(t, wait)
		assert.Len(t, adder.Prompts(), 1, "the sign-in started")
		assert.Equal(t, []string{"start again " + soundcloudKey}, adder.Called())

		flow.Press("esc")
		require.NotContains(t, flow.Frame(), "Sign in to SoundCloud", "esc closed the dialog")

		flow.Press("j")

		designtest.AssertSignIn(t, soundcloudKey, only(t, flow.Update(flow.Key("enter"))))
	})
}

// TestSoundCloudRenameFromCard covers Edit on a SoundCloud card.
//
// The Edit dialog renames the source. The source keeps its place and its sign-in under the new
// name. It is tested at once. A search then runs on the searcher the source had before the
// rename.
func TestSoundCloudRenameFromCard(t *testing.T) {
	t.Parallel()

	accts := soundcloudAccounts(t)

	synctest.Test(t, func(t *testing.T) {
		flow, adder := soundcloudRig(t, accts)
		tested := &accountstest.TestedServer{Err: nil, Tests: 0}
		searcher := &countingSearcher{TestedServer: tested, searches: 0}
		src := soundcloudSource()
		src.Searcher, src.Test = searcher, tested.Test
		flow.Put(&src)

		flow.Press("j", "e")
		require.Contains(t, flow.Frame(), "Edit SoundCloud")

		flow.Send(flow.Key("end"))
		flow.Send(tea.PasteMsg{Content: "-work"})
		flow.Press("enter")

		shown := flow.Frame()
		assert.NotContains(t, shown, "Edit SoundCloud", "the rename closed the dialog")
		assert.Contains(t, shown, "─ SoundCloud-work ─ SoundCloud ─", "the card shows the new name")
		assert.Equal(t, 1, tested.Tests)
		assert.Equal(t, []string{"rename " + soundcloudKey + " SoundCloud-work"}, adder.Called())

		require.Zero(t, searcher.searches)
		flow.Press("/", "x")
		assert.Positive(t, searcher.searches, "the source keeps its session")
	})
}

// TestSoundCloudOutcomes covers the outcomes the TUI takes in whatever dialog shows.
//
// A failed rename is logged. The rename of a source the TUI no longer lists changes nothing. A
// start whose dialog closed stops listening.
func TestSoundCloudOutcomes(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		flow, adder := soundcloudRig(t, soundcloudAccounts(t))

		assert.Nil(t, flow.Update(ask.SourceRenamedMsg{
			Err: errors.New("taken"), Owner: nil, Key: soundcloudKey, Name: "", Gen: 0,
		}))
		assert.Contains(t, flow.log.String(), "could not rename the source")

		assert.Nil(t, flow.Update(ask.SourceRenamedMsg{
			Err: nil, Owner: nil, Key: soundcloudKey, Name: "", Gen: 0,
		}), "a source the TUI no longer lists keeps nothing to rename")

		_, start := designtest.Opened(t, account.Spec(account.Deps{Accounts: flow.accts}),
			&dialog.Runtime{Ctx: t.Context(), Run: designtest.Run(t), Now: nil},
			ask.SignInSourceMsg{
				Kind:   accounts.KindSoundCloud,
				Source: ask.Source{Key: soundcloudKey, Name: soundcloudName, URL: "", User: "", Method: ""},
			})
		require.NotNil(t, start)

		started := start()
		require.Len(t, adder.Prompts(), 1)

		redirect := adder.Prompts()[0].Redirect

		flow.Send(started)
		assert.False(t, accountstest.Listening(t, redirect), "a start whose dialog closed stops listening")
	})
}
