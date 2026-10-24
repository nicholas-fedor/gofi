// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/roster"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	keyringdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/keyring"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	soundclouddialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// soundcloudRig returns the flow rig with a fake SoundCloud adder, on the Sources view.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *flowRig: the rig.
//   - *designtest.SoundCloud[roster.Source]: the adder.
func soundcloudRig(t *testing.T) (*flowRig, *designtest.SoundCloud[roster.Source]) {
	t.Helper()

	rig := newFlowRig(t, false)
	adder := designtest.NewSoundCloud(t, boardSoundCloudSource())
	rig.model.opts.SoundCloud = adder

	rig.send(t, tabPress(tabSources))

	return rig, adder
}

// only returns the message of a command that delivers one, failing the test for a batch of
// several.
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

// TestAddSoundCloudFlow covers adding SoundCloud from the Sources view: the add source menu's
// SoundCloud entry opens the Add SoundCloud dialog, Add source starts the sign-in, the address
// the browser ended on pasted in approves it while the wait runs, the wait then adds the source
// once, the dialog closes, and the source joins the sources and is tested at once.
func TestAddSoundCloudFlow(t *testing.T) {
	t.Parallel()

	rig, adder := soundcloudRig(t)
	tested := &designtest.TestedServer{Err: nil, Tests: 0}
	adder.Source.Searcher = tested

	rig.send(t, keyRune('n'))

	for range 3 {
		rig.send(t, keyRune('j'))
	}

	rig.send(t, keyCode(tea.KeyEnter))

	dialog, ok := rig.model.view.dialog.(*soundclouddialog.Dialog[roster.Source])
	require.True(t, ok)

	send(rig.model, tea.PasteMsg{Content: soundcloudtest.ClientID})
	send(rig.model, keyCode(tea.KeyTab))
	send(rig.model, tea.PasteMsg{Content: soundcloudtest.ClientSecret})

	wait := send(rig.model, only(t, send(rig.model, keyCode(tea.KeyEnter))))
	require.NotNil(t, wait)
	require.Contains(t, drawnDialog(t, dialog), "and allow gofi.", "the dialog waits for the user to allow gofi")
	require.Len(t, adder.Links(), 1)

	send(rig.model, tea.PasteMsg{Content: adder.Fake.Approve(t, adder.Links()[0].URL())})
	assert.Nil(t, send(rig.model, only(t, send(rig.model, keyCode(tea.KeyEnter)))))

	rig.send(t, only(t, wait))

	assert.Nil(t, rig.model.view.dialog, "the add closed the dialog")

	added, ok := rig.model.lineup.byKey(boardSoundCloudKey)
	require.True(t, ok)
	assert.Equal(t, "SoundCloud", added.Name)
	assert.Equal(t, 1, tested.Tests, "the new source is tested at once")
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID, "add nick"}, adder.Called())
}

// TestAddSoundCloudGate covers the add going through the secrets gate: SoundCloud's entry asks
// the secrets store first, opening the dialog once it opens, and the No keyring available dialog
// in its place while no keyring answers.
func TestAddSoundCloudGate(t *testing.T) {
	t.Parallel()

	flow := serverFlow{form: nil, key: "", kind: flowSoundCloud}

	rig := gateRig(t, nil)
	rig.model.opts.SoundCloud = designtest.NewSoundCloud(t, boardSoundCloudSource())

	check := rig.model.withSecrets(flow)
	assert.Nil(t, rig.model.view.dialog, "nothing opens before the store answers")

	rig.send(t, check())
	assert.IsType(t, &soundclouddialog.Dialog[roster.Source]{}, rig.model.view.dialog)

	locked := gateRig(t, fmt.Errorf("open secrets: %w", secrets.ErrUnavailable))
	locked.model.opts.SoundCloud = designtest.NewSoundCloud(t, boardSoundCloudSource())
	locked.send(t, locked.model.withSecrets(flow)())

	keyring, ok := locked.model.view.dialog.(*keyringdialog.Dialog[serverFlow])
	require.True(t, ok, "the keyring dialog opens in the dialog's place")
	assert.Equal(t, flow, keyring.Flow())

	none := newFlowRig(t, false)
	none.model.withSecrets(flow)
	assert.Nil(t, none.model.view.dialog, "a model with nothing to add SoundCloud with opens nothing")
}

