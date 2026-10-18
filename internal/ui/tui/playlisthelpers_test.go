// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// fakePlaylists is a source's browser that lists no albums and serves playlists from memory, as
// YouTube's does, and records what it is asked.
type fakePlaylists struct {
	*fakeBrowser

	// listErr fails the playlist calls when set.
	listErr error
	// playlists holds the playlists, in the account's order.
	playlists []sources.Playlist
	// videos are the videos PlaylistTracks returns for any playlist.
	videos []sources.Track
	// pages records the playlist queries, in order.
	pages []sources.ListQuery
	// lists records the playlist refs PlaylistTracks was asked for, in order.
	lists []string
}

// fakePlaylists lists playlists as YouTube does.
var _ sources.PlaylistBrowser = (*fakePlaylists)(nil)

// errPlaylists fails the fake's playlist calls.
var errPlaylists = errors.New("fake: playlists unavailable")

// Playlists records the query and returns its page of the playlists.
func (f *fakePlaylists) Playlists(_ context.Context, q sources.ListQuery) (sources.Page[sources.Playlist], error) {
	f.pages = append(f.pages, q)

	if f.listErr != nil {
		return sources.Page[sources.Playlist]{}, f.listErr
	}

	first := min(q.Offset, len(f.playlists))
	last := min(first+q.Limit, len(f.playlists))

	return sources.Page[sources.Playlist]{Items: f.playlists[first:last], Total: len(f.playlists)}, nil
}

// PlaylistTracks records the playlist and returns the videos.
func (f *fakePlaylists) PlaylistTracks(_ context.Context, playlist string) ([]sources.Track, error) {
	f.lists = append(f.lists, playlist)

	if f.listErr != nil {
		return nil, f.listErr
	}

	return f.videos, nil
}

// newFakePlaylists returns a source that lists no albums and the first three of the YouTube
// board's playlists, each holding Liked Music's videos.
func newFakePlaylists() *fakePlaylists {
	all := boardPlaylistPage().Items[:3]
	playlists := make([]sources.Playlist, 0, len(all))

	for i := range all {
		playlists = append(playlists, sources.Playlist{
			Source: boardYouTubeKey, Ref: all[i].Ref, Title: all[i].Title, Owner: all[i].Artist, Count: all[i].Tracks,
			Duration: all[i].Duration,
		})
	}

	return &fakePlaylists{
		fakeBrowser: listingBrowser(boardYouTubeKey, 0, 0), playlists: playlists, videos: likedVideos()[:20],
	}
}

// playlistsModel builds a 120x36 model over the board's local albums and a YouTube source that
// lists playlists alone, with the local files active and their first page landed. Both search
// through a fakeSearcher that finds nothing until a test gives it a reply.
//
// Parameters:
//   - t: the test.
//   - lister: the YouTube source's browser.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func playlistsModel(t *testing.T, lister *fakePlaylists) (*Model, *mocks.MockControls) {
	t.Helper()

	return playlistsModelWith(t, nil, youtubeLister(lister))
}

// playlistsModelWith builds a 120x36 model over the board's local albums and more sources, with
// gofi's own playlists from own, and the local files active with their first page landed.
//
// Parameters:
//   - t: the test.
//   - own: gofi's own playlists, or nil for none.
//   - more: the sources after the local files, in display order.
//
// Returns:
//   - *Model: the model.
//   - *mocks.MockControls: the controller mock, for setting expectations.
func playlistsModelWith(t *testing.T, own *playlists.Library, more ...Source) (*Model, *mocks.MockControls) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	files := listingBrowser(sources.LocalKey, 0, designtest.AlbumsCount)
	files.listing = designtest.BoardAlbums()

	srcs := append([]Source{{
		Browser: files, Searcher: &designtest.Searcher{Reply: designtest.AnswerWith(0, sources.Results{}, nil)}, Key: sources.LocalKey,
		Name: localName, Kind: sources.LocalKey, Status: StatusConnected, InSearch: true,
	}}, more...)

	ctrl := mocks.NewMockControls(t)
	m := NewModel(t.Context(), ctrl, &Options{
		Sources: srcs, Playlists: own, Themes: themes, Theme: "gofi", Appearance: "dark", Log: zerolog.Nop(),
	})
	drain(t, m, send(m, tea.WindowSizeMsg{Width: 120, Height: 36}))

	return m, ctrl
}

// youtubeLister returns the YouTube source of the playlists tests, which lists playlists alone
// through lister.
//
// Parameters:
//   - lister: the source's browser.
//
// Returns:
//   - Source: the source.
func youtubeLister(lister *fakePlaylists) Source {
	return Source{
		Browser: lister, Lists: lister, Searcher: &designtest.Searcher{Reply: designtest.AnswerWith(0, sources.Results{}, nil)},
		Key: boardYouTubeKey, Name: youtubeDisplay, Kind: accounts.KindYouTube,
		Sorts: []sources.AlbumSort{sources.SortAdded}, Status: StatusUnchecked, InSearch: true, PlaylistsOnly: true,
	}
}

// playlistServer returns a server of the playlists tests, which lists albums and playlists through
// lister.
//
// Parameters:
//   - key: the server's key.
//   - name: the server's name.
//   - lister: the server's browser.
//
// Returns:
//   - Source: the source.
func playlistServer(key, name string, lister *fakePlaylists) Source {
	return Source{
		Browser: lister, Lists: lister, Searcher: &designtest.Searcher{Reply: designtest.AnswerWith(0, sources.Results{}, nil)},
		Key: key, Name: name, Kind: "subsonic", Status: StatusConnected, InSearch: true,
	}
}
