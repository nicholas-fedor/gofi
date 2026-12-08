// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package panel_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
)

// addingRig builds the TUI over the local files and a server with five albums each, as wide as
// the full player.
//
// The sidebar shows at that width. Once the local files' first page loads, they are built again
// in the registry, as an edit builds a source again. That leaves their status unchecked before an
// album is added.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *rig.Rig: the rig.
//   - *library.AlbumsBrowser: the local files' browser.
func addingRig(t *testing.T) (*rig.Rig, *library.AlbumsBrowser) {
	t.Helper()

	files := rig.ListingBrowser(source.LocalKey, 5, 5)
	srcs := rig.Over(files, rig.ListingBrowser("server:1", 5, 5))

	r := rig.New(t, &rig.Config{Sources: srcs, HoldTimers: true})
	r.Size(layout.FullMinWidth, 36)
	r.Put(&srcs[0])

	return r, files
}

// shownStatus returns the status the sidebar shows for a source other than the active one.
//
// It reads the mark before the source's name, the mark's color and the word after the name. It
// fails the test when they show no status.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - name: the source's name.
//
// Returns:
//   - source.Status: the status.
func shownStatus(t *testing.T, r *rig.Rig, name string) source.Status {
	t.Helper()

	mark, tone := statusMark(t, r, name)
	line := sourceLine(t, r, name)

	statuses := []source.Status{
		source.StatusUnchecked, source.StatusConnected, source.StatusSignIn, source.StatusOffline,
	}

	for _, status := range statuses {
		badge := sourcecard.Listed(status)
		if badge.Mark == mark && toneOf(t, badge.Tone) == tone && strings.Contains(line, badge.Word) {
			return status
		}
	}

	require.Failf(t, "no status", "%q in the color %s shows no status", line, tone)

	return source.StatusUnchecked
}

// TestTrackReports covers loading an album's tracks for play or add setting the status of its
// source, and the toasts the outcome shows.
//
// The a key adds the album under the cursor of the local files, whose status starts unchecked. A
// failure of the controller call after a good load still marks the source connected. A canceled
// load or one from an old generation sets no status. Each failure but the canceled load shows an
// error toast. Refused credentials warn that the source needs signing in to. The warning's timer
// comes back from the update that takes the outcome in, and no other outcome starts a command.
func TestTrackReports(t *testing.T) {
	t.Parallel()

	// tests lists each outcome with the status the source should end up with.
	tests := []struct {
		// loadErr is the error the browser fails the load with.
		loadErr error
		// playErr is the error of the controller call.
		playErr error
		// name names the case.
		name string
		// toasts are the titles of the toasts shown after it, oldest first. The frame stacks them
		// from the top down.
		toasts []string
		// want is the status the source should end with.
		want source.Status
		// stale is whether a source switch starts a new generation before the outcome arrives.
		stale bool
	}{
		{name: "loaded", want: source.StatusConnected, toasts: []string{}},
		{
			name: "loaded and refused by the controller", playErr: errRefused, want: source.StatusConnected,
			toasts: []string{ask.PlayTitle},
		},
		{
			name: "refused credentials", loadErr: source.ErrSignIn, want: source.StatusSignIn,
			toasts: []string{ask.AlbumTitle, toast.SignInTitle("Local")},
		},
		{name: "unreachable", loadErr: errRefused, want: source.StatusOffline, toasts: []string{ask.AlbumTitle}},
		{name: "canceled", loadErr: context.Canceled, want: source.StatusUnchecked, toasts: []string{}},
		{
			name: "old generation", loadErr: errRefused, stale: true, want: source.StatusUnchecked,
			toasts: []string{ask.AlbumTitle},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				r, files := addingRig(t)
				files.Err = tt.loadErr

				if tt.loadErr == nil {
					r.Ctrl.EXPECT().Add(mock.Anything, mock.Anything).Return(tt.playErr).Once()
				}

				add := r.Update(r.Key(keymap.Add))
				require.NotNil(t, add)

				if tt.stale {
					r.Press(keymap.NextSource)
				}

				// The load runs after the switch of the stale case. Its outcome lands through Update,
				// which returns the command the outcome starts.
				landed := r.Update(add())
				assert.Equal(t, tt.want == source.StatusSignIn, landed != nil, "only the warning has a timer")
				r.Run(landed)

				toasts := r.Toasts()

				titles := make([]string, 0, len(toasts))
				for _, shown := range toasts {
					titles = append(titles, shown.Title)
				}

				assert.Equal(t, tt.toasts, titles)

				// The sidebar draws the active source's row in the selection colors, which hide the
				// mark's color. Every case switches to the server once before the status is read, to
				// show the mark's color.
				if !tt.stale {
					r.Press(keymap.NextSource)
				}

				assert.Equal(t, tt.want, shownStatus(t, r, "Local"))
			})
		})
	}
}

// TestSignInWarningShowsAtOnce covers the warning of a source that needs signing in to showing on
// the frame drawn right after the refused load.
//
// The local files' first page fails with refused credentials. The frame drawn after that load has
// the warning toast before any other message comes.
func TestSignInWarningShowsAtOnce(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		files := rig.ListingBrowser(source.LocalKey, 5, 5)
		files.Err = fmt.Errorf("list albums: %w", source.ErrSignIn)

		r := rig.New(t, &rig.Config{Sources: rig.Over(files), HoldTimers: true})
		r.Size(120, 36)

		assert.Contains(t, r.Frame(), toast.SignInTitle("Local"))
	})
}
