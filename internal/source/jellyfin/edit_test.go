// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package jellyfin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/jellyfin/api"
)

// listServer is a fake Jellyfin server that keeps one playlist, pl, and changes it as Jellyfin
// does. Every entry of an item shares the item's ID as its entry ID. A removal takes every copy,
// and a move takes the first.
type listServer struct {
	// name is the playlist's name, or "" once it is deleted.
	name string
	// entries are the item IDs of the playlist's entries, in order.
	entries []string
	// created is the body of the last request that created a playlist.
	created map[string]any
	// calls are the requests, each its method and path.
	calls []string
	// refuse reports whether the server refuses every change.
	refuse bool
	// mu guards every field.
	mu sync.Mutex
}

// newListServer starts a fake server whose playlist pl, Night, holds entries, and connects to it.
//
// Parameters:
//   - t: the test.
//   - entries: the item IDs of the playlist's entries, in order.
//
// Returns:
//   - *server: the connected server, keyed "jellyfin:7".
//   - *listServer: the fake.
func newListServer(t *testing.T, entries []string) (*server, *listServer) {
	t.Helper()

	fake := &listServer{
		name: "Night", entries: slices.Clone(entries), created: nil, calls: nil, refuse: false, mu: sync.Mutex{},
	}

	served := httptest.NewServer(fake)
	t.Cleanup(served.Close)

	client, _ := countingClient()
	acct := accounts.Account{
		Kind: accounts.KindJellyfin, Name: "den", URL: served.URL, ID: 7,
		Extra: map[string]string{extraUser: jellyfintest.CatalogUserID, extraDevice: "device-1"},
	}

	server, err := newServer(
		&acct, map[string]secrets.Secret{fieldToken: secrets.New(jellyfintest.CatalogToken)}, client, api.StreamContainers,
	)
	require.NoError(t, err)

	return server, fake
}

