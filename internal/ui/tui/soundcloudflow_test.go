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
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/soundcloudtest"
)

// soundcloudRig returns the flow rig with a fake SoundCloud adder, on the Sources view.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *flowRig: the rig.
//   - *fakeSoundCloud: the adder.
func soundcloudRig(t *testing.T) (*flowRig, *fakeSoundCloud) {
	t.Helper()

	rig := newFlowRig(t, false)
	adder := newFakeSoundCloud(t)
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
	tested := &testedServer{err: nil, tests: 0}
	adder.src.Searcher = tested

	rig.send(t, keyRune('n'))

	for range 3 {
		rig.send(t, keyRune('j'))
	}

	rig.send(t, keyCode(tea.KeyEnter))

	dialog, ok := rig.model.view.dialog.(*soundcloudDialog)
	require.True(t, ok)

	send(rig.model, tea.PasteMsg{Content: soundcloudtest.ClientID})
	send(rig.model, keyCode(tea.KeyTab))
	send(rig.model, tea.PasteMsg{Content: soundcloudtest.ClientSecret})

	wait := send(rig.model, only(t, send(rig.model, keyCode(tea.KeyEnter))))
	require.NotNil(t, wait)
	require.Equal(t, soundcloudAuthorize, dialog.phase)

	send(rig.model, tea.PasteMsg{Content: authorized(t, adder.fake, dialog.link)})
	assert.Nil(t, send(rig.model, only(t, send(rig.model, keyCode(tea.KeyEnter)))))

	rig.send(t, only(t, wait))

	assert.Nil(t, rig.model.view.dialog, "the add closed the dialog")

	added, ok := rig.model.lineup.byKey(boardSoundCloudKey)
	require.True(t, ok)
	assert.Equal(t, "SoundCloud", added.Name)
	assert.Equal(t, 1, tested.tests, "the new source is tested at once")
	assert.Equal(t, []string{"start " + soundcloudtest.ClientID, "add nick"}, adder.called())
}

// TestAddSoundCloudGate covers the add going through the secrets gate: SoundCloud's entry asks
// the secrets store first, opening the dialog once it opens, and the No keyring available dialog
// in its place while no keyring answers.
func TestAddSoundCloudGate(t *testing.T) {
	t.Parallel()

	flow := serverFlow{form: nil, key: "", kind: flowSoundCloud}

	rig := gateRig(t, nil)
	rig.model.opts.SoundCloud = newFakeSoundCloud(t)

	check := rig.model.withSecrets(flow)
	assert.Nil(t, rig.model.view.dialog, "nothing opens before the store answers")

	rig.send(t, check())
	assert.IsType(t, &soundcloudDialog{}, rig.model.view.dialog)

	locked := gateRig(t, fmt.Errorf("open secrets: %w", secrets.ErrUnavailable))
	locked.model.opts.SoundCloud = newFakeSoundCloud(t)
	locked.send(t, locked.model.withSecrets(flow)())

	keyring, ok := locked.model.view.dialog.(*keyringDialog)
	require.True(t, ok, "the keyring dialog opens in the dialog's place")
	assert.Equal(t, flow, keyring.flow)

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

	start := send(rig.model, signInMsg{key: boardSoundCloudKey})

	dialog, ok := rig.model.view.dialog.(*soundcloudDialog)
	require.True(t, ok)
	assert.Equal(t, "Sign in to SoundCloud", dialog.title)
	assert.Equal(t, soundcloudAuthorize, dialog.phase)

	wait := send(rig.model, only(t, start))
	assert.NotNil(t, wait)
	assert.NotNil(t, dialog.link)
	assert.Equal(t, []string{"start again " + boardSoundCloudKey}, adder.called())

	assert.True(t, rig.model.view.sources.signsIn(new(boardSoundCloudSource())), "enter on the card signs in")
}

// TestSoundCloudRenameFromCard covers Edit on a SoundCloud card: the Edit dialog renames the
// source, which keeps its place and its sign-in under the new name and is tested at once.
func TestSoundCloudRenameFromCard(t *testing.T) {
	t.Parallel()

	rig, adder := soundcloudRig(t)
	tested := &testedServer{err: nil, tests: 0}
	src := boardSoundCloudSource()
	src.Searcher = tested
	rig.model.lineup.add(src)

	rig.send(t, editSourceMsg{key: boardSoundCloudKey})

	dialog, ok := rig.model.view.dialog.(*soundcloudRenameDialog)
	require.True(t, ok)
	assert.Equal(t, "Edit SoundCloud", dialog.title)

	send(rig.model, keyCode(tea.KeyEnd))
	send(rig.model, tea.PasteMsg{Content: "-work"})
	rig.send(t, keyCode(tea.KeyEnter))

	assert.Nil(t, rig.model.view.dialog)

	renamed, ok := rig.model.lineup.byKey(boardSoundCloudKey)
	require.True(t, ok)
	assert.Equal(t, "SoundCloud-work", renamed.Name)
	assert.Same(t, tested, renamed.Searcher, "the source keeps its session")
	assert.Equal(t, 1, tested.tests)
	assert.Equal(t, []string{"rename " + boardSoundCloudKey + " SoundCloud-work"}, adder.called())
}

// TestSoundCloudOutcomes covers the outcomes the model takes in whatever dialog shows: a failed
// add is logged, a canceled one says nothing, a sign-in again replaces the source, and a start
// whose dialog closed stops listening.
func TestSoundCloudOutcomes(t *testing.T) {
	t.Parallel()

	rig, adder := soundcloudRig(t)

	rig.send(t, soundcloudAddedMsg{err: errors.New("store down"), owner: nil, src: Source{}, gen: 0, relinked: false})
	assert.Contains(t, rig.log.String(), "could not save the SoundCloud source")

	rig.send(t, soundcloudAddedMsg{err: context.Canceled, owner: nil, src: Source{}, gen: 0, relinked: false})

	rig.model.lineup.add(boardSoundCloudSource())

	relinked := boardSoundCloudSource()
	relinked.Status = StatusUnchecked
	rig.send(t, soundcloudAddedMsg{err: nil, owner: nil, src: relinked, gen: 0, relinked: true})

	_, ok := rig.model.lineup.byKey(boardSoundCloudKey)
	assert.True(t, ok)

	rig.send(t, soundcloudRenamedMsg{err: errors.New("taken"), owner: nil, src: Source{}, gen: 0})
	assert.Contains(t, rig.log.String(), "could not rename the SoundCloud source")

	link, err := adder.StartSoundCloud(t.Context(), secrets.New(soundcloudtest.ClientID),
		secrets.New(soundcloudtest.ClientSecret))
	require.NoError(t, err)

	redirect := link.Redirect()
	closedDialog := newSoundCloudDialog(t.Context(), adder, testRun(t))

	rig.send(t, soundcloudStartedMsg{err: nil, link: link, owner: closedDialog, gen: 1})
	assert.False(t, listening(t, redirect), "a start whose dialog closed stops listening")
}
