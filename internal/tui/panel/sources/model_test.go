// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"bytes"
	"fmt"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// fakeLineup is a lineup that lists the sources from memory and counts them from maps, recording
// the outcomes reported for them.
type fakeLineup struct {
	// reported holds the outcome last reported for each source, by key.
	reported map[string]error
	// albums holds how many albums each source lists, by key, once counted.
	albums map[string]int
	// playlists holds how many playlists each source keeps, by key, once counted.
	playlists map[string]int
	// active is the key of the active source, which a removal of it switches away from.
	active string
	// list holds the sources, in display order.
	list []sourcecard.Source
}

// Board sources.
const (
	// localName is the name of the local files.
	localName = "Local"
	// boardServerName is the name of the Navidrome server the boards list.
	boardServerName = "Navidrome"
)

// fakeLineup implements [Lineup].
var _ Lineup = (*fakeLineup)(nil)

// Albums returns the albums counted for the source with key.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the count.
//   - bool: whether it was counted.
func (f *fakeLineup) Albums(key string) (int, bool) {
	total, ok := f.albums[key]

	return total, ok
}

// Drop removes the source with key, and makes the first source left active when it was.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - bool: whether the active source changed.
func (f *fakeLineup) Drop(key string) bool {
	f.list = slices.DeleteFunc(f.list, func(src sourcecard.Source) bool { return src.Key == key })

	if key != f.active || len(f.list) == 0 {
		return false
	}

	f.active = f.list[0].Key

	return true
}

// MarkInSearch records whether a search includes the source with a key.
//
// Parameters:
//   - key: the key of the source.
//   - on: whether it is in search.
func (f *fakeLineup) MarkInSearch(key string, on bool) {
	for i := range f.list {
		if f.list[i].Key == key {
			f.list[i].InSearch = on
		}
	}
}

// Playlists returns the playlists counted for the source with key.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the count.
//   - bool: whether it was counted.
func (f *fakeLineup) Playlists(key string) (int, bool) {
	total, ok := f.playlists[key]

	return total, ok
}

// Noted records the outcome of a call made for the source with key.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (f *fakeLineup) Noted(key string, err error) {
	f.reported[key] = err
}

// Sources returns the sources, in display order.
//
// Returns:
//   - []sourcecard.Source: a copy of the sources.
func (f *fakeLineup) Sources() []sourcecard.Source {
	return slices.Clone(f.list)
}

// Connection returns the source with key as a connection, by its key, name, and kind.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - source.Connection: the source.
//   - bool: whether the lineup holds it.
func (f *fakeLineup) Connection(key string) (source.Connection, bool) {
	at := slices.IndexFunc(f.list, func(src sourcecard.Source) bool { return src.Key == key })
	if at < 0 {
		return source.Connection{}, false
	}

	return source.Connection{Key: key, Name: f.list[at].Name, Kind: f.list[at].Kind}, true
}

// Add appends the source.
//
// Parameters:
//   - src: the source.
func (f *fakeLineup) Add(src *source.Connection) {
	f.list = append(f.list, sourcecard.Source{Key: src.Key, Name: src.Name, Kind: src.Kind, Label: src.Label})
}

// Replace gives the source with a connection's key that connection's name, and reports whether it
// is the active one.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - bool: whether it is the active source.
func (f *fakeLineup) Replace(src *source.Connection) bool {
	for i := range f.list {
		if f.list[i].Key == src.Key {
			f.list[i].Name = src.Name
		}
	}

	return src.Key == f.active
}

// Tallied records the source's album count.
//
// Parameters:
//   - key: the source's key.
//   - total: the count.
func (f *fakeLineup) Tallied(key string, total int) {
	f.albums[key] = total
}

