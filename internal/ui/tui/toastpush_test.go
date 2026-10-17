// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// TestFailureToast covers the toast each failure shows: fixed copy for the audio device and a
// missing ffmpeg, the caller's title over a pointer to the log for the rest, and none for the
// failures the user causes or that a closing TUI leaves.
func TestFailureToast(t *testing.T) {
	t.Parallel()

	// tests lists each failure with the toast it shows.
	tests := []struct {
		// name names the case.
		name string
		// err is the failure.
		err error
		// title is the toast's title, or "" for no toast.
		title string
		// body is the toast's body.
		body string
	}{
		{name: "no failure", err: nil},
		{name: "nothing playing", err: fmt.Errorf("seek: %w", playback.ErrNothingPlaying)},
		{name: "not seekable", err: fmt.Errorf("seek: %w", audio.ErrNotSeekable)},
		{name: "not current", err: fmt.Errorf("seek: %w", audio.ErrNotCurrent)},
		{name: "entry gone", err: fmt.Errorf("remove: %w", playback.ErrNotFound)},
		{name: "closed", err: fmt.Errorf("play: %w", playback.ErrClosed)},
		{name: "canceled", err: fmt.Errorf("play: %w", context.Canceled)},
		{
			name: "device", err: fmt.Errorf("audio output: %w: busy", audio.ErrDevice),
			title: toastDeviceTitle, body: toastDeviceBody,
		},
		{
			name: "ffmpeg", err: fmt.Errorf("play %q: %w", "Song", audio.ErrNeedsFFmpeg),
			title: toastFFmpegTitle, body: toastFFmpegBody,
		},
		{name: "anything else", err: errRefused, title: toastPlayTitle, body: toastLogBody},
		{
			name: "an entry that would not play",
			err: errors.Join(
				&playback.PlayError{Err: errRefused, Op: "open", Title: "Dead Air", ID: 3},
				&playback.PlayError{Err: errRefused, Op: "open", Title: "Groove Salad", ID: 4},
			),
			title: toastPlayTitle + " Dead Air", body: toastLogBody,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			title, body, ok := failureToast(tt.err, toastPlayTitle)

			assert.Equal(t, tt.title != "", ok)
			assert.Equal(t, tt.title, title)
			assert.Equal(t, tt.body, body)
		})
	}
}

// TestToastsInModel covers the failures the model shows as toasts: a refused controller call, a
// new playback error once however many snapshots carry it, the toast's timer leaving an info
// toast, and esc dismissing the stack before it reaches the view under it.
func TestToastsInModel(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)

	assert.Nil(t, press(t, m, tabPress(tabQueue)))

	_, cmd := m.Update(errMsg{err: errRefused})
	assert.Nil(t, cmd, "an error toast has no timer")
	assert.Equal(t, []string{toastPlayTitle}, titlesOf(&m.view.toasts))

	st := queueBoardState()
	st.Err = fmt.Errorf("play %q: %w", "Angel", audio.ErrNeedsFFmpeg)

	m.Update(stateMsg(st))
	m.Update(stateMsg(st))
	assert.Equal(t, []string{toastPlayTitle, toastFFmpegTitle}, titlesOf(&m.view.toasts), "one toast per new error")

	timer := m.view.toasts.push(toastInfo, "3 scrobbles queued", "Sent when Last.fm is reachable")
	require.NotNil(t, timer)
	m.Update(toastTickMsg{at: time.Now().Add(infoTimeout)})
	assert.Equal(t, []string{toastPlayTitle, toastFFmpegTitle}, titlesOf(&m.view.toasts), "the info toast left")

	press(t, m, keyCode(tea.KeyEscape))
	assert.Empty(t, m.view.toasts.shown)
	assert.Contains(t, plainFrame(m), "╭─ Queue", "esc dismissed the toasts rather than leave the view")
}

// TestPlayFailureToastNamesEntry covers the toast of an entry that would not play: it names the
// entry from its queue item, cut to the toast's width, and keeps the body that points at the log.
func TestPlayFailureToastNamesEntry(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	st := queueBoardState()
	long := strings.Repeat("Unfinished Sympathy ", 4)
	st.Err = &playback.PlayError{Err: errRefused, Op: "open", Title: long, ID: 1}

	m.Update(stateMsg(st))
	require.Equal(t, []string{toastPlayTitle + " " + long}, titlesOf(&m.view.toasts))

	frame := plainFrame(m)
	assert.Contains(t, frame, "× Could not play Unfinished Sympathy Unfini… ─╮")
	assert.Contains(t, frame, toastLogBody)
}

// TestPlayFailureToastWhileSkipping covers a play whose entries fail to open one after another,
// which the controller reports in the state rather than in the play's answer: the toast names
// the chosen entry, which failed first, and shows once while the error grows with the entries
// tried after it.
func TestPlayFailureToastWhileSkipping(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	first := &playback.PlayError{Err: errRefused, Op: "open", Title: "Angel", ID: 1}
	second := &playback.PlayError{Err: errRefused, Op: "open", Title: "Risingson", ID: 2}

	st := queueBoardState()
	st.Loading, st.Status, st.Err = true, playback.StatusPlaying, first
	m.Update(stateMsg(st))

	st.Err = errors.Join(first, second)
	m.Update(stateMsg(st))

	st.Loading, st.Status = false, playback.StatusStopped
	m.Update(stateMsg(st))

	assert.Equal(t, []string{toastPlayTitle + " Angel"}, titlesOf(&m.view.toasts))
}

// TestSignInToasts covers the warnings for the servers that need signing in to: Init warns of
// those that need it from the start, a Plex server as not linked and any other by its name, and
// a server that comes to need it later is warned of once.
func TestSignInToasts(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser("local", 5, 5), listingBrowser("server:1", 5, 5),
		listingBrowser("server:2", 5, 5))

	m.lineup.list[1].Status, m.lineup.list[1].Kind = StatusSignIn, accounts.KindPlex
	m.lineup.list[2].Kind = accounts.KindSubsonic
	m.listSources()

	require.NotNil(t, m.Init(), "the warnings have timers")
	assert.Equal(t, []string{toastPlexTitle}, titlesOf(&m.view.toasts))

	_, gen := m.lineup.generation()

	_, cmd := m.Update(tracksMsg{
		loadErr: fmt.Errorf("load album: %w", sources.ErrSignIn), playErr: nil, key: "server:2", gen: gen,
	})
	assert.NotNil(t, cmd, "the new warning has a timer")
	assert.Equal(t, []string{toastPlexTitle, toastAlbumTitle, "server 2" + toastSignInSuffix}, titlesOf(&m.view.toasts))

	_, cmd = m.Update(tracksMsg{
		loadErr: fmt.Errorf("load album: %w", sources.ErrSignIn), playErr: nil, key: "server:2", gen: gen,
	})
	assert.Nil(t, cmd, "a server that still needs signing in to is not warned of again")
}
