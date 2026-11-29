// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build unix

package rig

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ipc/tty"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/terminal"
)

// countedSources are the sources of the TUIs a host builds, which count the TUIs built over them.
// Each TUI lists them once as it starts.
type countedSources struct {
	assembly.SourceLister

	// built counts the TUIs that listed them.
	built *atomic.Int32
}

// All counts the TUI, then lists the sources.
//
// Returns:
//   - []source.Connection: the sources.
func (c countedSources) All() []source.Connection {
	c.built.Add(1)

	return c.SourceLister.All()
}

// TestHostAttach covers a TUI on an attached terminal. It starts there and shows the track that
// plays. A second terminal takes it over, which ends the first with tty.ErrReplaced. The second
// shows the track too. Canceling the second ends it cleanly.
func TestHostAttach(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	playing, ok := st.NowPlaying()
	require.True(t, ok)

	r := New(t, &Config{})
	host := tui.NewHost(t.Context(), r.Ctrl, r.options(&Config{}), stateFeed{st: st})

	first := attachHost(t, host)
	first.waitWritten(playing.Title)

	second := attachHost(t, host)

	require.ErrorIs(t, first.Wait(), tty.ErrReplaced)
	second.waitWritten(playing.Title)

	second.cancel()
	require.NoError(t, second.Wait())
}

// TestResumes covers ui.resume as the host reads it. The TUI opens as it was left unless the
// setting reads off. It also opens as it was left without settings or when the setting cannot be
// read. A TUI that opens as it was left is the one the host kept, and one that opens afresh is
// built anew.
func TestResumes(t *testing.T) {
	t.Parallel()

	// tests lists what changes between two attaches, and how many TUIs the host builds for them.
	tests := []struct {
		// between changes the setting or the options after the first attach.
		between func(t *testing.T, r *Rig, opts *assembly.Options)
		// name names the case.
		name string
		// built is how many TUIs the two attaches build.
		built int32
	}{
		{name: "the TUI reopens as left by default", between: nil, built: 1},
		{
			name: "the TUI opens afresh",
			between: func(t *testing.T, r *Rig, _ *assembly.Options) {
				t.Helper()

				_, err := r.Session.Settings.Set(t.Context(), settings.ResumeKey, []string{"false"})
				require.NoError(t, err)
			},
			built: 2,
		},
		{
			name: "an unread setting reopens as left",
			between: func(t *testing.T, r *Rig, _ *assembly.Options) {
				t.Helper()

				require.NoError(t, r.Session.Close())
			},
			built: 1,
		},
		{
			name:    "without settings the TUI reopens as left",
			between: func(_ *testing.T, _ *Rig, opts *assembly.Options) { opts.Settings = nil },
			built:   1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var built atomic.Int32

			r := New(t, &Config{})
			opts := r.options(&Config{})
			opts.Sources = countedSources{SourceLister: opts.Sources, built: &built}
			host := tui.NewHost(t.Context(), r.Ctrl, opts, stillPlayback{})

			first := attachHost(t, host)
			first.waitWritten(altScreen)
			first.cancel()
			require.NoError(t, first.Wait())

			if tt.between != nil {
				tt.between(t, r, opts)
			}

			second := attachHost(t, host)
			second.waitWritten(altScreen)
			second.cancel()
			require.NoError(t, second.Wait())

			assert.Equal(t, tt.built, built.Load())
		})
	}
}

// TestHostAttachFails covers a TUI that cannot start, whose failure the attach returns.
func TestHostAttachFails(t *testing.T) {
	t.Parallel()

	r := New(t, &Config{})
	require.NoError(t, r.Session.Close())

	host := tui.NewHost(t.Context(), r.Ctrl, r.options(&Config{}), stillPlayback{})

	err := attachHost(t, host).Wait()
	require.Error(t, err)
	assert.NotErrorIs(t, err, errPanicked, "the attach returns the TUI's failure")
}

// attachHost attaches a new pseudo-terminal to a host, as a gofi that attaches to gofi serve does.
//
// Parameters:
//   - t: the test.
//   - host: the host.
//
// Returns:
//   - *Attached: the TUI the host runs on the terminal.
func attachHost(t *testing.T, host *terminal.Host) *Attached {
	t.Helper()

	return attach(t.Context(), t, func(ctx context.Context, term *tty.Terminal) error { return host.Attach(ctx, term) })
}
