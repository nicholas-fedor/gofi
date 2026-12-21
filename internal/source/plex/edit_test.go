// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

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

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
)

// editedList is the rating key of the playlist the edit tests change.
const editedList = "777"

// listEntry is one entry of the edited playlist.
type listEntry struct {
	// key is the track's rating key.
	key string
	// id is the entry's playlist item ID.
	id int
}

// listFake keeps playlist 777 and answers its requests as Plex does. It hands every other request
// to the fake Plex behind it, which signs gofi in.
type listFake struct {
	// next sends the other requests.
	next http.RoundTripper
	// title is the playlist's name, or "" once it is deleted.
	title string
	// entries are the playlist's entries, in order.
	entries []listEntry
	// calls are the playlist's requests, each its method and path.
	calls []string
	// lastID is the playlist item ID the last entry added took.
	lastID int
	// smart reports whether the playlist is smart.
	smart bool
	// refuse reports whether the server refuses every change with HTTP 403.
	refuse bool
	// mu guards every field.
	mu sync.Mutex
}

// newListFake connects to a fake Plex whose playlist 777, Night, holds tracks with rating keys.
//
// Parameters:
//   - t: the test.
//   - keys: the tracks' rating keys, in order.
//
// Returns:
//   - *server: the connected server, keyed plex:2.
//   - *listFake: the playlist.
func newListFake(t *testing.T, keys ...string) (*server, *listFake) {
	t.Helper()

	fake := plextest.New(t, 0, [2]int{1, 1})
	client, _ := countingClient()
	list := &listFake{
		next: client.Transport, title: "Night", entries: nil, calls: nil, lastID: 100, smart: false, refuse: false,
		mu: sync.Mutex{},
	}

	list.add(keys)

	client.Transport = list
	acct := accounts.Account{
		Kind: accounts.KindPlex, Name: "den", URL: fake.URL(), Server: accounts.KindPlex, ID: 2,
		Extra: map[string]string{tv.ExtraClient: "client-1", tv.ExtraMachine: plextest.Machine, tv.ExtraTV: fake.URL()},
	}
	fields := map[string]secrets.Secret{
		tv.FieldToken: secrets.New(fake.ServerToken()), tv.FieldAccount: secrets.New("account-token-1"),
	}

	server, err := newServer(&acct, fields, secretstest.NewMemory(), client)
	require.NoError(t, err)

	return server, list
}

// RoundTrip answers a request for playlist 777 or a new playlist, and sends any other on.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the answer.
//   - error: the transport failure of a request sent on.
func (l *listFake) RoundTrip(req *http.Request) (*http.Response, error) {
	path := req.URL.Path
	if path != "/playlists" && path != "/playlists/"+editedList && !strings.HasPrefix(path, "/playlists/"+editedList+"/") {
		return l.next.RoundTrip(req)
	}

	answer := httptest.NewRecorder()

	l.mu.Lock()
	l.calls = append(l.calls, req.Method+" "+path)
	l.serve(answer, req)
	l.mu.Unlock()

	return answer.Result(), nil
}

// serve answers a request for the playlist. l.mu is held.
//
// Parameters:
//   - w: the answer.
//   - req: the request.
func (l *listFake) serve(w http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()
	rest := strings.TrimPrefix(req.URL.Path, "/playlists/"+editedList)

	switch {
	case req.Method == http.MethodGet && rest == "":
		writeItems(w, []map[string]any{{"ratingKey": editedList, "type": "playlist", "title": l.title, "smart": l.smart}})
	case req.Method == http.MethodGet && rest == "/items":
		l.list(w, query)
	case l.refuse:
		w.WriteHeader(http.StatusForbidden)
	case req.Method == http.MethodPost && req.URL.Path == "/playlists":
		keys := uriKeys(query.Get("uri"))
		writeItems(w, []map[string]any{{
			"ratingKey": "778", "type": "playlist", "title": query.Get("title"), "leafCount": len(keys),
			"smart": query.Get("smart") != "0",
		}})
	case req.Method == http.MethodPut && rest == "":
		l.title = query.Get("title.value")
	case req.Method == http.MethodDelete && rest == "":
		l.title = ""
	case req.Method == http.MethodPut && rest == "/items":
		l.add(uriKeys(query.Get("uri")))
	case req.Method == http.MethodDelete && strings.HasPrefix(rest, "/items/"):
		id, _ := strconv.Atoi(strings.TrimPrefix(rest, "/items/"))
		l.entries = slices.DeleteFunc(l.entries, func(entry listEntry) bool { return entry.id == id })
	case req.Method == http.MethodPut && strings.HasSuffix(rest, "/move"):
		l.move(strings.TrimSuffix(strings.TrimPrefix(rest, "/items/"), "/move"), query.Get("after"))
	default:
		http.NotFound(w, req)
	}
}

