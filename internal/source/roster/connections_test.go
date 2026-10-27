// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package roster

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/local"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/youtube"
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
	status source.Status
	// inSearch is whether a search of every source asks the source.
	inSearch bool
}

// errFake is the error the sources that could not be connected fail with.
var errFake = errors.New("fake failure")

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// connection returns the source of the server with the given account ID, name, kind and
// in-search setting, as the connector lists it: waiting for its first call, or failing with err
// and the status err gives it.
func connection(t *testing.T, id int64, name, kind string, inSearch bool, err error) source.Connection {
	t.Helper()

	acct := accounts.Account{ID: id, Name: name, Kind: kind, InSearch: inSearch}
	status := source.StatusUnchecked

	if err != nil {
		status = source.StatusOf(err)
	}

	return source.Connection{
		Err: err, Key: acct.Key(), Name: name, Kind: kind, Status: status, InSearch: inSearch,
		Sorts: media.AlbumSorts(),
	}
}

// shown returns what the sidebar shows of each source, in order.
func shown(list []source.Connection) []listed {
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

	signedOut := fmt.Errorf("connect den: %w: %w", source.ErrSignIn, secrets.ErrNotFound)
	unknown := fmt.Errorf("connect attic: %w", accounts.ErrUnknownKind)

	// localListed is the local files in search, as the sidebar shows them.
	localListed := listed{err: nil, key: "local", name: "Local", kind: "local", status: source.StatusConnected, inSearch: true}

	// localOut is the local files out of search, as the sidebar shows them.
	localOut := localListed
	localOut.inSearch = false

	// tests lists the connections of each case and the sources connectSources should list.
	tests := []struct {
		// conns builds the connections to list.
		conns func(t *testing.T) []source.Connection
		// name names the case.
		name string
		// want is what the sidebar should show, in order.
		want []listed
		// searchLocal is whether the local files are in search.
		searchLocal bool
	}{
		{
			name:        "no servers lists the local files alone",
			conns:       func(*testing.T) []source.Connection { return nil },
			want:        []listed{localListed},
			searchLocal: true,
		},
		{
			name:        "local files out of search",
			conns:       func(*testing.T) []source.Connection { return nil },
			want:        []listed{localOut},
			searchLocal: false,
		},
		{
			name: "servers follow by name ignoring case",
			conns: func(t *testing.T) []source.Connection {
				t.Helper()

				return []source.Connection{
					connection(t, 1, "zeta", "subsonic", true, nil),
					connection(t, 2, "Alpha", "jellyfin", true, nil),
					connection(t, 3, "parlor", "subsonic", true, nil),
					connection(t, 4, "Parlor", "plex", false, nil),
				}
			},
			want: []listed{
				localListed,
				{err: nil, key: "jellyfin:2", name: "Alpha", kind: "jellyfin", status: source.StatusUnchecked, inSearch: true},
				{err: nil, key: "plex:4", name: "Parlor", kind: "plex", status: source.StatusUnchecked, inSearch: false},
				{err: nil, key: "subsonic:3", name: "parlor", kind: "subsonic", status: source.StatusUnchecked, inSearch: true},
				{err: nil, key: "subsonic:1", name: "zeta", kind: "subsonic", status: source.StatusUnchecked, inSearch: true},
			},
			searchLocal: true,
		},
		{
			name: "failed servers stay listed with their error",
			conns: func(t *testing.T) []source.Connection {
				t.Helper()

				return []source.Connection{
					connection(t, 5, "den", "plex", false, signedOut),
					connection(t, 6, "bar", "subsonic", false, nil),
					connection(t, 7, "attic", "tape", true, unknown),
				}
			},
			want: []listed{
				localOut,
				{err: unknown, key: "tape:7", name: "attic", kind: "tape", status: source.StatusOffline, inSearch: true},
				{err: nil, key: "subsonic:6", name: "bar", kind: "subsonic", status: source.StatusUnchecked, inSearch: false},
				{err: signedOut, key: "plex:5", name: "den", kind: "plex", status: source.StatusSignIn, inSearch: false},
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
			for i := range got {
				if got[i].InSearch {
					gotKeys = append(gotKeys, got[i].Key)
				}
			}

			assert.Equal(t, wantKeys, gotKeys, "search asks the sources in search, in display order")
		})
	}
}

// TestConnectionsSources covers the sources the TUI lists from what startup connected: the local
// files first, in search as the search.local setting says, then the servers, the YouTube and the
// SoundCloud sources together by name, ignoring case.
func TestConnectionsSources(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	cfg := settings.New(db, settings.Builtin())
	_, err = cfg.Set(ctx, settings.SearchLocalKey, []string{"false"})
	require.NoError(t, err)

	conns := Connections{
		Servers: []source.Connection{connection(t, 2, "Zed", accounts.KindSubsonic, true, errFake)},
		YouTube: []youtube.Connection{{
			Source: nil, Err: errFake,
			Acct: accounts.Account{ID: 3, Name: "tube", Kind: accounts.KindYouTube, InSearch: true},
		}},
		SoundCloud: []soundcloud.Connection{{
			Source: nil, Err: errFake,
			Acct: accounts.Account{ID: 4, Name: "Mix", Kind: accounts.KindSoundCloud, InSearch: false},
		}},
		DB: db,
	}

	log := zerolog.Nop()
	list := conns.Sources(ctx, cfg, &log)

	names := make([]string, 0, len(list))
	for i := range list {
		names = append(names, list[i].Name)
	}

	assert.Equal(t, []string{localName, "Mix", "tube", "Zed"}, names)
	assert.False(t, list[0].InSearch, "the music folders follow the search.local setting")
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

	src := Local(db, true)

	assert.Equal(t, listed{
		err: nil, key: "local", name: "Local", kind: "local", status: source.StatusConnected, inSearch: true,
	}, shown([]source.Connection{src})[0])
	assert.False(t, Local(db, false).InSearch)
	assert.IsType(t, &local.Catalog{}, src.Browser)
	assert.Same(t, src.Browser, src.Searcher, "one catalog browses and searches")
	assert.Same(t, src.Browser, src.Art, "the catalog fetches the covers")
	assert.Equal(t, local.AlbumSorts(), src.Sorts)
	assert.Empty(t, src.Host, "the local files have no host")

	page, err := src.Browser.Albums(t.Context(), media.AlbumQuery{Artist: "", Offset: 0, Limit: 10})
	require.NoError(t, err, "the catalog reads the store it was given")
	assert.Empty(t, page.Items)
}
