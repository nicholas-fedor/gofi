// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// editedList is the ID of the playlist the fake playlist server keeps.
const editedList = "pl0"

// listServer is a fake Subsonic server that keeps one playlist, pl0, and changes it as Navidrome
// does. getPlaylist leaves out the songs it marks missing, and updatePlaylist counts the
// positions it removes among the songs getPlaylist lists. It removes them before it adds songs.
type listServer struct {
	// missing holds the IDs of the songs getPlaylist leaves out.
	missing map[string]bool
	// name is the playlist's name, or "" once it is deleted.
	name string
	// songs are the IDs of every song of the playlist, in order, the missing ones among them.
	songs []string
	// methods are the methods called, in order, each with POST after it when it came as a form.
	methods []string
	// form reports whether the server lists the formPost extension.
	form bool
	// refuse reports whether the server refuses every change with error 50.
	refuse bool
	// old reports whether createPlaylist answers without the playlist, as a server older than API
	// 1.14.0 does.
	old bool
	// mu guards every field.
	mu sync.Mutex
}

// newListServer starts a fake server whose playlist pl0, Night, holds songs, and connects to it.
//
// Parameters:
//   - t: the test.
//   - songs: the IDs of the playlist's songs, in order.
//   - missing: the IDs of the songs getPlaylist leaves out.
//   - form: whether the server lists the formPost extension.
//
// Returns:
//   - *server: the connected server, keyed subsonic:3.
//   - *listServer: the fake.
func newListServer(t *testing.T, songs, missing []string, form bool) (*server, *listServer) {
	t.Helper()

	fake := &listServer{
		missing: map[string]bool{}, name: "Night", songs: slices.Clone(songs), methods: nil,
		form: form, refuse: false, old: false, mu: sync.Mutex{},
	}

	for _, id := range missing {
		fake.missing[id] = true
	}

	served := httptest.NewServer(fake)
	t.Cleanup(served.Close)

	client, _ := countingClient()
	acct := accounts.Account{Kind: accounts.KindSubsonic, Name: "attic", URL: served.URL, Server: "navidrome", ID: 3}

	server, err := newServer(&acct, map[string]secrets.Secret{"apikey": secrets.New(subsonictest.CatalogKey)}, client)
	require.NoError(t, err)

	return server, fake
}

