// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Searching.
const (
	// searchLimit is the most results of each kind one search asks for.
	searchLimit = 50
	// playlistGrace is how much longer the playlist search may take once the video search has
	// answered, so a slow playlist search never holds the videos back.
	playlistGrace = time.Second
)

// searchAll finds the videos and the playlists that match query, in YouTube's order. It runs two
// searches at the same time. The videos come through yt-dlp's ytsearch, and the playlists
// through YouTube's search page with its playlist filter. YouTube Music's own search gives
// yt-dlp each song's ID and title alone, without its artist, length or thumbnail, so YouTube's
// search serves both. A failed or slow playlist search leaves the videos found.
//
// Parameters:
//   - ctx: bounds the runs.
//   - query: the words to match, as the user typed them.
//   - limit: the most videos and the most playlists to return, at most 50.
//
// Returns:
//   - catalog.Results: the videos as tracks, and the playlists.
//   - error: the video search's failure.
func (s *service) searchAll(ctx context.Context, query string, limit int) (catalog.Results, error) {
	query = links.CleanQuery(query)
	if query == "" || limit < 1 {
		return catalog.Results{}, nil
	}

	limit = min(limit, searchLimit)

	listCtx, stopLists := context.WithCancel(ctx)
	defer stopLists()

	var (
		wg        sync.WaitGroup
		playlists []catalog.Playlist
	)

	wg.Go(func() {
		found, err := s.searchPlaylists(listCtx, query, limit)
		if err == nil {
			playlists = found
		}
	})

	tracks, err := s.searchVideos(ctx, query, limit)

	grace := time.AfterFunc(playlistGrace, stopLists)
	defer grace.Stop()

	wg.Wait()

	if err != nil {
		return catalog.Results{}, err
	}

	return catalog.Results{Artists: nil, Albums: nil, Tracks: tracks, Playlists: playlists}, nil
}

// Search finds the videos and the playlists that match query, or the matches of one kind alone,
// so a find runs yt-dlp for nothing it drops. A search of one kind finds the playlists through
// the playlist search alone, and the videos through the video search alone. It finds no artists
// or albums, which YouTube's search does not find, and runs no yt-dlp for them.
//
// Parameters:
//   - ctx: bounds the run.
//   - query: the words to match, as the user typed them.
//   - kind: the kind of match to return, or [catalog.KindAll] for every kind.
//   - limit: the most matches to return, at most 50.
//
// Returns:
//   - catalog.Results: the matches of kind, with the other kinds empty.
//   - error: the search's failure.
func (s *service) Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error) {
	query = links.CleanQuery(query)
	if query == "" || limit < 1 {
		return catalog.Results{}, nil
	}

	limit = min(limit, searchLimit)

	switch kind {
	case catalog.KindPlaylists:
		playlists, err := s.searchPlaylists(ctx, query, limit)
		if err != nil {
			return catalog.Results{}, err
		}

		return catalog.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: playlists}, nil
	case catalog.KindTracks:
		tracks, err := s.searchVideos(ctx, query, limit)
		if err != nil {
			return catalog.Results{}, err
		}

		return catalog.Results{Artists: nil, Albums: nil, Tracks: tracks, Playlists: nil}, nil
	case catalog.KindAll:
		return s.searchAll(ctx, query, limit)
	case catalog.KindArtists, catalog.KindAlbums:
		return catalog.Results{}, nil
	default:
		return catalog.Results{}, nil
	}
}

