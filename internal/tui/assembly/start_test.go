// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package assembly

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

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
	"github.com/nicholas-fedor/gofi/internal/store/storetest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme/keeper"
)

// errFake is the failure of a server the tests list.
var errFake = errors.New("fake failure")

// sessionOptions returns the options of a TUI over a session. They have the session's settings,
// store, and directories, an indexer, and a stations library over the store, and no accounts.
//
// Parameters:
//   - t: the test.
//   - log: the logger the TUI writes to.
//
// Returns:
//   - *session.Session: the session, closed when the test ends.
//   - *Options: the options, whose sources are a registry with the local files.
func sessionOptions(t *testing.T, log zerolog.Logger) (*session.Session, *Options) {
	t.Helper()

	sess, err := session.Open(t.Context(), storetest.DataDir(t))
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

// started reads what a TUI over opts starts with and assembles the TUI over it.
//
// Its work runs under the test's context.
//
// Parameters:
//   - t: the test.
//   - opts: the options.
//
// Returns:
//   - *Start: what the TUI read of the settings.
//   - *Parts: the parts that hold the TUI's owners.
func started(t *testing.T, opts *Options) (*Start, *Parts) {
	t.Helper()

	first, err := ReadStart(t.Context(), opts)
	require.NoError(t, err)

	return first, Assemble(t.Context(), nil, opts, first)
}

// TestNewThemes covers the themes the user imported joining the built-in ones, and one that does
// not load left out with a warning.
//
// The themes directory is in the XDG config directory TestMain sets. The other tests share it, so
// its files have names of their own.
func TestNewThemes(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	sess, opts := sessionOptions(t, zerolog.New(&out))

	kept := settingstest.BuiltinThemes(t)[0]
	kept.ID, kept.Name = "run-test-kept", "Dusk"

	_, err := keeper.SaveDir(sess.Dirs.Themes(), kept)
	require.NoError(t, err)

	broken := filepath.Join(sess.Dirs.Themes(), "run-test-broken.toml")
	require.NoError(t, os.WriteFile(broken, []byte("name =\n"), 0o600))
	t.Cleanup(func() {
		_ = os.Remove(broken)
		_ = os.Remove(filepath.Join(sess.Dirs.Themes(), "run-test-kept.toml"))
	})

	opts.ThemeFiles = keeper.NewKeeper(sess.Dirs.Themes())

	_, parts := started(t, opts)
	assert.True(t, slices.ContainsFunc(parts.themes.List(), func(th *theme.Theme) bool { return th.ID == "run-test-kept" }))
	assert.Contains(t, out.String(), "some imported themes did not load")
	assert.NotNil(t, parts.Options.ThemeFiles)
}

// TestNewSources covers the sources the TUI lists.
//
// Those are the local files first and then the servers by name. The first run shows only while gofi
// has no server. Each TUI lists the sources as they are when it starts. A later TUI shows a server
// added since the first one started, and leaves out a server removed since.
func TestNewSources(t *testing.T) {
	t.Parallel()

	_, alone := sessionOptions(t, zerolog.Nop())

	first, parts := started(t, alone)
	require.Len(t, first.Listed, 1)
	assert.Equal(t, source.LocalKey, first.Listed[0].Key)
	assert.True(t, first.Welcome, "a gofi with no folders and no servers shows the first run")
	assert.True(t, parts.dialogs.BeneathOpen())

	registry, ok := alone.Sources.(*source.Registry)
	require.True(t, ok)

	zed := accounts.Account{ID: 2, Kind: accounts.KindSubsonic, Name: "Zed", Server: "zed", InSearch: true}
	registry.Put(new(accountstest.Served(t, &zed, nil, errFake)))

	m, _ := started(t, alone)
	require.Len(t, m.Listed, 2, "a server added since the first attach shows")
	assert.Equal(t, "Zed", m.Listed[1].Name)
	assert.False(t, m.Welcome)

	registry.Remove(zed.Key())

	again, _ := started(t, alone)
	assert.Len(t, again.Listed, 1, "a server removed since is gone")
}

// TestNewLocalSearch covers the music folders' place in search as the TUI starts, which
// search.local set off leaves them out of. A search.local that cannot be read leaves them in search
// as listed, with a warning in the log.
func TestNewLocalSearch(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	var out strings.Builder

	sess, opts := sessionOptions(t, zerolog.New(&out))

	_, err := sess.Settings.Set(ctx, settings.SearchLocalKey, []string{"false"})
	require.NoError(t, err)

	off, _ := started(t, opts)
	require.NotEmpty(t, off.Listed)
	assert.Equal(t, source.LocalKey, off.Listed[0].Key)
	assert.False(t, off.Listed[0].InSearch)
	assert.NotContains(t, out.String(), "the music folders stay in search")

	require.NoError(t, sess.Store.Write(ctx, func(tx *sql.Tx) error {
		_, execErr := tx.ExecContext(ctx, "UPDATE settings SET value = 'maybe' WHERE key = ?", settings.SearchLocalKey)

		return execErr
	}))

	unread, _ := started(t, opts)
	require.NotEmpty(t, unread.Listed)
	assert.True(t, unread.Listed[0].InSearch, "the music folders stay as listed")
	assert.Contains(t, out.String(), "the music folders stay in search")
}
