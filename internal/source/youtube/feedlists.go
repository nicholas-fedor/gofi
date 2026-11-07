// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// The playlists YouTube keeps for every signed-in account, which a listing of its playlists
// starts with.
const (
	// LikedMusic is the ID of the songs the user liked in YouTube Music.
	LikedMusic = "LM"
	// LikedVideos is the ID of the videos the user liked on YouTube.
	LikedVideos = "LL"
	// WatchLater is the ID of the videos the user saved to watch later, which only browser
	// cookies reach, since the Data API leaves it empty.
	WatchLater = "WL"
	// History is the ref of the videos the user watched. It is YouTube's browse ID for the
	// history page, which has no playlist ID. Only browser cookies reach it, since the Data API
	// has no history.
	History = "FEhistory"
	// likedMusicTitle is what the listing calls LikedMusic.
	likedMusicTitle = "Liked Music"
	// likedVideosTitle is what the listing calls LikedVideos.
	likedVideosTitle = "Liked Videos"
	// watchLaterTitle is what the listing calls WatchLater.
	watchLaterTitle = "Watch later"
	// historyTitle is what the listing calls History.
	historyTitle = "History"
	// browsePrefix starts the IDs YouTube's listing of the user's playlists may give, VLPL… for
	// PL….
	browsePrefix = "VL"
)

// feedPlaylists reads the playlists of the user's YouTube session through yt-dlp: Liked Music,
// Liked Videos, Watch later and History, with the sizes the listing gives them, then the rest.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - []catalog.Playlist: the playlists.
//   - error: the run's failure.
func (s *Source) feedPlaylists(ctx context.Context) ([]catalog.Playlist, error) {
	args, err := s.args()
	if err != nil {
		return nil, err
	}

	listing, err := s.list(ctx, args.feed())
	if err != nil {
		return nil, fmt.Errorf("list your playlists: %w", err)
	}

	kept := []catalog.Playlist{
		s.accountPlaylist(LikedMusic, ""), s.accountPlaylist(LikedVideos, ""),
		s.accountPlaylist(WatchLater, ""), s.accountPlaylist(History, ""),
	}
	found := make([]catalog.Playlist, 0, len(listing.Entries))
	seen := map[string]bool{}

	for i := range listing.Entries {
		item := &listing.Entries[i]

		id, ok := item.feedID()
		if !ok || seen[id] {
			continue
		}

		seen[id] = true
		s.thumbs.keep(id, item.Thumbnails)

		playlist := item.playlist(s.key)

		playlist.Ref, playlist.Title = id, firstOf(playlist.Title, id)

		if at := slices.IndexFunc(kept, func(one catalog.Playlist) bool { return one.Ref == id }); at >= 0 {
			kept[at].Count, kept[at].Owner = playlist.Count, playlist.Owner

			continue
		}

		found = append(found, playlist)
	}

	return slices.Concat(kept, found), nil
}

// accountPlaylist returns one of the playlists YouTube keeps for every signed-in account.
//
// Parameters:
//   - id: [LikedMusic], [LikedVideos], [WatchLater] or [History].
//   - owner: the account's name, or "".
//
// Returns:
//   - catalog.Playlist: the playlist, of unknown size.
func (s *Source) accountPlaylist(id, owner string) catalog.Playlist {
	return catalog.Playlist{Source: s.key, Ref: id, Title: accountTitle(id), Owner: owner, Count: 0, Duration: 0}
}

// feedID returns the ID of a playlist in the listing of the user's playlists, which may name it
// in its link alone, or with the VL prefix of its browse page.
//
// Returns:
//   - string: the playlist ID, such as PL… or LM.
//   - bool: whether the entry is a playlist.
func (e *entry) feedID() (string, bool) {
	if e.IEKey != "" && e.IEKey != extractorTab {
		return "", false
	}

	id := e.ID

	parsed, err := url.Parse(e.URL)
	if err == nil && parsed.Query().Get("list") != "" {
		id = parsed.Query().Get("list")
	}

	if len(id) > len(browsePrefix) {
		id = strings.TrimPrefix(id, browsePrefix)
	}

	return id, playlistID.MatchString(id) && !videoID.MatchString(id)
}

// accountTitle names one of the playlists YouTube keeps for every signed-in account.
//
// Parameters:
//   - id: the playlist's ref.
//
// Returns:
//   - string: such as Liked Music or Watch later, or id itself for any other playlist.
func accountTitle(id string) string {
	switch id {
	case LikedMusic:
		return likedMusicTitle
	case LikedVideos:
		return likedVideosTitle
	case WatchLater:
		return watchLaterTitle
	case History:
		return historyTitle
	default:
		return id
	}
}
