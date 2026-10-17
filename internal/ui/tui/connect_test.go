// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/cache"
	"github.com/nicholas-fedor/gofi/internal/sources/listing"
	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	remotemocks "github.com/nicholas-fedor/gofi/internal/sources/remote/mocks"
	"github.com/nicholas-fedor/gofi/internal/sources/subsonic"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// listed is what the sidebar shows of one source, for comparing source lists.
type listed struct {
	// err is the source's connect error.
	err error
	// key is the source's key.
	key string
	// name is the source's name.
	name string
	// kind is the source's kind.
	kind string
	// status is the source's status.
	status Status
	// inSearch is whether a search of every source asks the source.
	inSearch bool
}

// connection returns the connection of the server with the given account ID, name, kind and
// in-search setting. A nil err gives it a mock server with no expectations, so any request to
// it fails the test. An err leaves the server out, as [remote.Register] does for a server it
// could not build.
func connection(t *testing.T, id int64, name, kind string, inSearch bool, err error) remote.Connection {
	t.Helper()

	conn := remote.Connection{
		Server: nil, Err: err, Acct: accounts.Account{ID: id, Name: name, Kind: kind, InSearch: inSearch},
	}
	if err == nil {
		conn.Server = remotemocks.NewMockServer(t)
	}

	return conn
}

// shown returns what the sidebar shows of each source, in order.
func shown(list []Source) []listed {
	all := make([]listed, 0, len(list))
	for i := range list {
		src := &list[i]
		all = append(all, listed{
			err: src.Err, key: src.Key, name: src.Name, kind: src.Kind, status: src.Status, inSearch: src.InSearch,
		})
	}

	return all
}

// TestConnectSources covers the local files coming first and the servers following
// alphabetically by name, ignoring case, with the exact name breaking a tie. A server that
// could not be connected stays listed with its error and the status that error gives it. The
// local files are in search as they are told, and each server as its account says, connected
// or not. The servers are mocks with no expectations, so a request to any of them at startup
// fails the test.
func TestConnectSources(t *testing.T) {
	t.Parallel()

	signedOut := fmt.Errorf("connect den: %w: %w", sources.ErrSignIn, secrets.ErrNotFound)
	unknown := fmt.Errorf("connect attic: %w", remote.ErrUnknownKind)

	// localListed is the local files in search, as the sidebar shows them.
	localListed := listed{err: nil, key: "local", name: "Local", kind: "local", status: StatusConnected, inSearch: true}

	// localOut is the local files out of search, as the sidebar shows them.
	localOut := localListed
	localOut.inSearch = false

	// tests lists the connections of each case and the sources connectSources should list.
	tests := []struct {
		// conns builds the connections to list.
		conns func(t *testing.T) []remote.Connection
		// name names the case.
		name string
		// want is what the sidebar should show, in order.
		want []listed
		// searchLocal is whether the local files are in search.
		searchLocal bool
	}{
		{
			name:        "no servers lists the local files alone",
			conns:       func(*testing.T) []remote.Connection { return nil },
			want:        []listed{localListed},
			searchLocal: true,
		},
		{
			name:        "local files out of search",
			conns:       func(*testing.T) []remote.Connection { return nil },
			want:        []listed{localOut},
			searchLocal: false,
		},
		{
			name: "servers follow by name ignoring case",
			conns: func(t *testing.T) []remote.Connection {
				t.Helper()

				return []remote.Connection{
					connection(t, 1, "zeta", "subsonic", true, nil),
					connection(t, 2, "Alpha", "jellyfin", true, nil),
					connection(t, 3, "parlor", "subsonic", true, nil),
					connection(t, 4, "Parlor", "plex", false, nil),
				}
			},
			want: []listed{
				localListed,
				{err: nil, key: "jellyfin:2", name: "Alpha", kind: "jellyfin", status: StatusUnchecked, inSearch: true},
				{err: nil, key: "plex:4", name: "Parlor", kind: "plex", status: StatusUnchecked, inSearch: false},
				{err: nil, key: "subsonic:3", name: "parlor", kind: "subsonic", status: StatusUnchecked, inSearch: true},
				{err: nil, key: "subsonic:1", name: "zeta", kind: "subsonic", status: StatusUnchecked, inSearch: true},
			},
			searchLocal: true,
		},
		{
			name: "failed servers stay listed with their error",
			conns: func(t *testing.T) []remote.Connection {
				t.Helper()

				return []remote.Connection{
					connection(t, 5, "den", "plex", false, signedOut),
					connection(t, 6, "bar", "subsonic", false, nil),
					connection(t, 7, "attic", "tape", true, unknown),
				}
			},
			want: []listed{
				localOut,
				{err: unknown, key: "tape:7", name: "attic", kind: "tape", status: StatusOffline, inSearch: true},
				{err: nil, key: "subsonic:6", name: "bar", kind: "subsonic", status: StatusUnchecked, inSearch: false},
				{err: signedOut, key: "plex:5", name: "den", kind: "plex", status: StatusSignIn, inSearch: false},
			},
			searchLocal: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// NewCatalog sends no query, and no case browses the local files, so no store is
			// needed.
			got := connectSources(nil, tt.conns(t), tt.searchLocal)

			assert.Equal(t, tt.want, shown(got))

			wantKeys := make([]string, 0, len(tt.want))
			for _, src := range tt.want {
				if src.inSearch {
					wantKeys = append(wantKeys, src.key)
				}
			}

			gotKeys := make([]string, 0, len(got))
			for _, p := range newSourceSet(t.Context(), got).participants() {
				if p.InSearch {
					gotKeys = append(gotKeys, p.Key)
				}
			}

			assert.Equal(t, wantKeys, gotKeys, "search asks the sources in search, in display order")
		})
	}
}

