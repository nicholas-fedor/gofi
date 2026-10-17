// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
)

// pushed is a toast as a test pushes it.
type pushed struct {
	// title is the toast's title.
	title string
	// body is the toast's body.
	body string
	// kind is the toast's kind.
	kind toastKind
}

// stackOf returns the toasts a stack shows, oldest first, without their deadlines.
//
// Parameters:
//   - state: the stack.
//
// Returns:
//   - []pushed: the kind, title and body of each toast.
func stackOf(state *toastState) []pushed {
	out := make([]pushed, 0, len(state.shown))
	for _, shown := range state.shown {
		out = append(out, pushed{title: shown.title, body: shown.body, kind: shown.kind})
	}

	return out
}

// runTick runs a toast timer and returns the message it delivers.
//
// Parameters:
//   - t: the test.
//   - cmd: the timer.
//
// Returns:
//   - toastTickMsg: the message.
func runTick(t *testing.T, cmd tea.Cmd) toastTickMsg {
	t.Helper()

	require.NotNil(t, cmd)

	msg, ok := cmd().(toastTickMsg)
	require.True(t, ok, "the timer delivers a toastTickMsg")

	return msg
}

// TestToastPush covers the stack a run of pushes leaves: newest at the bottom, a toast with the
// kind and title of one shown replacing it with its new body, toasts of another kind or title
// kept apart, and a fourth toast pushing out the oldest timed toast, so errors stay, or the
// oldest error when only errors are left to drop.
func TestToastPush(t *testing.T) {
	t.Parallel()

	device := pushed{title: "Audio device unavailable", body: "ALSA: device busy", kind: toastError}
	plex := pushed{title: "Plex not linked", body: "Open Sources to sign in", kind: toastWarning}
	queued := pushed{title: "3 scrobbles queued", body: "Sent when Last.fm is reachable", kind: toastInfo}

	// tests lists each run of pushes with the stack it leaves.
	tests := []struct {
		// name names the case.
		name string
		// pushes are the toasts pushed, in order.
		pushes []pushed
		// want is the stack, oldest first.
		want []pushed
	}{
		{name: "one toast", pushes: []pushed{device}, want: []pushed{device}},
		{
			name:   "newest at the bottom",
			pushes: []pushed{device, plex, queued},
			want:   []pushed{device, plex, queued},
		},
		{
			name:   "identical toasts show once",
			pushes: []pushed{device, device, device},
			want:   []pushed{device},
		},
		{
			name: "a repeat takes the new body and moves to the bottom",
			pushes: []pushed{
				device, plex, {title: device.title, body: "Device unplugged", kind: toastError},
			},
			want: []pushed{plex, {title: device.title, body: "Device unplugged", kind: toastError}},
		},
		{
			name:   "the same title of another kind is another toast",
			pushes: []pushed{plex, {title: plex.title, body: plex.body, kind: toastError}},
			want:   []pushed{plex, {title: plex.title, body: plex.body, kind: toastError}},
		},
		{
			name: "the oldest timed toast leaves a full stack",
			pushes: []pushed{
				device, plex, queued, {title: "Library updated", body: "12 new albums", kind: toastInfo},
			},
			want: []pushed{device, queued, {title: "Library updated", body: "12 new albums", kind: toastInfo}},
		},
		{
			name: "a stack of errors drops its oldest error",
			pushes: []pushed{
				device,
				{title: "ffmpeg not installed", body: "Install it, then run gofi doctor", kind: toastError},
				{title: "Playback failed", body: "Track could not be opened", kind: toastError},
				queued,
			},
			want: []pushed{
				{title: "ffmpeg not installed", body: "Install it, then run gofi doctor", kind: toastError},
				{title: "Playback failed", body: "Track could not be opened", kind: toastError},
				queued,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var state toastState

			for _, item := range tt.pushes {
				state.push(item.kind, item.title, item.body)
			}

			assert.Equal(t, tt.want, stackOf(&state))
		})
	}
}

