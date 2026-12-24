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
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"
)

// Searching.
const (
	// searchLimit is the most results of each kind one search requests.
	searchLimit = 50
	// playlistGrace is how much longer the playlist search may take once the video search has
	// answered, so a slow playlist search never holds the videos back.
	playlistGrace = time.Second
)

// searchAll finds the videos and the playlists that match a query, in YouTube's order.
//
// It runs two searches at once, one for the videos and one for the playlists. YouTube Music's own
// search gives yt-dlp each song's ID and title alone, without its artist, length, or thumbnail, so
// YouTube's search serves both. A failed or slow playlist search leaves the videos found.
//
// Parameters:
//   - ctx: bounds the searches.
//   - query: the words to match.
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

// Search finds the videos and the playlists that match a query, or the matches of one kind alone.
//
// A search of one kind runs only the playlist search or the video search. Search finds no artists
// or albums because YouTube's search does not find them, and asks nothing for them.
//
// Parameters:
//   - ctx: bounds the search.
//   - query: the words to match.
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

// Link reads the video, playlist, mix, or album a YouTube or YouTube Music link names. The last
// three come with the video the link names to start from.
//
// Parameters:
//   - ctx: bounds the run.
//   - raw: the link, such as https://youtu.be/dQw4w9WgXcQ or
//     https://music.youtube.com/playlist?list=OLAK5uy_example.
//
// Returns:
//   - []catalog.Track: the playable videos the link names, in order.
//   - int: the index of the track to play first, which is the linked video in a playlist, or 0.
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

	listing, err := s.read(ctx, s.askPlaylist(found.Playlist, found.Video, libraryLimit),
		func(args ytdlp.Args) []string { return args.Playlist(found.Page()) })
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
//   - error: [refusal.ErrUnavailable] for a video that cannot play, [ytdlp.ErrBadOutput], or the run's
//     failure.
func (s *service) video(ctx context.Context, found links.Target) (catalog.Track, error) {
	video, err := s.read(ctx, func(ctx context.Context) (entry, error) {
		details, err := s.tube.Video(ctx, found.Video)
		if err == nil {
			// A linked video plays next, and the answer has its audio.
			s.resolver.Learn(ctx, found.Video, details.Audio)
		}

		return detailsEntry(&details), err
	}, func(args ytdlp.Args) []string { return args.Video(found.Page()) })
	if err != nil {
		return catalog.Track{}, fmt.Errorf("read link: %w", err)
	}

	if !video.isVideo(s.locked()) {
		return catalog.Track{}, fmt.Errorf("read link: %w: %s", refusal.ErrUnavailable, found.Video)
	}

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

// searchPlaylists finds the playlists that match a query.
//
// Parameters:
//   - ctx: bounds the search.
//   - query: the cleaned query.
//   - limit: the most playlists.
//
// Returns:
//   - []catalog.Playlist: the playlists, in YouTube's order.
//   - error: the run's failure.
func (s *service) searchPlaylists(ctx context.Context, query string, limit int) ([]catalog.Playlist, error) {
	listing, err := s.read(ctx, func(ctx context.Context) (entry, error) {
		found, err := s.tube.SearchPlaylists(ctx, query, limit)

		return listingEntry(found, playlistEntry), err
	}, func(args ytdlp.Args) []string { return args.PlaylistSearch(links.PlaylistSearchPage(query), limit) })
	if err != nil {
		return nil, fmt.Errorf("search playlists: %w", err)
	}

	return listing.playlists(s.key), nil
}

// searchVideos finds the videos that match a query.
//
// Parameters:
//   - ctx: bounds the search.
//   - query: the cleaned query.
//   - limit: the most videos.
//
// Returns:
//   - []catalog.Track: the playable videos, in YouTube's order.
//   - error: the run's failure.
func (s *service) searchVideos(ctx context.Context, query string, limit int) ([]catalog.Track, error) {
	listing, err := s.read(ctx, func(ctx context.Context) (entry, error) {
		found, err := s.tube.SearchVideos(ctx, query, limit)

		return listingEntry(found, videoEntry), err
	}, func(args ytdlp.Args) []string { return args.Search(query, limit) })
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	return listing.tracks(s.key, s.locked()), nil
}