// TestOpenSecretsLater covers opening the secrets store while the TUI runs: the secrets file
// fails closed, missing or locked, since its passphrase is never asked for on the terminal the
// TUI holds.
func TestOpenSecretsLater(t *testing.T) {
	t.Parallel()

	sess, err := session.Open(t.Context(), t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { _ = sess.Close() })

	_, err = sess.Settings.Set(t.Context(), secretsBackendKey, []string{secrets.BackendFile})
	require.NoError(t, err)

	open := openSecretsLater(sess)

	_, err = open(t.Context())
	require.ErrorIs(t, err, secrets.ErrNoFile)

	require.NoError(t, secrets.CreateFile(sess.Dirs.SecretsFile(), secrets.New("pw"), secrets.FileOptions{WorkFactor: 10}))

	_, err = open(t.Context())
	require.ErrorIs(t, err, errSecretsLocked)
}

// TestLocalInSearch covers reading the search.local setting: the music folders start in
// search, follow the setting once it is set, and stay in search with a warning in the log
// when the setting cannot be read.
func TestLocalInSearch(t *testing.T) {
	t.Parallel()

	// tests lists each stored value, or none, and what localInSearch reads.
	tests := []struct {
		// name names the case.
		name string
		// set is the value stored first, or "" for none.
		set string
		// closed is whether the store is closed before the read.
		closed bool
		// want is what localInSearch returns.
		want bool
	}{
		{name: "default", set: "", closed: false, want: true},
		{name: "off", set: "false", closed: false, want: false},
		{name: "on", set: "true", closed: false, want: true},
		{name: "unreadable", set: "false", closed: true, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()

			db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
			require.NoError(t, err)

			t.Cleanup(func() { _ = db.Close() })

			cfg := settings.New(db, settings.Builtin())
			if tt.set != "" {
				_, err = cfg.Set(ctx, "search.local", []string{tt.set})
				require.NoError(t, err)
			}

			if tt.closed {
				require.NoError(t, db.Close())
			}

			var logged bytes.Buffer

			log := zerolog.New(&logged)

			assert.Equal(t, tt.want, localInSearch(ctx, cfg, &log))

			if tt.closed {
				assert.Contains(t, logged.String(), "the music folders stay in search")
			} else {
				assert.Empty(t, logged.String())
			}
		})
	}
}