// ServeHTTP answers the playlist's entries and the calls that change playlists.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (l *listServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.calls = append(l.calls, r.Method+" "+r.URL.Path)
	query := r.URL.Query()

	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/Playlists/pl/Items":
		l.list(w)
	case l.refuse && r.Method == http.MethodDelete && r.URL.Path == "/Items/pl":
		w.WriteHeader(http.StatusUnauthorized)
	case l.refuse:
		w.WriteHeader(http.StatusForbidden)
	case r.Method == http.MethodPost && r.URL.Path == "/Playlists":
		_ = json.NewDecoder(r.Body).Decode(&l.created)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"Id":"pl9"}`))
	case r.Method == http.MethodPost && r.URL.Path == "/Playlists/pl":
		var body map[string]string

		_ = json.NewDecoder(r.Body).Decode(&body)
		l.name = body["Name"]
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodDelete && r.URL.Path == "/Items/pl":
		l.name = ""
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && r.URL.Path == "/Playlists/pl/Items":
		l.entries = append(l.entries, strings.Split(query.Get("ids"), ",")...)
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodDelete && r.URL.Path == "/Playlists/pl/Items":
		gone := strings.Split(query.Get("entryIds"), ",")
		l.entries = slices.DeleteFunc(l.entries, func(id string) bool { return slices.Contains(gone, id) })
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/Playlists/pl/Items/"):
		l.move(w, strings.Split(strings.TrimPrefix(r.URL.Path, "/Playlists/pl/Items/"), "/"))
	default:
		http.NotFound(w, r)
	}
}

// list answers the playlist's entries, each an audio item whose entry ID is its own. l.mu is held.
//
// Parameters:
//   - w: the response.
func (l *listServer) list(w http.ResponseWriter) {
	items := make([]map[string]any, 0, len(l.entries))

	for _, id := range l.entries {
		items = append(items, map[string]any{"Id": id, "PlaylistItemId": id, "Name": "Song " + id, "Type": "Audio"})
	}

	raw, err := json.Marshal(map[string]any{"Items": items, "TotalRecordCount": len(items)})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

// move moves the first entry with an entry ID to a position. l.mu is held.
//
// Parameters:
//   - w: the response.
//   - parts: the entry ID, Move, and the position.
func (l *listServer) move(w http.ResponseWriter, parts []string) {
	at := slices.Index(l.entries, parts[0])

	to, err := strconv.Atoi(parts[2])
	if at < 0 || err != nil {
		http.NotFound(w, nil)

		return
	}

	l.entries = slices.Insert(slices.Delete(l.entries, at, at+1), to, parts[0])
	w.WriteHeader(http.StatusNoContent)
}

// set changes the fake under its lock.
//
// Parameters:
//   - change: the change.
func (l *listServer) set(change func()) {
	l.mu.Lock()
	defer l.mu.Unlock()

	change()
}

// state returns the playlist's name, its entries, and the calls made.
//
// Returns:
//   - string: the name.
//   - []string: the entries.
//   - []string: the calls.
func (l *listServer) state() (string, []string, []string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.name, slices.Clone(l.entries), slices.Clone(l.calls)
}

// TestServerCreatePlaylist covers a new private playlist of audio items for the user.
func TestServerCreatePlaylist(t *testing.T) {
	t.Parallel()

	server, fake := newListServer(t, nil)

	got, err := server.CreatePlaylist(t.Context(), "Road", []string{"a", "b"})
	require.NoError(t, err)
	assert.Equal(t, catalog.Playlist{
		Source: "jellyfin:7", Ref: "pl9", Title: "Road", Owner: "", Count: 2, Duration: 0, Smart: false, ReadOnly: false,
	}, got)

	assert.Equal(t, map[string]any{
		"Name": "Road", "Ids": []any{"a", "b"}, "UserId": jellyfintest.CatalogUserID, "MediaType": "Audio",
		"IsPublic": false,
	}, fake.created)
}

// TestServerRenameAndDeletePlaylist covers a new name and a delete, and the refusals of a
// playlist the user may not change or delete.
func TestServerRenameAndDeletePlaylist(t *testing.T) {
	t.Parallel()

	server, fake := newListServer(t, []string{"a"})

	require.NoError(t, server.RenamePlaylist(t.Context(), "pl", "Day"))

	name, _, _ := fake.state()
	assert.Equal(t, "Day", name)

	fake.set(func() { fake.refuse = true })

	require.ErrorIs(t, server.RenamePlaylist(t.Context(), "pl", "Dusk"), source.ErrNotAllowed)
	require.ErrorIs(t, server.DeletePlaylist(t.Context(), "pl"), source.ErrNotAllowed)

	fake.set(func() { fake.refuse = false })

	require.NoError(t, server.DeletePlaylist(t.Context(), "pl"))

	name, _, _ = fake.state()
	assert.Empty(t, name)
}

// TestServerAddToPlaylist covers tracks added to the end in order, 100 to a request, and a
// refused add.
func TestServerAddToPlaylist(t *testing.T) {
	t.Parallel()

	server, fake := newListServer(t, []string{"a"})

	added := make([]string, 0, 150)
	for i := range 150 {
		added = append(added, "t"+strconv.Itoa(i))
	}

	require.NoError(t, server.AddToPlaylist(t.Context(), "pl", added))

	_, entries, calls := fake.state()
	assert.Equal(t, append([]string{"a"}, added...), entries)
	assert.Equal(t, []string{"POST /Playlists/pl/Items", "POST /Playlists/pl/Items"}, calls)

	fake.set(func() { fake.refuse = true })

	require.ErrorIs(t, server.AddToPlaylist(t.Context(), "pl", []string{"b"}), source.ErrNotAllowed)
}

// TestServerRemoveFromPlaylist covers removals found among the listed entries, which take every
// copy of a track, and an entry the playlist no longer has, which removes none.
func TestServerRemoveFromPlaylist(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		entries []catalog.PlaylistEntry
		want    []string
		err     error
	}{
		{
			name: "one", entries: []catalog.PlaylistEntry{{Track: "b", Copy: 0}},
			want: []string{"a", "c", "a"}, err: nil,
		},
		{
			name: "every copy", entries: []catalog.PlaylistEntry{{Track: "a", Copy: 1}},
			want: []string{"b", "c"}, err: nil,
		},
		{
			name: "gone", entries: []catalog.PlaylistEntry{{Track: "b", Copy: 0}, {Track: "z", Copy: 0}},
			want: []string{"a", "b", "c", "a"}, err: source.ErrNoEntry,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, fake := newListServer(t, []string{"a", "b", "c", "a"})

			require.ErrorIs(t, server.RemoveFromPlaylist(t.Context(), "pl", tt.entries), tt.err)

			_, entries, _ := fake.state()
			assert.Equal(t, tt.want, entries)
		})
	}
}

// TestServerMoveInPlaylist covers moves down, up, and to the start, and a move after the entry
// before it, which changes nothing. It also covers an entry the playlist no longer has, and a later
// copy of a track, which the server cannot move.
func TestServerMoveInPlaylist(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		entry catalog.PlaylistEntry
		after *catalog.PlaylistEntry
		want  []string
		err   error
	}{
		{
			name: "down", entry: catalog.PlaylistEntry{Track: "a", Copy: 0},
			after: &catalog.PlaylistEntry{Track: "c", Copy: 0}, want: []string{"b", "c", "a", "d"}, err: nil,
		},
		{
			name: "up", entry: catalog.PlaylistEntry{Track: "d", Copy: 0},
			after: &catalog.PlaylistEntry{Track: "a", Copy: 0}, want: []string{"a", "d", "b", "c"}, err: nil,
		},
		{
			name: "to the start", entry: catalog.PlaylistEntry{Track: "c", Copy: 0},
			after: nil, want: []string{"c", "a", "b", "d"}, err: nil,
		},
		{
			name: "in place", entry: catalog.PlaylistEntry{Track: "b", Copy: 0},
			after: &catalog.PlaylistEntry{Track: "a", Copy: 0}, want: []string{"a", "b", "c", "d"}, err: nil,
		},
		{
			name: "gone", entry: catalog.PlaylistEntry{Track: "z", Copy: 0},
			after: nil, want: []string{"a", "b", "c", "d"}, err: source.ErrNoEntry,
		},
		{
			name: "later copy", entry: catalog.PlaylistEntry{Track: "a", Copy: 1},
			after: nil, want: []string{"a", "b", "c", "d"}, err: errLaterCopy,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, fake := newListServer(t, []string{"a", "b", "c", "d"})

			require.ErrorIs(t, server.MoveInPlaylist(t.Context(), "pl", tt.entry, tt.after), tt.err)

			_, entries, _ := fake.state()
			assert.Equal(t, tt.want, entries)
		})
	}
}