// list answers a page of the playlist's entries. l.mu is held.
//
// Parameters:
//   - w: the answer.
//   - query: the request's query, with its page.
func (l *listFake) list(w http.ResponseWriter, query map[string][]string) {
	start, _ := strconv.Atoi(firstOf(query, "X-Plex-Container-Start"))
	items := make([]map[string]any, 0, len(l.entries))

	for _, entry := range l.entries[min(start, len(l.entries)):] {
		items = append(items, map[string]any{"ratingKey": entry.key, "playlistItemID": entry.id, "type": "track"})
	}

	writeItems(w, items)
}

// add adds tracks to the end of the playlist, each with a new playlist item ID. l.mu is held, or
// the fake is not shared yet.
//
// Parameters:
//   - keys: the tracks' rating keys.
func (l *listFake) add(keys []string) {
	for _, key := range keys {
		l.lastID++
		l.entries = append(l.entries, listEntry{key: key, id: l.lastID})
	}
}

// move moves an entry to follow another, or to the start. l.mu is held.
//
// Parameters:
//   - id: the entry's playlist item ID.
//   - after: the playlist item ID of the entry it is to follow, or "".
func (l *listFake) move(id, after string) {
	at := slices.IndexFunc(l.entries, func(entry listEntry) bool { return strconv.Itoa(entry.id) == id })
	moved := l.entries[at]
	l.entries = slices.Delete(l.entries, at, at+1)

	to := 1 + slices.IndexFunc(l.entries, func(entry listEntry) bool { return strconv.Itoa(entry.id) == after })
	l.entries = slices.Insert(l.entries, to, moved)
}

// set changes the fake under its lock.
//
// Parameters:
//   - change: the change.
func (l *listFake) set(change func()) {
	l.mu.Lock()
	defer l.mu.Unlock()

	change()
}

// state returns the playlist's name, its tracks' rating keys, and its requests.
//
// Returns:
//   - string: the name.
//   - []string: the rating keys, in order.
//   - []string: the requests.
func (l *listFake) state() (string, []string, []string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	keys := make([]string, 0, len(l.entries))
	for _, entry := range l.entries {
		keys = append(keys, entry.key)
	}

	return l.title, keys, slices.Clone(l.calls)
}