// TestLocalSource covers the local source browsing, searching and fetching covers from the
// index through one catalog, registered under the local key, in search as it is told, and
// offering the orders the catalog lists albums in.
func TestLocalSource(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	src := localSource(db, true)

	assert.Equal(t, listed{
		err: nil, key: "local", name: "Local", kind: "local", status: StatusConnected, inSearch: true,
	}, shown([]Source{src})[0])
	assert.False(t, localSource(db, false).InSearch)
	assert.IsType(t, &library.Catalog{}, src.Browser)
	assert.Same(t, src.Browser, src.Searcher, "one catalog browses and searches")
	assert.Same(t, src.Browser, src.Art, "the catalog fetches the covers")
	assert.Equal(t, library.AlbumSorts(), src.Sorts)
	assert.Empty(t, src.Host, "the local files have no host")

	page, err := src.Browser.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 10})
	require.NoError(t, err, "the catalog reads the store it was given")
	assert.Empty(t, page.Items)
}

// TestServerSource covers a connected server browsing through a cache in front of it, and
// searching and fetching covers on it directly, and a server that could not be connected failing
// every call with its connect error and fetching no covers. Both are in search as their account
// says, offer every server's orders, and name the host of their address.
func TestServerSource(t *testing.T) {
	t.Parallel()

	t.Run("connected", func(t *testing.T) {
		t.Parallel()

		conn := connection(t, 3, "parlor", "subsonic", true, nil)
		conn.Acct.URL = "https://music.home.lan:4533/navidrome"
		src := serverSource(&conn)

		require.NoError(t, src.Err)
		assert.Equal(t, "music.home.lan", src.Host)
		assert.Equal(t, StatusUnchecked, src.Status)
		assert.True(t, src.InSearch)
		assert.IsType(t, &cache.Browser{}, src.Browser)
		assert.Same(t, conn.Server, src.Searcher)
		assert.Same(t, conn.Server, src.Art, "the server fetches its covers, past the cache")
		assert.Equal(t, listing.AlbumSorts(), src.Sorts)
	})

	t.Run("failed", func(t *testing.T) {
		t.Parallel()

		refused := fmt.Errorf("connect parlor: %w: %w", sources.ErrSignIn, subsonic.ErrBadCredentials)
		conn := connection(t, 3, "parlor", "subsonic", false, refused)
		conn.Acct.URL = "http://192.168.1.10:4533"
		src := serverSource(&conn)

		require.ErrorIs(t, src.Err, refused)
		assert.Equal(t, "192.168.1.10", src.Host)
		assert.Equal(t, StatusSignIn, src.Status)
		assert.False(t, src.InSearch)
		assert.Nil(t, src.Art, "a server that could not be connected draws the art placeholder")
		assert.Equal(t, listing.AlbumSorts(), src.Sorts)

		page, err := src.Browser.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 10})
		require.ErrorIs(t, err, refused)
		assert.Empty(t, page.Items)

		tracks, err := src.Browser.AlbumTracks(t.Context(), "al-1")
		require.ErrorIs(t, err, refused)
		assert.Empty(t, tracks)

		results, err := src.Searcher.Search(t.Context(), "mezzanine", 5)
		require.ErrorIs(t, err, refused)
		assert.Equal(t, sources.Results{}, results)
	})
}

// TestStatusOf covers which errors ask the user to sign in again, and every other error
// counting as offline, whether or not it is wrapped.
func TestStatusOf(t *testing.T) {
	t.Parallel()

	// tests lists each call outcome and the status it gives a source.
	tests := []struct {
		// err is the call's error.
		err error
		// name names the case.
		name string
		// want is the status.
		want Status
	}{
		{name: "success", err: nil, want: StatusConnected},
		{name: "sign in again", err: fmt.Errorf("albums: %w", sources.ErrSignIn), want: StatusSignIn},
		{name: "plex signed out", err: fmt.Errorf("den: %w", remote.ErrSignedOut), want: StatusSignIn},
		{name: "keyring out of reach", err: fmt.Errorf("open secrets: %w", secrets.ErrUnavailable), want: StatusSignIn},
		{name: "plex refuses transient tokens", err: plex.ErrForbidden, want: StatusOffline},
		{name: "no track listing", err: fmt.Errorf("tracks: %w", sources.ErrNoTrackListing), want: StatusConnected},
		{name: "timed out", err: fmt.Errorf("albums: %w", context.DeadlineExceeded), want: StatusOffline},
		{name: "unreachable", err: errors.New("dial tcp: connection refused"), want: StatusOffline},
		{name: "unknown kind", err: remote.ErrUnknownKind, want: StatusOffline},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, statusOf(tt.err))
		})
	}
}
