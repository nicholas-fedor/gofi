// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package rig

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// changingSources are the sources of a TUI that change a setting each time the TUI lists them, as a
// change made elsewhere while the TUI reads what it starts with would.
type changingSources struct {
	assembly.SourceLister

	// change changes the setting.
	change func()
}

// All changes the setting, then lists the sources.
//
// Returns:
//   - []source.Connection: the sources.
func (c changingSources) All() []source.Connection {
	c.change()

	return c.SourceLister.All()
}

// TestNewMouse covers reading the ui.mouse setting as the model is built. By default gofi takes
// the mouse. With the setting off the view leaves it to the terminal.
func TestNewMouse(t *testing.T) {
	t.Parallel()

	// tests lists each stored value, or "" for none, with the mouse mode the view sets.
	tests := []struct {
		set  string
		want tea.MouseMode
	}{
		{set: "", want: tea.MouseModeCellMotion},
		{set: "false", want: tea.MouseModeNone},
		{set: "true", want: tea.MouseModeCellMotion},
	}

	for _, tt := range tests {
		t.Run("ui.mouse="+tt.set, func(t *testing.T) {
			t.Parallel()

			var stored map[string]string
			if tt.set != "" {
				stored = map[string]string{settings.MouseKey: tt.set}
			}

			r := New(t, &Config{Settings: stored})

			r.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
			assert.Equal(t, tt.want, r.Screen().View().MouseMode)
		})
	}
}

// TestNewSources covers the TUI New returns following the settings, which it subscribes to before
// it reads them. A change made once it is built reaches it as the settings' message.
func TestNewSources(t *testing.T) {
	t.Parallel()

	r := New(t, &Config{})
	heard := followSettings(t, r)

	_, err := r.Session.Settings.Set(t.Context(), settings.ThemeKey, []string{"nord"})
	require.NoError(t, err)

	assert.Equal(t, "nord", heard().Pick.Name, "the TUI follows the settings")
}

// TestNewFollowsChangesDuringReads covers the TUI following the settings from before it reads what
// it starts with, so a change made while it reads still reaches it.
func TestNewFollowsChangesDuringReads(t *testing.T) {
	t.Parallel()

	r := New(t, &Config{Options: func(opts *assembly.Options) {
		kept := opts.Settings
		opts.Sources = changingSources{SourceLister: opts.Sources, change: func() {
			_, err := kept.Set(t.Context(), settings.ThemeKey, []string{"nord"})
			require.NoError(t, err)
		}}
	}})

	heard := followSettings(t, r)

	assert.Equal(t, "nord", heard().Pick.Name, "the change made while the TUI read its settings reaches it")
}

// followSettings follows what reaches the rig's TUI from outside it, as a program that runs it
// does, until the test ends.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - func() live.SettingsMsg: waits for the next theme message of the settings, and fails the
//     test when none arrives within 5 seconds.
func followSettings(t *testing.T, r *Rig) func() live.SettingsMsg {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	heard := make(chan live.SettingsMsg)
	done := make(chan struct{})

	go func() {
		r.model.Follow(ctx, func(msg tea.Msg) {
			if pick, ok := msg.(live.SettingsMsg); ok {
				select {
				case heard <- pick:
				case <-ctx.Done():
				}
			}
		})
		close(done)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	return func() live.SettingsMsg {
		select {
		case pick := <-heard:
			return pick
		case <-time.After(5 * time.Second):
			require.Fail(t, "no change of the settings reaches the TUI")

			return live.SettingsMsg{}
		}
	}
}

// TestPut covers the TUI showing a source put in the registry. The TUI gets the registry's listing
// the way the running program passes it.
//
// A server renamed shows by its new name in the sidebar.
func TestPut(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		local, server := ListingBrowser(source.LocalKey, 5, 5), ListingBrowser("server:1", 5, 5)
		srcs := Over(local, server)

		r := New(t, &Config{Sources: srcs})
		r.Size(120, 36)

		frame := r.Frame()
		require.Contains(t, frame, "server 1")

		renamed := srcs[1]
		renamed.Name = "Zed"
		r.Put(&renamed)

		frame = r.Frame()
		assert.Contains(t, frame, "Zed")
		assert.NotContains(t, frame, "server 1")
	})
}

// TestRemove covers the TUI dropping a source taken out of the registry. The TUI gets the
// registry's listing the way the running program passes it.
//
// The sidebar then leaves the server out.
func TestRemove(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		srcs := Over(ListingBrowser(source.LocalKey, 5, 5), ListingBrowser("server:1", 5, 5))

		r := New(t, &Config{Settings: nil, Options: nil, Sources: srcs})
		r.Size(120, 36)
		require.Contains(t, r.Frame(), "server 1")

		r.Remove("server:1")
		assert.NotContains(t, r.Frame(), "server 1")
	})
}
