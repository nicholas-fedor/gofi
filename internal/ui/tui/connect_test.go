// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/cache"
	"github.com/nicholas-fedor/gofi/internal/sources/jellyfin"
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
}

// connection returns the connection of the server with the given account ID, name and kind. A
// nil err gives it a mock server with no expectations, so any request to it fails the test. An
// err leaves the server out, as [remote.Register] does for a server it could not build.
func connection(t *testing.T, id int64, name, kind string, err error) remote.Connection {
	t.Helper()

	conn := remote.Connection{Server: nil, Err: err, Acct: accounts.Account{ID: id, Name: name, Kind: kind}}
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
		all = append(all, listed{err: src.Err, key: src.Key, name: src.Name, kind: src.Kind, status: src.Status})
	}

	return all
}

// TestConnectSources covers the local files coming first and the servers following
// alphabetically by name, ignoring case, with the exact name breaking a tie. A server that
// could not be connected stays listed with its error and the status that error gives it. The
// servers are mocks with no expectations, so a request to any of them at startup fails the
// test.
func TestConnectSources(t *testing.T) {
	t.Parallel()

	signedOut := fmt.Errorf("connect den: %w", secrets.ErrNotFound)
	unknown := fmt.Errorf("connect attic: %w", remote.ErrUnknownKind)

	// localListed is the local files as the sidebar shows them.
	localListed := listed{err: nil, key: "local", name: "Local", kind: "local", status: StatusConnected}

	// tests lists the connections of each case and the sources connectSources should list.
	tests := []struct {
		// name names the case.
		name string
		// conns builds the connections to list.
		conns func(t *testing.T) []remote.Connection
		// want is what the sidebar should show, in order.
		want []listed
	}{
		{
			name:  "no servers lists the local files alone",
			conns: func(*testing.T) []remote.Connection { return nil },
			want:  []listed{localListed},
		},
		{
			name: "servers follow by name ignoring case",
			conns: func(t *testing.T) []remote.Connection {
				t.Helper()

				return []remote.Connection{
					connection(t, 1, "zeta", "subsonic", nil),
					connection(t, 2, "Alpha", "jellyfin", nil),
					connection(t, 3, "parlor", "subsonic", nil),
					connection(t, 4, "Parlor", "plex", nil),
				}
			},
			want: []listed{
				localListed,
				{err: nil, key: "jellyfin:2", name: "Alpha", kind: "jellyfin", status: StatusUnchecked},
				{err: nil, key: "plex:4", name: "Parlor", kind: "plex", status: StatusUnchecked},
				{err: nil, key: "subsonic:3", name: "parlor", kind: "subsonic", status: StatusUnchecked},
				{err: nil, key: "subsonic:1", name: "zeta", kind: "subsonic", status: StatusUnchecked},
			},
		},
		{
			name: "failed servers stay listed with their error",
			conns: func(t *testing.T) []remote.Connection {
				t.Helper()

				return []remote.Connection{
					connection(t, 5, "den", "plex", signedOut),
					connection(t, 6, "bar", "subsonic", nil),
					connection(t, 7, "attic", "tape", unknown),
				}
			},
			want: []listed{
				localListed,
				{err: unknown, key: "tape:7", name: "attic", kind: "tape", status: StatusOffline},
				{err: nil, key: "subsonic:6", name: "bar", kind: "subsonic", status: StatusUnchecked},
				{err: signedOut, key: "plex:5", name: "den", kind: "plex", status: StatusSignIn},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// NewCatalog sends no query, and no case browses the local files, so no store is
			// needed.
			got := connectSources(nil, tt.conns(t))

			assert.Equal(t, tt.want, shown(got))

			for i := range got {
				assert.True(t, got[i].InSearch, "%s starts in search", got[i].Name)
			}
		})
	}
}

// TestLocalSource covers the local source browsing and searching the index through one
// catalog, registered under the local key.
func TestLocalSource(t *testing.T) {
	t.Parallel()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	src := localSource(db)

	assert.Equal(t, listed{err: nil, key: "local", name: "Local", kind: "local", status: StatusConnected}, shown([]Source{src})[0])
	assert.True(t, src.InSearch)
	assert.IsType(t, &library.Catalog{}, src.Browser)
	assert.Same(t, src.Browser, src.Searcher, "one catalog browses and searches")

	page, err := src.Browser.Albums(t.Context(), sources.AlbumQuery{Artist: "", Offset: 0, Limit: 10})
	require.NoError(t, err, "the catalog reads the store it was given")
	assert.Empty(t, page.Items)
}

// TestServerSource covers a connected server browsing through a cache in front of it and
// searching on it directly, and a server that could not be connected failing every call with
// its connect error.
func TestServerSource(t *testing.T) {
	t.Parallel()

	t.Run("connected", func(t *testing.T) {
		t.Parallel()

		conn := connection(t, 3, "parlor", "subsonic", nil)
		src := serverSource(&conn)

		require.NoError(t, src.Err)
		assert.Equal(t, StatusUnchecked, src.Status)
		assert.IsType(t, &cache.Browser{}, src.Browser)
		assert.Same(t, conn.Server, src.Searcher)
	})

	t.Run("failed", func(t *testing.T) {
		t.Parallel()

		refused := fmt.Errorf("connect parlor: %w", subsonic.ErrBadCredentials)
		conn := connection(t, 3, "parlor", "subsonic", refused)
		src := serverSource(&conn)

		require.ErrorIs(t, src.Err, refused)
		assert.Equal(t, StatusSignIn, src.Status)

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
		{name: "missing credentials", err: fmt.Errorf("connect: %w", secrets.ErrNotFound), want: StatusSignIn},
		{name: "subsonic without credentials", err: subsonic.ErrNoCredentials, want: StatusSignIn},
		{name: "subsonic refused", err: fmt.Errorf("albums: %w", subsonic.ErrBadCredentials), want: StatusSignIn},
		{name: "subsonic without tokens", err: subsonic.ErrTokenUnsupported, want: StatusSignIn},
		{name: "jellyfin refused", err: fmt.Errorf("albums: %w", jellyfin.ErrBadCredentials), want: StatusSignIn},
		{name: "plex token expired", err: fmt.Errorf("albums: %w", plex.ErrExpired), want: StatusSignIn},
		{name: "plex forbidden", err: plex.ErrForbidden, want: StatusSignIn},
		{name: "plex signed out", err: fmt.Errorf("den: %w", remote.ErrSignedOut), want: StatusSignIn},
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
