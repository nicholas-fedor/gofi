// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/local/index"
	"github.com/nicholas-fedor/gofi/internal/source/local/scan"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
)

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
func sessionOptions(t *testing.T, log zerolog.Logger) (*session.Session, *Options) {
	t.Helper()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	library := stations.NewLibrary(sess.Store)

	registry := source.NewRegistry()
	registry.Put(new(index.NewConnection(sess.Store)))

	return sess, &Options{
		Log: log, Sources: registry,
		Radio:    RadioOptions{Stations: library, Listing: library, Directory: nil, Picks: nil},
		Hooks:    SettingsHooks{Scanner: nil, Scrobble: nil, Desktop: nil, Dirs: sess.Dirs},
		Accounts: nil, Backend: sess,
		Library: scan.NewIndexer(&scan.IndexerOptions{
			DB: sess.Store, Settings: sess.Settings, FFmpeg: nil, Log: nil, Progress: nil, Scanned: nil,
		}),
		SignIn: nil, YouTube: YouTubeTools{Probe: nil, Browsers: nil}, Secrets: nil, ThemeFiles: nil, ReadTheme: nil,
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

// TestNewThemes covers the themes the user imported joining the built-in ones, and one that does
// not load left out with a warning. The themes directory sits in the XDG config directory
// TestMain sets, which the other tests share, so its files have names of their own.
func TestNewThemes(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	sess, opts := sessionOptions(t, zerolog.New(&out))

	kept := importedTheme(t)
	kept.ID = "run-test-kept"

	_, err := keeper.SaveDir(sess.Dirs.Themes(), kept)
	require.NoError(t, err)

	broken := filepath.Join(sess.Dirs.Themes(), "run-test-broken.toml")
	require.NoError(t, os.WriteFile(broken, []byte("name =\n"), 0o600))
	t.Cleanup(func() {
		_ = os.Remove(broken)
		_ = os.Remove(filepath.Join(sess.Dirs.Themes(), "run-test-kept.toml"))
	})

	opts.ThemeFiles = keeper.NewKeeper(sess.Dirs.Themes())

	m, err := New(t.Context(), nil, opts)
	require.NoError(t, err)
	assert.True(t, slices.ContainsFunc(m.themes.List(), func(th *theme.Theme) bool { return th.ID == "run-test-kept" }))
	assert.Contains(t, out.String(), "some imported themes did not load")
	assert.NotNil(t, m.opts.ThemeFiles)
}

// TestNewSources covers the sources the model lists: the local files first, then the servers by
// name. The first run shows only while gofi has no server. Each model lists the sources as they are
// when it starts, as each attach of gofi serve starts one from the same options. So a server added
// since the first model shows, and one removed is gone.
func TestNewSources(t *testing.T) {
	t.Parallel()

	_, alone := sessionOptions(t, zerolog.Nop())

	first, err := New(t.Context(), nil, alone)
	require.NoError(t, err)
	require.Len(t, first.opts.Listed, 1)
	assert.Equal(t, source.LocalKey, first.opts.Listed[0].Key)
	assert.True(t, first.opts.Welcome, "a gofi with no folders and no servers shows the first run")
	assert.True(t, first.view.dialogs.BeneathOpen())

	registry, ok := alone.Sources.(*source.Registry)
	require.True(t, ok)

	zed := accounts.Account{ID: 2, Kind: accounts.KindSubsonic, Name: "Zed", Server: "zed", InSearch: true}
	registry.Put(new(accountstest.Served(t, &zed, nil, errFake)))

	m, err := New(t.Context(), nil, alone)
	require.NoError(t, err)
	require.Len(t, m.opts.Listed, 2, "a server added since the first attach shows")
	assert.Equal(t, "Zed", m.opts.Listed[1].Name)
	assert.False(t, m.opts.Welcome)
	assert.NotNil(t, m.changes, "the model follows the settings")

	registry.Remove(zed.Key())

	again, err := New(t.Context(), nil, alone)
	require.NoError(t, err)
	assert.Len(t, again.opts.Listed, 1, "a server removed since is gone")
}

// TestNewLocalSearch covers the music folders' place in search as the model is built: search.local
// set off leaves them out. A search.local that cannot be read leaves them in search as listed, with a
// warning in the log.
func TestNewLocalSearch(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	var out strings.Builder

	sess, opts := sessionOptions(t, zerolog.New(&out))

	_, err := sess.Settings.Set(ctx, settings.SearchLocalKey, []string{"false"})
	require.NoError(t, err)

	off, err := New(ctx, nil, opts)
	require.NoError(t, err)
	require.NotEmpty(t, off.opts.Listed)
	assert.Equal(t, source.LocalKey, off.opts.Listed[0].Key)
	assert.False(t, off.opts.Listed[0].InSearch)
	assert.NotContains(t, out.String(), "the music folders stay in search")

	require.NoError(t, sess.Store.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, "UPDATE settings SET value = 'maybe' WHERE key = ?", settings.SearchLocalKey)

		return execErr
	}))

	unread, err := New(ctx, nil, opts)
	require.NoError(t, err)
	require.NotEmpty(t, unread.opts.Listed)
	assert.True(t, unread.opts.Listed[0].InSearch, "the music folders stay as listed")
	assert.Contains(t, out.String(), "the music folders stay in search")
}
