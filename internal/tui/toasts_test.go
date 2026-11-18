// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
)

// boardToasts returns the stack the notifications board shows: the audio device error, the Plex
// warning and the scrobble info, oldest first.
//
// Returns:
//   - toast.Stack: the stack.
func boardToasts() toast.Stack {
	var stack toast.Stack

	stack.Push(ask.Error, "Audio device unavailable", "ALSA: device busy · run gofi doctor")
	stack.Push(ask.Warning, "Plex not linked", "Open Sources to sign in")
	stack.Push(ask.Info, "3 scrobbles queued", "Sent when Last.fm is reachable")

	return stack
}

// titlesOf returns the titles of the toasts a stack shows, oldest first.
//
// Parameters:
//   - stack: the stack.
//
// Returns:
//   - []string: the titles, or nil for an empty stack.
func titlesOf(stack *toast.Stack) []string {
	shown := stack.Shown()
	if len(shown) == 0 {
		return nil
	}

	out := make([]string, 0, len(shown))
	for _, each := range shown {
		out = append(out, each.Title)
	}

	return out
}

// TestSignInToasts covers the warnings for the servers that need signing in to. Init warns of those
// that need it from the start, a Plex server as not linked and any other by its name. A server that
// comes to need it later is warned of once.
func TestSignInToasts(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser("local", 5, 5), listingBrowser("server:1", 5, 5),
		listingBrowser("server:2", 5, 5))

	editSource(m, 1, func(src *source.Connection) { src.Status, src.Kind = source.StatusSignIn, accounts.KindPlex })
	editSource(m, 2, func(src *source.Connection) { src.Kind = accounts.KindSubsonic })
	m.listSources()

	require.NotNil(t, m.Init(), "the warnings have timers")
	assert.Equal(t, []string{toast.PlexTitle}, titlesOf(&m.view.toasts))

	_, gen := m.lineup.Generation()

	_, cmd := m.Update(tracksMsg{
		loadErr: fmt.Errorf("load album: %w", source.ErrSignIn), playErr: nil, key: "server:2", gen: gen,
	})
	assert.NotNil(t, cmd, "the new warning has a timer")
	assert.Equal(t, []string{toast.PlexTitle, ask.AlbumTitle, "server 2" + toast.SignInSuffix}, titlesOf(&m.view.toasts))

	_, cmd = m.Update(tracksMsg{
		loadErr: fmt.Errorf("load album: %w", source.ErrSignIn), playErr: nil, key: "server:2", gen: gen,
	})
	assert.Nil(t, cmd, "a server that still needs signing in to is not warned of again")
}
