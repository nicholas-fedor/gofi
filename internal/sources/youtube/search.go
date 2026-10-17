// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube/ytdlp"
)

// Searching.
const (
	// searchLimit is the most results of each kind one search asks for.
	searchLimit = 50
	// playlistGrace is how much longer the playlist search may take once the video search has
	// answered, so a slow playlist search never holds the videos back.
	playlistGrace = time.Second
)

// Search finds the videos and the playlists that match query, in YouTube's order: the videos
// through yt-dlp's ytsearch, and the playlists through YouTube's search page with its playlist
// filter, at the same time. YouTube Music's own search gives yt-dlp each song's ID and title
// alone, without its artist, length or thumbnail, so YouTube's search serves both. A failed or
// slow playlist search leaves the videos found.
//
// Parameters:
//   - ctx: bounds the runs.
//   - query: the words to match, as the user typed them.
//   - limit: the most videos and the most playlists to return, at most 50.
//
// Returns:
//   - sources.Results: the videos as tracks, and the playlists.
//   - error: the video search's failure.
func (s *Source) Search(ctx context.Context, query string, limit int) (sources.Results, error) {
	query = cleanQuery(query)
	if query == "" || limit < 1 {
		return sources.Results{}, nil
	}

	limit = min(limit, searchLimit)

	listCtx, stopLists := context.WithCancel(ctx)
	defer stopLists()

	var (
		wg        sync.WaitGroup
		playlists []sources.Playlist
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
		return sources.Results{}, err
	}

	return sources.Results{Artists: nil, Albums: nil, Tracks: tracks, Playlists: playlists}, nil
}

// SearchKind finds the matches of one kind alone, so a find runs yt-dlp for nothing it drops:
// the playlists through the playlist search alone, the videos through the video search alone,
// and no artists or albums, which YouTube's search does not find, without running yt-dlp.
//
// Parameters:
//   - ctx: bounds the run.
//   - query: the words to match, as the user typed them.
//   - kind: the kind of match to return.
//   - limit: the most matches to return, at most 50.
//
// Returns:
//   - sources.Results: the matches of kind, with the other kinds empty.
//   - error: the search's failure.
func (s *Source) SearchKind(
	ctx context.Context, query string, kind search.Kind, limit int,
) (sources.Results, error) {
	query = cleanQuery(query)
	if query == "" || limit < 1 {
		return sources.Results{}, nil
	}

	limit = min(limit, searchLimit)

	switch kind {
	case search.KindPlaylists:
		playlists, err := s.searchPlaylists(ctx, query, limit)
		if err != nil {
			return sources.Results{}, err
		}

		return sources.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: playlists}, nil
	case search.KindTracks:
		tracks, err := s.searchVideos(ctx, query, limit)
		if err != nil {
			return sources.Results{}, err
		}

		return sources.Results{Artists: nil, Albums: nil, Tracks: tracks, Playlists: nil}, nil
	case search.KindAll:
		return s.Search(ctx, query, limit)
	case search.KindArtists, search.KindAlbums:
		return sources.Results{}, nil
	default:
		return sources.Results{}, nil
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
//   - []sources.Track: the playable videos the link names, in order.
//   - int: the index of the track to play first: the linked video in a playlist, or 0.
//   - error: [ErrNotYouTube], or the run's failure.
func (s *Source) Link(ctx context.Context, raw string) ([]sources.Track, int, error) {
	found, err := parseLink(raw)
	if err != nil {
		return nil, 0, err
	}

	if found.playlist == "" {
		track, videoErr := s.video(ctx, found)
		if videoErr != nil {
			return nil, 0, videoErr
		}

		return []sources.Track{track}, 0, nil
	}

	args, err := s.args()
	if err != nil {
		return nil, 0, err
	}

	listing, err := s.list(ctx, args.playlist(found.page()))
	if err != nil {
		return nil, 0, fmt.Errorf("read link: %w", err)
	}

	tracks := listing.tracks(s.key, s.locked())
	start := max(slices.IndexFunc(tracks, func(track sources.Track) bool { return track.Ref == found.video }), 0)

	return tracks, start, nil
}

// video reads the metadata of one video.
//
// Parameters:
//   - ctx: bounds the run.
//   - found: the link's target, a video.
//
// Returns:
//   - sources.Track: the video as a track.
//   - error: [ytdlp.ErrUnavailable] for a video that cannot play, [ErrBadOutput], or the run's
//     failure.
func (s *Source) video(ctx context.Context, found target) (sources.Track, error) {
	args, err := s.args()
	if err != nil {
		return sources.Track{}, err
	}

	out, err := s.runner.Output(ctx, args.video(found.page()))
	if err != nil {
		return sources.Track{}, fmt.Errorf("read link: %w", err)
	}

	video, err := decodeEntry(lastLine(out))
	if err != nil {
		return sources.Track{}, fmt.Errorf("read link: %w", err)
	}

	if !video.isVideo(s.locked()) {
		return sources.Track{}, fmt.Errorf("read link: %w: %s", ytdlp.ErrUnavailable, found.video)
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
//   - []sources.Playlist: the playlists.
func (e *entry) playlists(key string) []sources.Playlist {
	found := make([]sources.Playlist, 0, len(e.Entries))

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
//   - []sources.Playlist: the playlists, in YouTube's order.
//   - error: the run's failure.
func (s *Source) searchPlaylists(ctx context.Context, query string, limit int) ([]sources.Playlist, error) {
	args, err := s.args()
	if err != nil {
		return nil, err
	}

	listing, err := s.list(ctx, args.playlistSearch(query, limit))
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
//   - []sources.Track: the playable videos, in YouTube's order.
//   - error: the run's failure.
func (s *Source) searchVideos(ctx context.Context, query string, limit int) ([]sources.Track, error) {
	args, err := s.args()
	if err != nil {
		return nil, err
	}

	listing, err := s.list(ctx, args.search(query, limit))
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	return listing.tracks(s.key, s.locked()), nil
}