// ServeHTTP answers getOpenSubsonicExtensions, getPlaylist, createPlaylist, updatePlaylist and
// deletePlaylist, from the query or from a form in a POST body.
//
// Parameters:
//   - w: the response.
//   - r: the request.
func (l *listServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.ParseForm() != nil {
		http.Error(w, "bad form", http.StatusBadRequest)

		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	method := strings.TrimPrefix(r.URL.Path, "/rest/")
	if r.Method == http.MethodPost {
		l.methods = append(l.methods, method+" POST")
	} else {
		l.methods = append(l.methods, method)
	}

	switch {
	case method == "getOpenSubsonicExtensions" && l.form:
		subsonictest.WriteReply(w, "openSubsonicExtensions", []map[string]any{{"name": formPost, "versions": []int{1}}})
	case method == "getOpenSubsonicExtensions":
		subsonictest.WriteReply(w, "error", map[string]any{"code": 0, "message": "not OpenSubsonic"})
	case method == "getPlaylist":
		subsonictest.WriteReply(w, "playlist", map[string]any{"id": editedList, "name": l.name, "entry": l.entries()})
	case l.refuse:
		subsonictest.WriteReply(w, "error", map[string]any{"code": 50, "message": "not the owner"})
	case method == "createPlaylist" && l.old:
		subsonictest.WriteReply(w, "playlist", nil)
	case method == "createPlaylist":
		subsonictest.WriteReply(w, "playlist", map[string]any{
			"id": "pl9", "name": r.Form.Get("name"), "songCount": len(r.Form["songId"]), "entry": []any{},
		})
	case method == "updatePlaylist":
		l.update(r)
		subsonictest.WriteReply(w, "playlist", nil)
	case method == "deletePlaylist":
		l.name = ""
		subsonictest.WriteReply(w, "playlist", nil)
	default:
		http.NotFound(w, r)
	}
}

// entries returns the songs getPlaylist lists. l.mu is held.
//
// Returns:
//   - []subsonictest.Song: the songs that are not missing, in order.
func (l *listServer) entries() []subsonictest.Song {
	listed := make([]subsonictest.Song, 0, len(l.songs))

	for _, id := range l.songs {
		if !l.missing[id] {
			listed = append(listed, subsonictest.Song{ID: id, Title: "Song " + id, Suffix: "flac", Duration: 60})
		}
	}

	return listed
}

// update applies an updatePlaylist call: the new name, the removals counted among the listed
// songs, then the additions. l.mu is held.
//
// Parameters:
//   - r: the request, with its form parsed.
func (l *listServer) update(r *http.Request) {
	if name := r.Form.Get("name"); name != "" {
		l.name = name
	}

	listed := make([]int, 0, len(l.songs))

	for at, id := range l.songs {
		if !l.missing[id] {
			listed = append(listed, at)
		}
	}

	gone := map[int]bool{}

	for _, raw := range r.Form["songIndexToRemove"] {
		at, err := strconv.Atoi(raw)
		if err == nil && at >= 0 && at < len(listed) {
			gone[listed[at]] = true
		}
	}

	kept := make([]string, 0, len(l.songs))

	for at, id := range l.songs {
		if !gone[at] {
			kept = append(kept, id)
		}
	}

	l.songs = append(kept, r.Form["songIdToAdd"]...)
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

// state returns the playlist's name, every song in order and the methods called.
//
// Returns:
//   - string: the name, or "" once deleted.
//   - []string: the songs.
//   - []string: the methods.
func (l *listServer) state() (string, []string, []string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.name, slices.Clone(l.songs), slices.Clone(l.methods)
}

// TestServerCreatePlaylist covers a new playlist of songs, sent as a form where the server takes
// one, and a server whose answer leaves the playlist out.
func TestServerCreatePlaylist(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		form    bool
		old     bool
		want    catalog.Playlist
		methods []string
	}{
		{
			name: "form", form: true, old: false,
			want: catalog.Playlist{
				Source: serverKey, Ref: "pl9", Title: "Road", Owner: "", Count: 2, Duration: 0, Smart: false, ReadOnly: false,
			},
			methods: []string{"getOpenSubsonicExtensions", "createPlaylist POST"},
		},
		{
			name: "query", form: false, old: false,
			want: catalog.Playlist{
				Source: serverKey, Ref: "pl9", Title: "Road", Owner: "", Count: 2, Duration: 0, Smart: false, ReadOnly: false,
			},
			methods: []string{"getOpenSubsonicExtensions", "createPlaylist"},
		},
		{
			name: "old server", form: false, old: true,
			want: catalog.Playlist{
				Source: serverKey, Ref: "", Title: "Road", Owner: "", Count: 0, Duration: 0, Smart: false, ReadOnly: false,
			},
			methods: []string{"getOpenSubsonicExtensions", "createPlaylist"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, fake := newListServer(t, nil, nil, tt.form)
			fake.set(func() { fake.old = tt.old })

			got, err := server.CreatePlaylist(t.Context(), "Road", []string{"s1", "s2"})
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)

			_, _, methods := fake.state()
			assert.Equal(t, tt.methods, methods)
		})
	}
}

// TestServerRenamePlaylist covers a new name and a server that refuses a playlist the user does
// not own.
func TestServerRenamePlaylist(t *testing.T) {
	t.Parallel()

	server, fake := newListServer(t, []string{"a"}, nil, false)

	require.NoError(t, server.RenamePlaylist(t.Context(), editedList, "Day"))

	name, songs, _ := fake.state()
	assert.Equal(t, "Day", name)
	assert.Equal(t, []string{"a"}, songs)

	fake.set(func() { fake.refuse = true })

	err := server.RenamePlaylist(t.Context(), editedList, "Dusk")
	require.ErrorIs(t, err, source.ErrNotAllowed)
}

// TestServerDeletePlaylist covers a delete, and a server that refuses it.
func TestServerDeletePlaylist(t *testing.T) {
	t.Parallel()

	server, fake := newListServer(t, []string{"a"}, nil, false)

	fake.set(func() { fake.refuse = true })

	require.ErrorIs(t, server.DeletePlaylist(t.Context(), editedList), source.ErrNotAllowed)

	fake.set(func() { fake.refuse = false })

	require.NoError(t, server.DeletePlaylist(t.Context(), editedList))

	name, _, _ := fake.state()
	assert.Empty(t, name)
}

