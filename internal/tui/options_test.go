// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
	"github.com/nicholas-fedor/gofi/internal/tui/assembly"
)

// changingSources are the sources of a TUI that change a setting each time the TUI lists them, as a
// change made elsewhere while the TUI reads what it starts with would.
type changingSources struct {
	assembly.SourceList

	// change changes the setting.
	change func()
}

// sessionOptions returns the options of a TUI over a session: its settings, its store, its
// directories, an indexer and a stations library over it, and no accounts.
//
// Parameters:
//   - t: the test.
//   - log: the logger the model writes to.
//
// Returns:
//   - *session.Session: the session, closed when the test ends.
//   - *Options: the options, whose sources are a registry with the local files.
func sessionOptions(t *testing.T, log zerolog.Logger) (*session.Session, *assembly.Options) {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	library := stations.NewLibrary(sess.Store)

	registry := source.NewRegistry()
	registry.Put(new(index.NewConnection(sess.Store)))

	return sess, &assembly.Options{
		Log: log, Sources: registry,
		Radio:    assembly.RadioOptions{Stations: library, Listing: library, Directory: nil, Picks: nil},
		Hooks:    assembly.SettingsHooks{Scanner: nil, Scrobble: nil, Desktop: nil, Dirs: sess.Dirs},
		Accounts: nil, Backend: sess,
		Library: scan.NewIndexer(&scan.IndexerOptions{
			DB: sess.Store, Settings: sess.Settings, FFmpeg: nil, Log: nil, Progress: nil, Scanned: nil,
		}),
		SignIn: nil, YouTube: assembly.YouTubeTools{Probe: nil, Browsers: nil}, Secrets: nil, ThemeFiles: nil, ReadTheme: nil,
		Covers: nil, FFmpeg: nil, Settings: sess.Settings,
		Favorites: nil, History: nil,
	}
}

// TestNewMouse covers reading the ui.mouse setting as the model is built: gofi takes the mouse
// by default, and with the setting off the view leaves it to the terminal.
func TestNewMouse(t *testing.T) {
	t.Parallel()

	// tests lists each stored value, or "" for none, with the mouse mode the view asks for.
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

			ctx := t.Context()
			sess, opts := sessionOptions(t, zerolog.Nop())

			if tt.set != "" {
				_, err := sess.Settings.Set(ctx, "ui.mouse", []string{tt.set})
				require.NoError(t, err)
			}

			m, err := New(ctx, nil, opts)
			require.NoError(t, err)

			m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
			assert.Equal(t, tt.want, m.View().MouseMode)
		})
	}
}

// TestNewSources covers the TUI New returns following the settings, which it subscribes to before
// it reads them.
func TestNewSources(t *testing.T) {
	t.Parallel()

	_, alone := sessionOptions(t, zerolog.Nop())

	prog, err := New(t.Context(), nil, alone)
	require.NoError(t, err)
	assert.NotNil(t, prog.in.Changes, "the TUI follows the settings")
}

// All changes the setting, then lists the sources.
//
// Returns:
//   - []source.Connection: the sources.
func (c changingSources) All() []source.Connection {
	c.change()

	return c.SourceList.All()
}

// TestNewFollowsChangesDuringReads covers the TUI following the settings from before it reads what
// it starts with, so a change made while it reads still reaches it.
func TestNewFollowsChangesDuringReads(t *testing.T) {
	t.Parallel()

	sess, opts := sessionOptions(t, zerolog.Nop())
	opts.Sources = changingSources{SourceList: opts.Sources, change: func() {
		_, err := sess.Settings.Set(t.Context(), settings.ThemeKey, []string{"nord"})
		require.NoError(t, err)
	}}

	prog, err := New(t.Context(), nil, opts)
	require.NoError(t, err)

	select {
	case <-prog.in.Changes:
	default:
		assert.Fail(t, "the change made while the TUI read its settings is lost")
	}
}
