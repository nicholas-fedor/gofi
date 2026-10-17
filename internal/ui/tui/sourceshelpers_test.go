// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/adrg/xdg"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// fakeAdmin is a source admin that records what it is asked and answers from memory.
type fakeAdmin struct {
	// accountsErr fails Accounts when set.
	accountsErr error
	// backendErr fails Backend when set.
	backendErr error
	// foldersErr fails Folders when set.
	foldersErr error
	// searchErr fails SetInSearch when set.
	searchErr error
	// removeErr fails Remove when set.
	removeErr error
	// backend is what Backend returns.
	backend string
	// accounts are what Accounts returns.
	accounts []accounts.Account
	// folders are what Folders returns.
	folders []string
	// searched records each SetInSearch call as key=on, in order.
	searched []string
	// removed records the keys Remove was asked for, in order.
	removed []string
}

// testedServer is a server's searcher that answers tests with err and counts them.
type testedServer struct {
	// err is what Describe returns.
	err error
	// tests counts the calls to Describe.
	tests int
}

// Board sources.
const (
	// boardJellyfinKey is the key of the Jellyfin server the Sources board lists.
	boardJellyfinKey = "jellyfin:2"
	// boardPlexKey is the key of the Plex server the Sources board lists.
	boardPlexKey = "plex:4"
	// boardJellyfinCount is the number of albums the Sources board shows for Jellyfin.
	boardJellyfinCount = 498
	// boardScanPercent is how far the scan has come on the Sources board.
	boardScanPercent = 62
)

// The fakes stand in for the admin and a connected server.
var (
	_ SourceAdmin     = (*fakeAdmin)(nil)
	_ describer       = (*testedServer)(nil)
	_ search.Searcher = (*testedServer)(nil)
)

// Accounts returns the accounts, or accountsErr.
//
// Returns:
//   - []accounts.Account: the accounts.
//   - error: accountsErr.
func (f *fakeAdmin) Accounts(context.Context) ([]accounts.Account, error) {
	return f.accounts, f.accountsErr
}

// Backend returns the backend, or backendErr.
//
// Returns:
//   - string: the backend.
//   - error: backendErr.
func (f *fakeAdmin) Backend(context.Context) (string, error) {
	return f.backend, f.backendErr
}

// Folders returns the folders, or foldersErr.
//
// Returns:
//   - []string: the folders.
//   - error: foldersErr.
func (f *fakeAdmin) Folders(context.Context) ([]string, error) {
	return f.folders, f.foldersErr
}

// Remove records the key and returns removeErr.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - error: removeErr.
func (f *fakeAdmin) Remove(_ context.Context, key string) error {
	f.removed = append(f.removed, key)

	return f.removeErr
}

// SetInSearch records the change and returns searchErr.
//
// Parameters:
//   - key: the key of the source.
//   - on: whether the source goes in search.
//
// Returns:
//   - error: searchErr.
func (f *fakeAdmin) SetInSearch(_ context.Context, key string, on bool) error {
	f.searched = append(f.searched, fmt.Sprintf("%s=%t", key, on))

	return f.searchErr
}

// Describe counts the test and returns err.
//
// Returns:
//   - string: the software, navidrome.
//   - error: err.
func (s *testedServer) Describe(context.Context) (string, error) {
	s.tests++

	return "navidrome", s.err
}

// Search finds nothing.
//
// Returns:
//   - sources.Results: no matches.
//   - error: nil.
func (s *testedServer) Search(context.Context, string, int) (sources.Results, error) {
	return sources.Results{Artists: nil, Albums: nil, Tracks: nil}, nil
}

// testSources returns the Sources view of list with a fake admin that answers nothing, whose
// calls run at once under the test's context and whose failures are logged nowhere.
func testSources(t *testing.T, list []Source) *sourcesState {
	t.Helper()

	s, _, _ := loggedSources(t, list)

	return s
}

// loggedSources returns the Sources view of list with a fake admin, whose calls run at once
// under the test's context, and the buffer its failures are logged to.
func loggedSources(t *testing.T, list []Source) (*sourcesState, *fakeAdmin, *bytes.Buffer) {
	t.Helper()

	admin := &fakeAdmin{
		accountsErr: nil, backendErr: nil, foldersErr: nil, searchErr: nil, removeErr: nil, backend: "",
		accounts: nil, folders: nil, searched: nil, removed: nil,
	}

	var out bytes.Buffer

	log := zerolog.New(&out)
	ctx := t.Context()
	run := func(fn func(ctx context.Context) tea.Msg) tea.Cmd {
		return func() tea.Msg { return fn(ctx) }
	}

	return newSourcesState(newSourceSet(ctx, list), admin, run, &log), admin, &out
}

// boardLineup returns the sources the Sources board lists: the local files, Jellyfin and
// Navidrome connected and in search, and Plex out of search with its credentials missing.
// Jellyfin and Navidrome answer their tests through server.
func boardLineup(server *testedServer) []Source {
	return []Source{
		{
			Browser: nil, Searcher: nil, Err: nil, Key: sources.LocalKey, Name: localName, Kind: sources.LocalKey,
			Status: StatusConnected, InSearch: true,
		},
		{
			Browser: nil, Searcher: server, Err: nil, Key: boardJellyfinKey, Name: "Jellyfin",
			Kind: accounts.KindJellyfin, Status: StatusConnected, InSearch: true,
		},
		{
			Browser: nil, Searcher: server, Err: nil, Key: designtest.ServerKey, Name: boardServerName,
			Kind: accounts.KindSubsonic, Status: StatusConnected, InSearch: true,
		},
		{
			Browser: unavailable{err: nil}, Searcher: unavailable{err: nil},
			Err: fmt.Errorf("connect Plex: %w: %w", sources.ErrSignIn, secrets.ErrNotFound), Key: boardPlexKey,
			Name: "Plex", Kind: accounts.KindPlex, Status: StatusSignIn, InSearch: false,
		},
	}
}

// boardSources returns the Sources view the board shows: the board's sources with their album
// counts and details, the music folders being scanned and watched, and Navidrome focused.
func boardSources(t *testing.T) *sourcesState {
	t.Helper()

	s := testSources(t, boardLineup(&testedServer{err: nil, tests: 0}))

	s.lineup.tallied(sources.LocalKey, kindAlbums, designAlbumCount)
	s.lineup.tallied(boardJellyfinKey, kindAlbums, boardJellyfinCount)
	s.lineup.tallied(designtest.ServerKey, kindAlbums, menuServerCount)

	s.details = sourceDetails{
		servers: map[string]serverDetails{
			boardJellyfinKey:     {url: "https://jellyfin.home.lan", user: "nick"},
			designtest.ServerKey: {url: "https://music.home.lan", user: "nick"},
			boardPlexKey:         {url: "https://plex.home.lan:32400", user: "nick"},
		},
		backend: keyringBackend,
		folders: []string{filepath.Join(xdg.Home, "Music"), "/mnt/nas/music"},
	}
	s.local = localActivity{percent: boardScanPercent, poll: 0, scanning: true, watching: true}
	s.cursor = 2

	return s
}