// TestSoundCloudSignInFromCard covers Sign in on a SoundCloud card: the dialog opens on the wait,
// titled Sign in to and the source's name, and starts the sign-in with the app the source keeps.
func TestSoundCloudSignInFromCard(t *testing.T) {
	t.Parallel()

	rig, adder := soundcloudRig(t)
	rig.model.lineup.add(boardSoundCloudSource())

	start := send(rig.model, signin.AgainMsg{Key: boardSoundCloudKey})

	dialog, ok := rig.model.view.dialog.(*soundclouddialog.Dialog[roster.Source])
	require.True(t, ok)
	shown := drawnDialog(t, dialog)
	assert.Contains(t, shown, "Sign in to SoundCloud")
	assert.Contains(t, shown, "and allow gofi.", "the dialog opens on the wait")

	wait := send(rig.model, only(t, start))
	assert.NotNil(t, wait)
	assert.Len(t, adder.Links(), 1, "the sign-in started")
	assert.Equal(t, []string{"start again " + boardSoundCloudKey}, adder.Called())

	rig.model.view.sources.Follow(boardSoundCloudKey)

	enter, _ := rig.model.view.sources.Key(keymap.Enter)
	require.NotNil(t, enter)
	assert.Equal(t, signin.AgainMsg{Key: boardSoundCloudKey}, enter(), "enter on the card signs in")
}

// TestSoundCloudRenameFromCard covers Edit on a SoundCloud card: the Edit dialog renames the
// source, which keeps its place and its sign-in under the new name and is tested at once.
func TestSoundCloudRenameFromCard(t *testing.T) {
	t.Parallel()

	rig, adder := soundcloudRig(t)
	tested := &designtest.TestedServer{Err: nil, Tests: 0}
	src := boardSoundCloudSource()
	src.Searcher = tested
	rig.model.lineup.add(src)

	rig.send(t, sourcesview.EditAskMsg{Key: boardSoundCloudKey})

	dialog, ok := rig.model.view.dialog.(*soundclouddialog.RenameDialog)
	require.True(t, ok)
	assert.Contains(t, drawnDialog(t, dialog), "Edit SoundCloud")

	send(rig.model, keyCode(tea.KeyEnd))
	send(rig.model, tea.PasteMsg{Content: "-work"})
	rig.send(t, keyCode(tea.KeyEnter))

	assert.Nil(t, rig.model.view.dialog)

	renamed, ok := rig.model.lineup.byKey(boardSoundCloudKey)
	require.True(t, ok)
	assert.Equal(t, "SoundCloud-work", renamed.Name)
	assert.Same(t, tested, renamed.Searcher, "the source keeps its session")
	assert.Equal(t, 1, tested.Tests)
	assert.Equal(t, []string{"rename " + boardSoundCloudKey + " SoundCloud-work"}, adder.Called())
}

// TestSoundCloudOutcomes covers the outcomes the model takes in whatever dialog shows: a failed
// add is logged, a canceled one says nothing, a sign-in again replaces the source, and a start
// whose dialog closed stops listening.
func TestSoundCloudOutcomes(t *testing.T) {
	t.Parallel()

	rig, adder := soundcloudRig(t)

	rig.send(t, soundclouddialog.AddedMsg[roster.Source]{Err: errors.New("store down"), Owner: nil, Source: roster.Source{}, Gen: 0})
	assert.Contains(t, rig.log.String(), "could not save the SoundCloud source")

	rig.send(t, soundclouddialog.AddedMsg[roster.Source]{Err: context.Canceled, Owner: nil, Source: roster.Source{}, Gen: 0})

	rig.model.lineup.add(boardSoundCloudSource())

	relinked := boardSoundCloudSource()
	relinked.Status = accounts.StatusUnchecked
	rig.send(t, soundclouddialog.AddedMsg[roster.Source]{Err: nil, Owner: nil, Source: relinked, Gen: 0, Relinked: true})

	_, ok := rig.model.lineup.byKey(boardSoundCloudKey)
	assert.True(t, ok)

	rig.send(t, soundclouddialog.RenamedMsg{Err: errors.New("taken"), Owner: nil, Key: boardSoundCloudKey, Gen: 0})
	assert.Contains(t, rig.log.String(), "could not rename the SoundCloud source")

	closedDialog := soundclouddialog.NewSignIn(soundclouddialog.Deps[roster.Source]{
		Parent: t.Context(), Adder: adder, Renamer: adder, Run: testRun(t),
	}, &signin.Source{Key: boardSoundCloudKey, Name: soundcloud.Name, URL: "", User: ""})
	start := closedDialog.Open()
	require.NotNil(t, start)

	started := start()
	require.Len(t, adder.Links(), 1)

	redirect := adder.Links()[0].Redirect()

	rig.send(t, started)
	assert.False(t, designtest.Listening(t, redirect), "a start whose dialog closed stops listening")
}
