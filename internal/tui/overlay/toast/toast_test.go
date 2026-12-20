// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package toast

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// pushed is a toast as a test pushes it.
type pushed struct {
	// title is the toast's title.
	title string
	// body is the toast's body.
	body string
	// kind is the toast's kind.
	kind ask.Kind
}

// TestMain points the home and XDG directories at a temporary directory, since the tests that run
// the whole TUI open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// stackOf returns the toasts a stack shows, oldest first, without their deadlines.
//
// Parameters:
//   - state: the stack.
//
// Returns:
//   - []pushed: the kind, title and body of each toast.
func stackOf(state *Stack) []pushed {
	out := make([]pushed, 0, len(state.shown))
	for _, shown := range state.shown {
		out = append(out, pushed{title: shown.Title, body: shown.Body, kind: shown.Kind})
	}

	return out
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

			var state Stack

			if tt.toasts {
				state.Push(ask.Error, "Audio device unavailable", "ALSA: device busy")
				state.Push(ask.Warning, "Plex not linked", "Open Sources to sign in")
			}

			assert.Equal(t, tt.handled, state.Key(tt.key))
			assert.Len(t, state.shown, tt.left)
		})
	}
}

// TestStackDismiss covers these cases:
//   - dismissing one toast by its place, which leaves the others in order.
//   - a place outside the stack, which changes nothing.
func TestStackDismiss(t *testing.T) {
	t.Parallel()

	var state Stack

	state.Push(ask.Error, "Audio device unavailable", "ALSA: device busy")
	state.Push(ask.Error, "ffmpeg not installed", "Install it, then run gofi doctor")
	state.Push(ask.Error, "Could not play", "L shows the log")

	state.Dismiss(1)
	state.Dismiss(-1)
	state.Dismiss(5)

	assert.Equal(t, []string{"Audio device unavailable", "Could not play"}, titlesOf(&state))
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
		kind ask.Kind
		// timeout is how long the toast shows.
		timeout time.Duration
	}{
		{name: "info", mark: "i", tone: theme.Accent, kind: ask.Info, timeout: infoTimeout},
		{name: "warning", mark: "▲", tone: theme.Warning, kind: ask.Warning, timeout: warningTimeout},
		{name: "error", mark: "×", tone: theme.Error, kind: ask.Error, timeout: 0},
		{name: "unnamed kind", mark: "i", tone: theme.Accent, kind: 0, timeout: infoTimeout},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mark, tone := lookOf(tt.kind)

			assert.Equal(t, tt.mark, mark)
			assert.Equal(t, tt.tone, tone)
			assert.Equal(t, tt.timeout, timeoutOf(tt.kind))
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
func titlesOf(state *Stack) []string {
	if len(state.shown) == 0 {
		return nil
	}

	out := make([]string, 0, len(state.shown))
	for _, shown := range state.shown {
		out = append(out, shown.Title)
	}

	return out
}

// TestStackFailures covers the failures the toasts report: a toast keeps the failure it was pushed
// with, the newest one is taken off the stack first, and a toast without one reports none.
func TestStackFailures(t *testing.T) {
	t.Parallel()

	var stack Stack

	stack.Report(&ask.ToastMsg{Err: errRefused, Title: "Could not play", Body: "L shows the log", Kind: ask.Error})
	stack.Push(ask.Info, "Copied", "Angel")
	stack.Fail(errors.New("disk full"), "Could not save theme")

	failure, ok := stack.Failure(0)
	assert.True(t, ok)
	assert.Equal(t, "refused", failure)

	_, ok = stack.Failure(1)
	assert.False(t, ok, "a toast without a failure")

	_, ok = stack.Failure(9)
	assert.False(t, ok, "a place outside the stack")

	assert.Equal(t, "disk full", stack.TakeFailure(), "the newest failure first")
	assert.Equal(t, "refused", stack.TakeFailure())
	assert.Empty(t, stack.TakeFailure())
	assert.Len(t, stack.shown, 1, "the info toast stays")
}