// TestToastTimers covers each kind's timer: info leaves after 4 s and warnings after 8 s, while
// an error starts no timer and stays however long the clock runs.
func TestToastTimers(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var state toastState

		start := time.Now()
		info := state.push(toastInfo, "3 scrobbles queued", "Sent when Last.fm is reachable")
		warning := state.push(toastWarning, "Plex not linked", "Open Sources to sign in")

		assert.Nil(t, state.push(toastError, "Audio device unavailable", "ALSA: device busy"))

		tick := runTick(t, info)
		assert.Equal(t, infoTimeout, tick.at.Sub(start))

		state.tick(tick)
		assert.Equal(t, []string{"Plex not linked", "Audio device unavailable"}, titlesOf(&state))

		tick = runTick(t, warning)
		assert.Equal(t, warningTimeout, tick.at.Sub(start))

		state.tick(tick)
		assert.Equal(t, []string{"Audio device unavailable"}, titlesOf(&state))

		time.Sleep(time.Hour)
		state.tick(toastTickMsg{at: time.Now()})
		assert.Equal(t, []string{"Audio device unavailable"}, titlesOf(&state), "an error stays")
	})
}

// TestToastRepushRestartsTimer covers a toast pushed again before its time is up: the first
// timer finds the later deadline and leaves the toast, and the second timer removes it.
func TestToastRepushRestartsTimer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var state toastState

		start := time.Now()
		first := state.push(toastWarning, "Plex not linked", "Open Sources to sign in")

		time.Sleep(5 * time.Second)

		second := state.push(toastWarning, "Plex not linked", "Open Sources to sign in")

		tick := runTick(t, first)
		assert.Equal(t, warningTimeout, tick.at.Sub(start))

		state.tick(tick)
		assert.Equal(t, []string{"Plex not linked"}, titlesOf(&state), "the first timer is stale")

		tick = runTick(t, second)
		assert.Equal(t, 5*time.Second+warningTimeout, tick.at.Sub(start))

		state.tick(tick)
		assert.Empty(t, state.shown)
	})
}

// TestToastKey covers esc clearing every toast, and the keys left for the rest of
// the TUI: esc over an empty stack and any other key over toasts.
func TestToastKey(t *testing.T) {
	t.Parallel()

	// tests lists each key press with whether the stack holds toasts and what the key does.
	tests := []struct {
		// name names the case.
		name string
		// key is the key press, as [tea.KeyPressMsg.String] names it.
		key string
		// toasts says whether the stack holds toasts before the key.
		toasts bool
		// handled is whether the key dismisses the toasts.
		handled bool
		// left is how many toasts the stack holds after the key.
		left int
	}{
		{name: "esc clears the stack", key: keymap.Esc, toasts: true, handled: true, left: 0},
		{name: "esc over no toasts", key: keymap.Esc, toasts: false, handled: false, left: 0},
		{name: "another key", key: "q", toasts: true, handled: false, left: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var state toastState

			if tt.toasts {
				state.push(toastError, "Audio device unavailable", "ALSA: device busy")
				state.push(toastWarning, "Plex not linked", "Open Sources to sign in")
			}

			assert.Equal(t, tt.handled, state.key(tt.key))
			assert.Len(t, state.shown, tt.left)
		})
	}
}

// TestToastLook covers each kind's mark and color, and its timeout.
func TestToastLook(t *testing.T) {
	t.Parallel()

	// tests lists each kind with how it shows.
	tests := []struct {
		// name names the case.
		name string
		// mark is the mark before the title.
		mark string
		// tone is the color of the mark and border.
		tone theme.Token
		// kind is the kind.
		kind toastKind
		// timeout is how long the toast shows.
		timeout time.Duration
	}{
		{name: "info", mark: "i", tone: theme.Accent, kind: toastInfo, timeout: infoTimeout},
		{name: "warning", mark: "▲", tone: theme.Warning, kind: toastWarning, timeout: warningTimeout},
		{name: "error", mark: "×", tone: theme.Error, kind: toastError, timeout: 0},
		{name: "unnamed kind", mark: "i", tone: theme.Accent, kind: 0, timeout: infoTimeout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mark, tone := tt.kind.look()

			assert.Equal(t, tt.mark, mark)
			assert.Equal(t, tt.tone, tone)
			assert.Equal(t, tt.timeout, tt.kind.timeout())
		})
	}
}

// titlesOf returns the titles of the toasts a stack shows, oldest first.
//
// Parameters:
//   - state: the stack.
//
// Returns:
//   - []string: the titles, or nil for an empty stack.
func titlesOf(state *toastState) []string {
	if len(state.shown) == 0 {
		return nil
	}

	out := make([]string, 0, len(state.shown))
	for _, shown := range state.shown {
		out = append(out, shown.title)
	}

	return out
}