// writeItems writes a listing of items on one page.
//
// Parameters:
//   - w: the answer.
//   - items: the items.
func writeItems(w http.ResponseWriter, items []map[string]any) {
	raw, err := json.Marshal(map[string]any{
		"MediaContainer": map[string]any{"Metadata": items, "size": len(items), "totalSize": len(items)},
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

// uriKeys returns the rating keys a library URI names, or none for a URI of another server.
//
// Parameters:
//   - uri: the URI.
//
// Returns:
//   - []string: the rating keys.
func uriKeys(uri string) []string {
	keys, ok := strings.CutPrefix(uri, "server://"+plextest.Machine+"/com.plexapp.plugins.library/library/metadata/")
	if !ok {
		return nil
	}

	return strings.Split(keys, ",")
}

// firstOf returns the first value of a query parameter, or "".
//
// Parameters:
//   - query: the query.
//   - name: the parameter.
//
// Returns:
//   - string: the value.
func firstOf(query map[string][]string, name string) string {
	if values := query[name]; len(values) > 0 {
		return values[0]
	}

	return ""
}

// TestServerCreatePlaylist covers a new audio playlist of tracks the server's library URI names.
func TestServerCreatePlaylist(t *testing.T) {
	t.Parallel()

	server, _ := newListFake(t)

	got, err := server.CreatePlaylist(t.Context(), "Road", []string{"11", "12"})
	require.NoError(t, err)
	assert.Equal(t, catalog.Playlist{
		Source: plexKey, Ref: "778", Title: "Road", Owner: "", Count: 2, Duration: 0, Smart: false, ReadOnly: false,
	}, got)
}

// TestServerRenameAndDeletePlaylist covers a new name and a delete, and the refusals of a server
// that answers HTTP 403.
func TestServerRenameAndDeletePlaylist(t *testing.T) {
	t.Parallel()

	server, list := newListFake(t, "11")

	require.NoError(t, server.RenamePlaylist(t.Context(), editedList, "Day"))

	title, _, _ := list.state()
	assert.Equal(t, "Day", title)

	list.set(func() { list.refuse = true })

	require.ErrorIs(t, server.RenamePlaylist(t.Context(), editedList, "Dusk"), source.ErrNotAllowed)
	require.ErrorIs(t, server.DeletePlaylist(t.Context(), editedList), source.ErrNotAllowed)

	list.set(func() { list.refuse = false })

	require.NoError(t, server.DeletePlaylist(t.Context(), editedList))

	title, _, _ = list.state()
	assert.Empty(t, title)
}

// TestServerAddToPlaylist covers tracks added to the end in order, and a smart playlist, which the
// server would refill from the tracks, refused before any change.
func TestServerAddToPlaylist(t *testing.T) {
	t.Parallel()

	server, list := newListFake(t, "11")

	require.NoError(t, server.AddToPlaylist(t.Context(), editedList, []string{"12", "13"}))

	_, keys, _ := list.state()
	assert.Equal(t, []string{"11", "12", "13"}, keys)

	list.set(func() { list.smart = true })

	err := server.AddToPlaylist(t.Context(), editedList, []string{"14"})
	require.ErrorIs(t, err, source.ErrNotAllowed)
	require.ErrorIs(t, err, errSmartAdd)

	_, keys, calls := list.state()
	assert.Equal(t, []string{"11", "12", "13"}, keys)
	assert.Equal(t, "GET /playlists/777", calls[len(calls)-1])
}

// TestServerRemoveFromPlaylist covers removals of one copy of a track, found among the listed
// entries, and an entry the playlist no longer has, which removes none.
func TestServerRemoveFromPlaylist(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		entries []catalog.PlaylistEntry
		want    []string
		err     error
	}{
		{
			name: "second copy", entries: []catalog.PlaylistEntry{{Track: "11", Copy: 1}},
			want: []string{"11", "12", "13"}, err: nil,
		},
		{
			name: "several", entries: []catalog.PlaylistEntry{{Track: "13", Copy: 0}, {Track: "11", Copy: 0}},
			want: []string{"12", "11"}, err: nil,
		},
		{
			name: "gone", entries: []catalog.PlaylistEntry{{Track: "12", Copy: 0}, {Track: "19", Copy: 0}},
			want: []string{"11", "12", "11", "13"}, err: source.ErrNoEntry,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, list := newListFake(t, "11", "12", "11", "13")

			require.ErrorIs(t, server.RemoveFromPlaylist(t.Context(), editedList, tt.entries), tt.err)

			_, keys, _ := list.state()
			assert.Equal(t, tt.want, keys)
		})
	}
}

// TestServerMoveInPlaylist covers moves down, up, and to the start, and a later copy of a track
// moved up. It also covers a move after the entry before it and an entry the playlist no longer
// has, neither of which changes anything.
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
			name: "down", entry: catalog.PlaylistEntry{Track: "11", Copy: 0},
			after: &catalog.PlaylistEntry{Track: "13", Copy: 0}, want: []string{"12", "13", "11", "11"}, err: nil,
		},
		{
			name: "later copy up", entry: catalog.PlaylistEntry{Track: "11", Copy: 1},
			after: &catalog.PlaylistEntry{Track: "11", Copy: 0}, want: []string{"11", "11", "12", "13"}, err: nil,
		},
		{
			name: "to the start", entry: catalog.PlaylistEntry{Track: "13", Copy: 0},
			after: nil, want: []string{"13", "11", "12", "11"}, err: nil,
		},
		{
			name: "in place", entry: catalog.PlaylistEntry{Track: "12", Copy: 0},
			after: &catalog.PlaylistEntry{Track: "11", Copy: 0}, want: []string{"11", "12", "13", "11"}, err: nil,
		},
		{
			name: "gone", entry: catalog.PlaylistEntry{Track: "19", Copy: 0},
			after: nil, want: []string{"11", "12", "13", "11"}, err: source.ErrNoEntry,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, list := newListFake(t, "11", "12", "13", "11")

			require.ErrorIs(t, server.MoveInPlaylist(t.Context(), editedList, tt.entry, tt.after), tt.err)

			_, keys, _ := list.state()
			assert.Equal(t, tt.want, keys)
		})
	}
}