// TestServerAddToPlaylist covers songs added to the end in order, as a form where the server takes
// one and in the query otherwise.
func TestServerAddToPlaylist(t *testing.T) {
	t.Parallel()

	for _, form := range []bool{true, false} {
		t.Run("form "+strconv.FormatBool(form), func(t *testing.T) {
			t.Parallel()

			server, fake := newListServer(t, []string{"a"}, nil, form)

			require.NoError(t, server.AddToPlaylist(t.Context(), editedList, []string{"b", "c"}))

			_, songs, methods := fake.state()
			assert.Equal(t, []string{"a", "b", "c"}, songs)

			update := "updatePlaylist"
			if form {
				update += " POST"
			}

			assert.Equal(t, update, methods[len(methods)-1])
		})
	}
}

// TestServerRemoveFromPlaylist covers removals named by a track and its copy, counted among the
// songs the server lists, and an entry the playlist no longer has, which removes none.
func TestServerRemoveFromPlaylist(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		entries []catalog.PlaylistEntry
		want    []string
		err     error
	}{
		{
			name:    "second copy",
			entries: []catalog.PlaylistEntry{{Track: "a", Copy: 1}},
			want:    []string{"a", "x", "b", "c"},
			err:     nil,
		},
		{
			name:    "several",
			entries: []catalog.PlaylistEntry{{Track: "c", Copy: 0}, {Track: "a", Copy: 0}},
			want:    []string{"x", "b", "a"},
			err:     nil,
		},
		{
			name:    "gone",
			entries: []catalog.PlaylistEntry{{Track: "b", Copy: 0}, {Track: "a", Copy: 2}},
			want:    []string{"a", "x", "b", "a", "c"},
			err:     source.ErrNoEntry,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, fake := newListServer(t, []string{"a", "x", "b", "a", "c"}, []string{"x"}, false)

			err := server.RemoveFromPlaylist(t.Context(), editedList, tt.entries)
			require.ErrorIs(t, err, tt.err)

			_, songs, _ := fake.state()
			assert.Equal(t, tt.want, songs)
		})
	}
}

// TestServerMoveInPlaylist covers moves down, up, to the start and to the end, and a move after the
// entry before it, which changes nothing. It also covers entries the playlist no longer has. The
// missing song x keeps its place before the songs added back.
func TestServerMoveInPlaylist(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		entry   catalog.PlaylistEntry
		after   *catalog.PlaylistEntry
		want    []string
		updated bool
		err     error
	}{
		{
			name: "down", entry: catalog.PlaylistEntry{Track: "b", Copy: 0},
			after: &catalog.PlaylistEntry{Track: "c", Copy: 0}, want: []string{"a", "x", "c", "b", "d"},
			updated: true, err: nil,
		},
		{
			name: "up", entry: catalog.PlaylistEntry{Track: "d", Copy: 0},
			after: &catalog.PlaylistEntry{Track: "a", Copy: 0}, want: []string{"a", "x", "d", "b", "c"},
			updated: true, err: nil,
		},
		{
			name: "to the start", entry: catalog.PlaylistEntry{Track: "c", Copy: 0},
			after: nil, want: []string{"x", "c", "a", "b", "d"}, updated: true, err: nil,
		},
		{
			name: "to the end", entry: catalog.PlaylistEntry{Track: "a", Copy: 0},
			after: &catalog.PlaylistEntry{Track: "d", Copy: 0}, want: []string{"x", "b", "c", "d", "a"},
			updated: true, err: nil,
		},
		{
			name: "in place", entry: catalog.PlaylistEntry{Track: "c", Copy: 0},
			after: &catalog.PlaylistEntry{Track: "b", Copy: 0}, want: []string{"a", "x", "b", "c", "d"},
			updated: false, err: nil,
		},
		{
			name: "entry gone", entry: catalog.PlaylistEntry{Track: "c", Copy: 1},
			after: nil, want: []string{"a", "x", "b", "c", "d"}, updated: false, err: source.ErrNoEntry,
		},
		{
			name: "target gone", entry: catalog.PlaylistEntry{Track: "c", Copy: 0},
			after: &catalog.PlaylistEntry{Track: "z", Copy: 0}, want: []string{"a", "x", "b", "c", "d"},
			updated: false, err: source.ErrNoEntry,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server, fake := newListServer(t, []string{"a", "x", "b", "c", "d"}, []string{"x"}, true)

			err := server.MoveInPlaylist(t.Context(), editedList, tt.entry, tt.after)
			require.ErrorIs(t, err, tt.err)

			_, songs, methods := fake.state()
			assert.Equal(t, tt.want, songs)
			assert.Equal(t, tt.updated, slices.Contains(methods, "updatePlaylist POST"))
		})
	}
}
