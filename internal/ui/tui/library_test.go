// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// browsingModel builds an 80x24 model over the browsers, without sending it a window size, so
// nothing is loaded. The first browser is the local files and the others are servers named
// "server 1" on, in order. A mock controller with no expectations drives it.
//
// Parameters:
//   - t: the test.
//   - browsers: the browsers of the sources, in display order.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func browsingModel(t *testing.T, browsers ...*fakeBrowser) (*Model, *mocks.MockControls) {
	t.Helper()

	all := make([]sources.Browser, 0, len(browsers))
	for _, browser := range browsers {
		all = append(all, browser)
	}

	return modelOver(t, all...)
}

// drain runs cmd and every command the messages it delivers start, feeding each message to m,
// until no command is left. It unpacks batches, as the program would.
//
// Parameters:
//   - tb: the test or benchmark.
//   - m: the model that receives the messages.
//   - cmd: the first command, or nil.
func drain(tb testing.TB, m *Model, cmd tea.Cmd) {
	tb.Helper()

	queue := []tea.Cmd{cmd}

	for len(queue) > 0 {
		next := queue[0]
		queue = queue[1:]

		if next == nil {
			continue
		}

		switch msg := next().(type) {
		case nil:
			// The command delivered nothing.
		case tea.BatchMsg:
			queue = append(queue, msg...)
		default:
			_, follow := m.Update(msg)
			queue = append(queue, follow)
		}
	}
}

// pressAndLoad sends a key and runs every command it starts, feeding their messages back to m,
// so the pages the key asks for land.
//
// Parameters:
//   - t: the test.
//   - m: the model.
//   - key: the key press.
func pressAndLoad(t *testing.T, m *Model, key tea.KeyPressMsg) {
	t.Helper()

	_, cmd := m.Update(key)
	drain(t, m, cmd)
}

// TestTrackReports covers loading an album's tracks for play or add setting the status of its
// source, and the toasts the outcome shows. A failure of the controller call after a good load
// still marks the source connected, and a canceled load or one from an old generation sets no
// status. Each failure but the canceled load shows an error toast, and refused credentials warn
// that the source needs signing in to, with the warning's timer.
func TestTrackReports(t *testing.T) {
	t.Parallel()

	// tests lists each outcome with the status the source should end up with.
	tests := []struct {
		// loadErr is the error of the load.
		loadErr error
		// playErr is the error of the controller call.
		playErr error
		// name names the case.
		name string
		// toasts are the titles of the toasts shown after it, oldest first.
		toasts []string
		// want is the status the source should end with.
		want accounts.Status
		// stale is whether the outcome carries the generation before the current one.
		stale bool
	}{
		{name: "loaded", want: accounts.StatusConnected},
		{
			name: "loaded and refused by the controller", playErr: errRefused, want: accounts.StatusConnected,
			toasts: []string{toast.PlayTitle},
		},
		{
			name: "refused credentials", loadErr: fmt.Errorf("load album: %w", sources.ErrSignIn), want: accounts.StatusSignIn,
			toasts: []string{toast.AlbumTitle, localName + toast.SignInSuffix},
		},
		{
			name: "unreachable", loadErr: fmt.Errorf("load album: %w", errRefused), want: accounts.StatusOffline,
			toasts: []string{toast.AlbumTitle},
		},
		{name: "canceled", loadErr: fmt.Errorf("load album: %w", context.Canceled), want: accounts.StatusUnchecked},
		{name: "old generation", loadErr: errRefused, stale: true, want: accounts.StatusUnchecked, toasts: []string{toast.AlbumTitle}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m, _ := browsingModel(t, listingBrowser(sources.LocalKey, 5, 5))

			_, gen := m.lineup.generation()
			if tt.stale {
				m.lineup.bump()
			}

			_, cmd := m.Update(tracksMsg{loadErr: tt.loadErr, playErr: tt.playErr, key: sources.LocalKey, gen: gen})
			assert.Equal(t, tt.want == accounts.StatusSignIn, cmd != nil, "only the warning has a timer")
			assert.Equal(t, tt.toasts, titlesOf(&m.view.toasts))

			src, ok := m.lineup.active()
			require.True(t, ok)
			assert.Equal(t, tt.want, src.Status)
		})
	}
}