// Link reads what a YouTube or YouTube Music link names: a video, or a playlist, a mix or an
// album, with the video it names to start from.
//
// Parameters:
//   - ctx: bounds the run.
//   - raw: the link, such as https://youtu.be/dQw4w9WgXcQ or
//     https://music.youtube.com/playlist?list=OLAK5uy_example.
//
// Returns:
//   - []catalog.Track: the playable videos the link names, in order.
//   - int: the index of the track to play first: the linked video in a playlist, or 0.
//   - error: an error for a link that is no YouTube video or playlist, or the run's failure.
func (s *service) Link(ctx context.Context, raw string) ([]catalog.Track, int, error) {
	found, err := links.Parse(raw)
	if err != nil {
		return nil, 0, err
	}

	if found.Playlist == "" {
		track, videoErr := s.video(ctx, found)
		if videoErr != nil {
			return nil, 0, videoErr
		}

		return []catalog.Track{track}, 0, nil
	}

	args, err := s.args()
	if err != nil {
		return nil, 0, err
	}

	listing, err := s.list(ctx, args.Playlist(found.Page()))
	if err != nil {
		return nil, 0, fmt.Errorf("read link: %w", err)
	}

	tracks := listing.tracks(s.key, s.locked())
	start := max(slices.IndexFunc(tracks, func(track catalog.Track) bool { return track.Ref == found.Video }), 0)

	return tracks, start, nil
}

// video reads the metadata of one video.
//
// Parameters:
//   - ctx: bounds the run.
//   - found: the link's target, a video.
//
// Returns:
//   - catalog.Track: the video as a track.
//   - error: [ytdlp.ErrUnavailable] for a video that cannot play, [ytdlp.ErrBadOutput], or the run's
//     failure.
func (s *service) video(ctx context.Context, found links.Target) (catalog.Track, error) {
	args, err := s.args()
	if err != nil {
		return catalog.Track{}, err
	}

	out, err := s.runner.Output(ctx, args.Video(found.Page()))
	if err != nil {
		return catalog.Track{}, fmt.Errorf("read link: %w", err)
	}

	video, err := decodeEntry(ytdlp.LastLine(out))
	if err != nil {
		return catalog.Track{}, fmt.Errorf("read link: %w", err)
	}

	if !video.isVideo(s.locked()) {
		return catalog.Track{}, fmt.Errorf("read link: %w: %s", ytdlp.ErrUnavailable, found.Video)
	}

	s.thumbs.keep(video.ID, video.Thumbnails)

	return video.track(s.key), nil
}

// playlists returns the playlists of a flat listing, in order.
//
// Parameters:
//   - key: the key of the source that lists them.
//
// Returns:
//   - []catalog.Playlist: the playlists.
func (e *entry) playlists(key string) []catalog.Playlist {
	found := make([]catalog.Playlist, 0, len(e.Entries))

	for i := range e.Entries {
		if e.Entries[i].isPlaylist() {
			found = append(found, e.Entries[i].playlist(key))
		}
	}

	return found
}

// searchPlaylists runs YouTube's playlist search.
//
// Parameters:
//   - ctx: bounds the run.
//   - query: the cleaned query.
//   - limit: the most playlists.
//
// Returns:
//   - []catalog.Playlist: the playlists, in YouTube's order.
//   - error: the run's failure.
func (s *service) searchPlaylists(ctx context.Context, query string, limit int) ([]catalog.Playlist, error) {
	args, err := s.args()
	if err != nil {
		return nil, err
	}

	listing, err := s.list(ctx, args.PlaylistSearch(links.PlaylistSearchPage(query), limit))
	if err != nil {
		return nil, fmt.Errorf("search playlists: %w", err)
	}

	return listing.playlists(s.key), nil
}

// searchVideos runs yt-dlp's video search.
//
// Parameters:
//   - ctx: bounds the run.
//   - query: the cleaned query.
//   - limit: the most videos.
//
// Returns:
//   - []catalog.Track: the playable videos, in YouTube's order.
//   - error: the run's failure.
func (s *service) searchVideos(ctx context.Context, query string, limit int) ([]catalog.Track, error) {
	args, err := s.args()
	if err != nil {
		return nil, err
	}

	listing, err := s.list(ctx, args.Search(query, limit))
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	return listing.tracks(s.key, s.locked()), nil
}
