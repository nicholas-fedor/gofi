// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// waitingLinker is a scrobble linker whose Last.fm wait lasts until its context ends. It reads
// nothing of the link it is given, which the dialog forgets while the wait runs, so the race
// detector watches the dialog alone rather than a mock that prints its arguments.
type waitingLinker struct{}

// The fake stands in for the admin.
var _ ScrobbleLinker = waitingLinker{}

// LinkListenBrainz does nothing.
func (waitingLinker) LinkListenBrainz(context.Context, secrets.Secret) (string, error) {
	return "", nil
}

// ScrobbleStatuses reports nothing.
func (waitingLinker) ScrobbleStatuses(context.Context) ([]scrobble.Status, error) { return nil, nil }

// StartLastfm starts nothing.
func (waitingLinker) StartLastfm(context.Context, secrets.Secret, secrets.Secret) (*scrobble.LastfmLink, error) {
	return nil, errFake
}

// UnlinkScrobble does nothing.
func (waitingLinker) UnlinkScrobble(context.Context, string) error { return nil }

// WaitLastfm waits until ctx ends.
func (waitingLinker) WaitLastfm(ctx context.Context, _ *scrobble.LastfmLink) (string, error) {
	<-ctx.Done()

	return "", ctx.Err()
}

// TestLastfmDialogStartFails covers the form refusing an empty field, and a refused API account
// going back to the form to say so, with the focus on the API key.
func TestLastfmDialogStartFails(t *testing.T) {
	t.Parallel()

	linker := mocks.NewMockScrobbleLinker(t)
	linker.EXPECT().StartLastfm(mock.Anything, mock.Anything, mock.Anything).
		Return(nil, &lastfm.APIError{Message: "Invalid API key", Code: 10}).Once()

	dialog := newLastfmDialog(t.Context(), linker, testRun(t))

	dialog.Click(lastfmContinueControl)
	assert.Equal(t, form.Status{Text: "Enter the API key", Tone: form.ToneFailed}, dialog.status)

	dialog.focus.At = lastfmKeyControl
	dialog.Paste("k-wrong")
	dialog.Click(lastfmContinueControl)
	assert.Equal(t, form.Status{Text: "Enter the shared secret", Tone: form.ToneFailed}, dialog.status)

	dialog.focus.At = lastfmSecretControl
	dialog.Paste("s-wrong")

	cmd, _ := dialog.Key(keymap.Enter, "")
	require.NotNil(t, cmd)

	again, _, ok := dialog.Land(cmd())
	assert.True(t, ok)
	assert.Nil(t, again)
	assert.Equal(t, lastfmForm, dialog.phase)
	assert.Equal(t, form.Status{Text: wrongAPIAccountCopy, Tone: form.ToneFailed}, dialog.status)
	assert.Equal(t, lastfmKeyControl, dialog.focus.At)
}

// TestLastfmDialogWaitEnds covers the wait ending without a link: the user not allowing gofi in
// time, another failure, which says what failed, and a wait the dialog stopped itself, which
// changes nothing.
func TestLastfmDialogWaitEnds(t *testing.T) {
	t.Parallel()

	// tests lists the wait's failures and the status line each leaves.
	tests := []struct {
		name string
		err  error
		want form.Status
	}{
		{"not allowed", lastfm.ErrNotAllowed, form.Status{Text: notAllowedCopy, Tone: form.ToneFailed}},
		{"timed out", context.DeadlineExceeded, form.Status{Text: notAllowedCopy, Tone: form.ToneFailed}},
		{"failed", errFake, form.Status{Text: "Fake failure", Tone: form.ToneFailed}},
		{"stopped", context.Canceled, form.Status{Text: signin.WaitingCopy, Tone: form.ToneBusy}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dialog := newLastfmDialog(t.Context(), nil, testRun(t))
			dialog.started(&lastfmStartedMsg{err: nil, link: startedLink(t), owner: dialog, gen: 0})

			assert.Nil(t, dialog.linked(&lastfmLinkedMsg{err: tt.err, owner: dialog, user: "", gen: 0}))
			assert.Equal(t, tt.want, dialog.status)
			assert.Nil(t, dialog.cancel, "the wait stopped")
		})
	}
}

// TestLastfmDialogStopsTheWait covers closing the dialog stopping the wait it runs.
func TestLastfmDialogStopsTheWait(t *testing.T) {
	t.Parallel()

	dialog := newLastfmDialog(t.Context(), waitingLinker{}, testRun(t))
	wait := dialog.started(&lastfmStartedMsg{err: nil, link: startedLink(t), owner: dialog, gen: 0})

	done := make(chan tea.Msg, 1)

	go func() { done <- wait() }()

	dialog.Release()

	msg, ok := (<-done).(lastfmLinkedMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, context.Canceled)
	assert.Contains(t, msg.err.Error(), "canceled")
}
