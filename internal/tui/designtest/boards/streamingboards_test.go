// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/search"
	"github.com/nicholas-fedor/gofi/internal/source"
	sourcemocks "github.com/nicholas-fedor/gofi/internal/source/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// streamingBoards returns how the rig builds the search boards of the streaming services, each
// over the Playlists view of the service after a search for "teardrop" of every source:
//   - the YouTube board, which YouTube answered in 2.8 s with ten videos and ten playlists, with
//     the results in focus.
//   - the SoundCloud board, which SoundCloud answered in 1.4 s with ten tracks and ten playlists,
//     with the cursor on SoundCloud's first track. A preview and a blocked track do not play in
//     full, and Dub Teardrop is a favorite.
//
// On both, Local answered in 18 ms with Mezzanine's Teardrop, and Jellyfin is still searching.
// Navidrome timed out, and Plex is out of search.
//
// Parameters:
//   - board: the board's name.
//
// Returns:
//   - boardBuild: the build, or nil.
//   - bool: whether board is one of them.
func streamingBoards(board string) (boardBuild, bool) {
	switch board {
	case "search-120x36-youtube":
		return serviceSearchBoard(playlistsSources, "YouTube",
			library.AnswerWith(2800*time.Millisecond, library.YouTubeSearchResults(), nil), keymap.Down), true
	case "search-120x36-soundcloud":
		return serviceSearchBoard(soundcloudSearchSources, "SoundCloud",
			library.AnswerWith(1400*time.Millisecond, soundcloudResults(), nil), keymap.Down, keymap.NextFocus), true
	default:
		return nil, false
	}
}

// serviceSearchBoard returns the build of a streaming service's search board.
//
// The Playlists view lists the service. Then the search for "teardrop" lands every answer that
// comes, and the keys are pressed. The service is the last of the sources.
//
// Parameters:
//   - srcs: returns the sources the TUI lists.
//   - name: the service's name.
//   - answer: the service's reply.
//   - keys: the keys.
//
// Returns:
//   - boardBuild: the build.
func serviceSearchBoard(srcs func() []source.Connection, name string, answer reply, keys ...string) boardBuild {
	return func(t *testing.T, board string, width, height int) *rig.Rig {
		t.Helper()

		teardrop := catalog.Results{Tracks: []catalog.Track{{
			Source: source.LocalKey, Ref: "/music/teardrop.flac", Title: "Teardrop", Artist: "Massive Attack",
			Album: "Mezzanine", Duration: designtest.MinSec(5, 29),
		}}}

		listed := srcs()
		for i, answered := range []reply{
			library.AnswerWith(18*time.Millisecond, teardrop, nil), library.Hangs,
			library.AnswerWith(0, catalog.Results{}, fmt.Errorf("navidrome: %w", search.ErrTimedOut)),
		} {
			listed[i].Searcher = &library.Searcher{Reply: answered}
		}

		listed[3].Searcher, listed[3].InSearch = sourcemocks.NewMockSearcher(t), false
		listed[len(listed)-1].Searcher = &library.Searcher{Reply: answer}

		cfg := listsConfig(t, listed)
		if name == "SoundCloud" {
			favorDub(t, cfg.Favorites)
		}

		r := openBoard(t, board, width, height, cfg)
		countServer(r)
		pickListed(r, width, height, name, boardServerName, name)
		r.Press(keymap.Search)

		// The debounce of the last key ends, and the search asks every source in search.
		asks := r.Update(r.Type("teardrop")())
		landAnswers(t, r, asks, 3)
		r.Press(keys...)

		return r
	}
}

// soundcloudSearchSources returns the sources of the SoundCloud search board, whose SoundCloud
// source serves a preview of one track alone and does not stream another.
//
// Returns:
//   - []source.Connection: the sources.
func soundcloudSearchSources() []source.Connection {
	srcs := soundcloudListsSources()
	srcs[len(srcs)-1].Avail = library.Availabilities{
		boardPreviewRef: catalog.PreviewOnly, boardBlockedRef: catalog.Unavailable,
	}

	return srcs
}

// favorDub keeps Dub Teardrop, the SoundCloud search board's favorite track.
//
// Parameters:
//   - t: the test.
//   - favs: the favorites library.
func favorDub(t *testing.T, favs *favorites.Library) {
	t.Helper()

	for _, track := range soundcloudResults().Tracks {
		if track.Ref != boardDubRef {
			continue
		}

		item := queue.ItemOf(track)
		fav, err := favorites.Resolve(t.Context(), nil, nil, &favorites.Subject{Play: &item})
		require.NoError(t, err)

		_, err = favs.Toggle(t.Context(), &fav)
		require.NoError(t, err)
	}
}