// newFakeLineup returns a lineup of list that counts nothing, with the first source active.
//
// Parameters:
//   - list: the sources.
//
// Returns:
//   - *fakeLineup: the lineup.
func newFakeLineup(list []sourcecard.Source) *fakeLineup {
	lineup := &fakeLineup{
		reported: map[string]error{}, albums: map[string]int{}, playlists: map[string]int{}, active: "",
		list: slices.Clone(list),
	}

	if len(list) > 0 {
		lineup.active = list[0].Key
	}

	return lineup
}

// admin is the accounts, where credentials are kept, and the music folders, which the tests'
// Sources views change and read through.
type admin interface {
	Accounts
	Backend
	Folders
}

// newViewOf returns the Sources view of a fake lineup. Its calls go to admin and run at once under
// the test's context, and its failures go to log.
//
// Parameters:
//   - t: the test.
//   - lineup: the lineup.
//   - admin: the admin the calls go to.
//   - log: the log.
//
// Returns:
//   - *State: the view.
func newViewOf(t *testing.T, lineup *fakeLineup, admin admin, log *zerolog.Logger) *State {
	t.Helper()

	return New(&view.Runtime{Ctx: t.Context(), Run: designtest.Run(t)}, Deps{
		Lineup: lineup, Accounts: admin, Backend: admin, Folders: admin, Log: log, Kinds: boardKinds(),
		Declarer: &accountstest.Accounts{},
	})
}

// boardKinds returns the kinds the add source menu's board lists, in its order.
//
// Returns:
//   - []AddKind: the kinds.
func boardKinds() []AddKind {
	return []AddKind{
		{Name: accounts.KindJellyfin, Label: "Jellyfin"},
		{Name: accounts.KindSubsonic, Label: "Navidrome / Subsonic"},
		{Name: accounts.KindPlex, Label: "Plex"},
		{Name: accounts.KindSoundCloud, Label: "SoundCloud"},
		{Name: accounts.KindYouTube, Label: "YouTube"},
	}
}

// newTestState returns the Sources view of list with a fake lineup that counts nothing and an
// admin that answers nothing. The view's calls run at once under the test's context. It also
// returns the buffer the view's failures are logged to.
//
// Parameters:
//   - t: the test.
//   - list: the sources.
//
// Returns:
//   - *State: the view.
//   - *fakeLineup: the lineup.
//   - *accountstest.SourceAdmin: the admin.
//   - *bytes.Buffer: the log's buffer.
func newTestState(t *testing.T, list []sourcecard.Source) (*State, *fakeLineup, *accountstest.SourceAdmin, *bytes.Buffer) {
	t.Helper()

	lineup := newFakeLineup(list)
	admin := accountstest.NewSourceAdmin()

	var out bytes.Buffer

	log := zerolog.New(&out)

	return newViewOf(t, lineup, admin, &log), lineup, admin, &out
}

// testState returns the Sources view of list with a fake lineup that counts nothing and an admin
// that answers nothing, without handing back its fakes. The view's calls run at once under the
// test's context, and it logs nowhere.
//
// Parameters:
//   - t: the test.
//   - list: the sources.
//
// Returns:
//   - *State: the view.
func testState(t *testing.T, list []sourcecard.Source) *State {
	t.Helper()

	log := zerolog.Nop()

	return newViewOf(t, newFakeLineup(list), accountstest.NewSourceAdmin(), &log)
}

// boardList returns the sources that the Sources board lists. The local files, Jellyfin, and
// Navidrome are connected and in search, and Plex is out of search with its credentials missing.
// Jellyfin and Navidrome answer their tests through server.
//
// Parameters:
//   - server: answers the servers' tests.
//
// Returns:
//   - []sourcecard.Source: the sources.
func boardList(server *accountstest.TestedServer) []sourcecard.Source {
	return []sourcecard.Source{
		{
			Test: nil, Err: nil, Key: source.LocalKey, Name: localName, Kind: source.LocalKey,
			Label: source.LocalLabel, Host: "",
			Status: source.StatusConnected, InSearch: true, Local: true,
		},
		{
			Test: server.Test, Err: nil, Key: accountstest.JellyfinKey, Name: "Jellyfin", Kind: accounts.KindJellyfin,
			Label: "Jellyfin", Host: "jellyfin.home.lan", Status: source.StatusConnected, InSearch: true, Local: false,
		},
		{
			Test: server.Test, Err: nil, Key: designtest.ServerKey, Name: boardServerName, Kind: accounts.KindSubsonic,
			Label: "Subsonic", Host: "music.home.lan", Status: source.StatusConnected, InSearch: true, Local: false,
		},
		{
			Test: nil, Err: fmt.Errorf("connect Plex: %w: %w", source.ErrSignIn, secrets.ErrNotFound),
			Key: accountstest.PlexKey, Name: "Plex", Kind: accounts.KindPlex, Label: "Plex", Host: "plex.home.lan", Status: source.StatusSignIn,
			InSearch: false, Local: false,
		},
	}
}

// boardState returns the Sources view the board shows. It holds the board's sources with their
// album counts and the details the board's admin reads. The music folders are being scanned and
// watched, and Navidrome is focused.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *State: the view.
//   - *fakeLineup: the lineup.
func boardState(t *testing.T) (*State, *fakeLineup) {
	t.Helper()

	s, lineup, admin, _ := newTestState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))

	lineup.albums[source.LocalKey] = accountstest.LocalAlbums
	lineup.albums[accountstest.JellyfinKey] = accountstest.JellyfinAlbums
	lineup.albums[designtest.ServerKey] = accountstest.ServerAlbums

	*admin = *accountstest.BoardSourceAdmin()

	_, ok := s.Update(s.Open()())
	require.True(t, ok)

	s.Scan(true, accountstest.ScanPercent)
	s.Watch(&source.WatchStatus{Folders: nil, PollEvery: 0, Watching: true, Missing: false})
	s.follow(designtest.ServerKey)

	return s, lineup
}

// numbered returns n sources named source 0, source 1, and so on, none of them connected.
//
// Parameters:
//   - n: how many sources to return.
//
// Returns:
//   - []sourcecard.Source: the sources.
func numbered(n int) []sourcecard.Source {
	list := make([]sourcecard.Source, 0, n)

	for i := range n {
		list = append(list, sourcecard.Source{
			Test: nil, Err: nil, Key: "navidrome:" + strconv.Itoa(i), Name: "source " + strconv.Itoa(i),
			Kind: accounts.KindSubsonic, Label: "Subsonic", Host: "", Status: source.StatusUnchecked, InSearch: true, Local: false,
		})
	}

	return list
}

// TestMain points the home and XDG directories at a temporary directory, since the tests that run
// the whole TUI open a session under them.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestTab covers the Sources tab, which finds no one kind and counts each source's albums in the
// sidebar.
//
// It shows no icon, since the sidebar heads its sources with the Sources view.
func TestTab(t *testing.T) {
	t.Parallel()

	assert.Equal(t, view.Tab{
		Title: Title, Icon: "", Find: catalog.KindAll, Count: sourcelist.CountAlbums, Number: view.TabSources,
		Finds: false, Browses: false,
	}, Tab())
}

// TestFollow covers follow moving the cursor to a source's card, and leaving it for a key no source
// has. An ask to focus a source's card follows it too.
func TestFollow(t *testing.T) {
	t.Parallel()

	s := testState(t, boardList(&accountstest.TestedServer{Err: nil, Tests: 0}))

	s.follow(accountstest.JellyfinKey)
	assert.Equal(t, 1, s.cursor)

	s.follow("nowhere:1")
	assert.Equal(t, 1, s.cursor, "a key the sources do not hold leaves the cursor")

	cmd, ok := s.Update(view.FocusSourceMsg{Key: boardList(nil)[0].Key})
	require.True(t, ok)
	assert.Nil(t, cmd)
	assert.Equal(t, 0, s.cursor, "an ask to focus a card follows it")
}
